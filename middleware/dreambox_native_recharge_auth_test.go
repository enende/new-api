package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const dreamboxAuthTestSecret = "dreambox-native-recharge-test-secret-32-bytes"

func signDreamboxRequest(method string, path string, body []byte, timestamp string, nonce string) string {
	bodyHash := sha256.Sum256(body)
	canonical := method + "\n" + path + "\n" + timestamp + "\n" + nonce + "\n" + hex.EncodeToString(bodyHash[:])
	mac := hmac.New(sha256.New, []byte(dreamboxAuthTestSecret))
	_, _ = mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func performDreamboxAuthRequest(t *testing.T, body []byte, timestamp string, nonce string, signature string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/internal/dreambox/native-recharge/redeem", DreamboxNativeRechargeAuth(), func(c *gin.Context) {
		preserved, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		c.JSON(http.StatusOK, gin.H{"body": string(preserved)})
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/internal/dreambox/native-recharge/redeem",
		bytes.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Dreambox-Timestamp", timestamp)
	request.Header.Set("X-Dreambox-Nonce", nonce)
	request.Header.Set("X-Dreambox-Signature", signature)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestDreamboxNativeRechargeAuthAcceptsValidSignatureAndPreservesBody(t *testing.T) {
	t.Setenv("DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET", dreamboxAuthTestSecret)
	body := []byte(`{"order_id":"DR-1","user_id":155,"expected_quota":2000,"key":"CODE-1"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "valid-nonce-00000001"
	signature := signDreamboxRequest(http.MethodPost, "/api/internal/dreambox/native-recharge/redeem", body, timestamp, nonce)

	recorder := performDreamboxAuthRequest(t, body, timestamp, nonce, signature)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `\"order_id\":\"DR-1\"`)
}

func TestDreamboxNativeRechargeSignatureMatchesNodeClientVector(t *testing.T) {
	body := []byte(`{"order_id":"DR-SETTLEMENT-1","user_id":7700,"expected_quota":2000,"key":"TOPUP-CODE"}`)
	signature := dreamboxNativeRechargeSignature(
		"fixture-dreambox-native-recharge-secret-32-bytes",
		http.MethodPost,
		"/api/internal/dreambox/native-recharge/redeem",
		body,
		"1787644800",
		"ZHJlYW1ib3gtZml4ZWQtbm9uY2UtbWF0ZXJpYWw",
	)
	require.Equal(t, "9a66de88ad50444405bcf460a1f3a2c4a6c6d7c5f1878d71e2dbe533bdc34758", hex.EncodeToString(signature))
}

func TestDreamboxNativeRechargeAuthFailsClosed(t *testing.T) {
	body := []byte(`{"order_id":"DR-2"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)

	t.Run("missing secret", func(t *testing.T) {
		t.Setenv("DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET", "")
		recorder := performDreamboxAuthRequest(t, body, timestamp, "missing-secret-0001", "00")
		require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	})

	t.Run("bad signature", func(t *testing.T) {
		t.Setenv("DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET", dreamboxAuthTestSecret)
		recorder := performDreamboxAuthRequest(t, body, timestamp, "bad-signature-0001", "00")
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	})

	t.Run("stale timestamp", func(t *testing.T) {
		t.Setenv("DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET", dreamboxAuthTestSecret)
		stale := strconv.FormatInt(time.Now().Add(-2*time.Minute).Unix(), 10)
		nonce := "stale-timestamp-0001"
		signature := signDreamboxRequest(http.MethodPost, "/api/internal/dreambox/native-recharge/redeem", body, stale, nonce)
		recorder := performDreamboxAuthRequest(t, body, stale, nonce, signature)
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	})
}

func TestDreamboxNativeRechargeAuthRejectsNonceReplay(t *testing.T) {
	t.Setenv("DREAMBOX_NATIVE_RECHARGE_INTERNAL_SECRET", dreamboxAuthTestSecret)
	body := []byte(`{"order_id":"DR-3"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "replayed-nonce-000001"
	signature := signDreamboxRequest(http.MethodPost, "/api/internal/dreambox/native-recharge/redeem", body, timestamp, nonce)

	first := performDreamboxAuthRequest(t, body, timestamp, nonce, signature)
	second := performDreamboxAuthRequest(t, body, timestamp, nonce, signature)
	require.Equal(t, http.StatusOK, first.Code)
	require.Equal(t, http.StatusConflict, second.Code)
}
