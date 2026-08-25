package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type dreamboxNativeRechargeRequest struct {
	OrderId       string `json:"order_id"`
	UserId        int    `json:"user_id"`
	ExpectedQuota int    `json:"expected_quota"`
	Key           string `json:"key"`
}

func dreamboxRechargeError(c *gin.Context, status int, code string) {
	c.JSON(status, gin.H{
		"success": false,
		"message": "Dreambox native recharge settlement failed",
		"code":    code,
	})
}

func DreamboxNativeRechargeRedeem(c *gin.Context) {
	request := dreamboxNativeRechargeRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		dreamboxRechargeError(c, http.StatusBadRequest, "DREAMBOX_SETTLEMENT_REQUEST_INVALID")
		return
	}
	request.OrderId = strings.TrimSpace(request.OrderId)
	request.Key = strings.TrimSpace(request.Key)
	if request.OrderId == "" || len(request.OrderId) > 128 || request.UserId <= 0 || request.ExpectedQuota <= 0 || request.Key == "" || len(request.Key) > 256 {
		dreamboxRechargeError(c, http.StatusBadRequest, "DREAMBOX_SETTLEMENT_REQUEST_INVALID")
		return
	}

	result, err := model.RedeemForDreambox(request.Key, request.UserId, request.ExpectedQuota)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrDreamboxRedeemQuotaMismatch):
			dreamboxRechargeError(c, http.StatusConflict, "DREAMBOX_REDEMPTION_QUOTA_MISMATCH")
		case errors.Is(err, model.ErrDreamboxRedeemOwnershipConflict):
			dreamboxRechargeError(c, http.StatusConflict, "DREAMBOX_REDEMPTION_OWNERSHIP_CONFLICT")
		case errors.Is(err, model.ErrDreamboxRedeemUserNotFound):
			dreamboxRechargeError(c, http.StatusConflict, "DREAMBOX_REDEMPTION_USER_NOT_FOUND")
		case errors.Is(err, model.ErrDreamboxRedeemCodeExpired):
			dreamboxRechargeError(c, http.StatusConflict, "DREAMBOX_REDEMPTION_CODE_EXPIRED")
		case errors.Is(err, model.ErrDreamboxRedeemInvalidCode), errors.Is(err, model.ErrDreamboxRedeemCodeUnavailable):
			dreamboxRechargeError(c, http.StatusConflict, "DREAMBOX_REDEMPTION_CODE_UNAVAILABLE")
		case errors.Is(err, model.ErrDreamboxRedeemInvalidInput):
			dreamboxRechargeError(c, http.StatusBadRequest, "DREAMBOX_SETTLEMENT_REQUEST_INVALID")
		default:
			dreamboxRechargeError(c, http.StatusInternalServerError, "DREAMBOX_SETTLEMENT_INTERNAL_ERROR")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"order_id":      request.OrderId,
			"redemption_id": result.RedemptionId,
			"user_id":       result.UserId,
			"quota":         result.Quota,
			"redeemed_time": result.RedeemedTime,
			"idempotent":    result.Idempotent,
		},
	})
}
