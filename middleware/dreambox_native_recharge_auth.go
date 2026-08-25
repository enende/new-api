package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	dreamboxInternalSecretEnv = "DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET"
	dreamboxMaxBodyBytes      = 1024 * 1024
	dreamboxMaxClockSkew      = 60 * time.Second
	dreamboxReplayWindow      = 2 * time.Minute
)

var dreamboxNoncePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type dreamboxNonceCache struct {
	mu      sync.Mutex
	expires map[string]int64
}

var nativeRechargeNonceCache = dreamboxNonceCache{expires: make(map[string]int64)}

func (cache *dreamboxNonceCache) claim(nonce string, now time.Time) bool {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	nowUnix := now.Unix()
	for existing, expiresAt := range cache.expires {
		if expiresAt <= nowUnix {
			delete(cache.expires, existing)
		}
	}
	if cache.expires[nonce] > nowUnix {
		return false
	}
	cache.expires[nonce] = now.Add(dreamboxReplayWindow).Unix()
	return true
}

func abortDreamboxInternal(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{
		"success": false,
		"message": "Dreambox native recharge settlement request rejected",
		"code":    code,
	})
}

func dreamboxNativeRechargeSignature(secret string, method string, path string, body []byte, timestamp string, nonce string) []byte {
	bodyHash := sha256.Sum256(body)
	canonical := strings.Join([]string{
		method,
		path,
		timestamp,
		nonce,
		hex.EncodeToString(bodyHash[:]),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(canonical))
	return mac.Sum(nil)
}

func DreamboxNativeRechargeAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret := strings.TrimSpace(os.Getenv(dreamboxInternalSecretEnv))
		if len(secret) < 32 {
			abortDreamboxInternal(c, http.StatusServiceUnavailable, "DREAMBOX_SETTLEMENT_DISABLED")
			return
		}

		timestampText := strings.TrimSpace(c.GetHeader("X-Dreambox-Timestamp"))
		nonce := strings.TrimSpace(c.GetHeader("X-Dreambox-Nonce"))
		signatureText := strings.TrimSpace(c.GetHeader("X-Dreambox-Signature"))
		timestamp, err := strconv.ParseInt(timestampText, 10, 64)
		if err != nil || !dreamboxNoncePattern.MatchString(nonce) {
			abortDreamboxInternal(c, http.StatusUnauthorized, "DREAMBOX_SETTLEMENT_UNAUTHORIZED")
			return
		}
		now := time.Now()
		delta := now.Sub(time.Unix(timestamp, 0))
		if delta < -dreamboxMaxClockSkew || delta > dreamboxMaxClockSkew {
			abortDreamboxInternal(c, http.StatusUnauthorized, "DREAMBOX_SETTLEMENT_UNAUTHORIZED")
			return
		}

		body, err := io.ReadAll(io.LimitReader(c.Request.Body, dreamboxMaxBodyBytes+1))
		if err != nil || len(body) > dreamboxMaxBodyBytes {
			abortDreamboxInternal(c, http.StatusRequestEntityTooLarge, "DREAMBOX_SETTLEMENT_BODY_INVALID")
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))

		expected := dreamboxNativeRechargeSignature(
			secret,
			c.Request.Method,
			c.Request.URL.Path,
			body,
			timestampText,
			nonce,
		)
		provided, err := hex.DecodeString(signatureText)
		if err != nil || !hmac.Equal(provided, expected) {
			abortDreamboxInternal(c, http.StatusUnauthorized, "DREAMBOX_SETTLEMENT_UNAUTHORIZED")
			return
		}
		if !nativeRechargeNonceCache.claim(nonce, now) {
			abortDreamboxInternal(c, http.StatusConflict, "DREAMBOX_SETTLEMENT_REPLAYED")
			return
		}
		c.Next()
	}
}
