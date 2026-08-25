package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"gorm.io/gorm"
)

var (
	ErrDreamboxRedeemInvalidInput      = errors.New("dreambox redeem invalid input")
	ErrDreamboxRedeemInvalidCode       = errors.New("dreambox redeem invalid code")
	ErrDreamboxRedeemQuotaMismatch     = errors.New("dreambox redeem quota mismatch")
	ErrDreamboxRedeemUserNotFound      = errors.New("dreambox redeem user not found")
	ErrDreamboxRedeemOwnershipConflict = errors.New("dreambox redeem ownership conflict")
	ErrDreamboxRedeemCodeUnavailable   = errors.New("dreambox redeem code unavailable")
	ErrDreamboxRedeemCodeExpired       = errors.New("dreambox redeem code expired")
)

type DreamboxRedeemResult struct {
	RedemptionId int
	UserId       int
	Quota        int
	RedeemedTime int64
	Idempotent   bool
}

func RedeemForDreambox(key string, userId int, expectedQuota int) (DreamboxRedeemResult, error) {
	key = strings.TrimSpace(key)
	if key == "" || userId <= 0 || expectedQuota <= 0 {
		return DreamboxRedeemResult{}, ErrDreamboxRedeemInvalidInput
	}

	result := DreamboxRedeemResult{}
	err := DB.Transaction(func(tx *gorm.DB) error {
		keyCol := "`key`"
		if common.UsingPostgreSQL {
			keyCol = `"key"`
		}
		redemption := &Redemption{}
		if err := tx.Where(keyCol+" = ?", key).First(redemption).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDreamboxRedeemInvalidCode
			}
			return err
		}
		if redemption.Quota != expectedQuota {
			return ErrDreamboxRedeemQuotaMismatch
		}
		if redemption.Status == common.RedemptionCodeStatusUsed {
			if redemption.UsedUserId != userId {
				return ErrDreamboxRedeemOwnershipConflict
			}
			result = DreamboxRedeemResult{
				RedemptionId: redemption.Id,
				UserId:       userId,
				Quota:        redemption.Quota,
				RedeemedTime: redemption.RedeemedTime,
				Idempotent:   true,
			}
			return nil
		}
		if redemption.Status != common.RedemptionCodeStatusEnabled {
			return ErrDreamboxRedeemCodeUnavailable
		}
		if redemption.ExpiredTime != 0 && redemption.ExpiredTime < common.GetTimestamp() {
			return ErrDreamboxRedeemCodeExpired
		}

		var user User
		if err := tx.Select("id").First(&user, "id = ?", userId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDreamboxRedeemUserNotFound
			}
			return err
		}

		redeemedTime := common.GetTimestamp()
		claim := tx.Model(&Redemption{}).
			Where("id = ? AND status = ? AND quota = ?", redemption.Id, common.RedemptionCodeStatusEnabled, expectedQuota).
			Updates(map[string]interface{}{
				"status":        common.RedemptionCodeStatusUsed,
				"used_user_id":  userId,
				"redeemed_time": redeemedTime,
			})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			var current Redemption
			if err := tx.First(&current, "id = ?", redemption.Id).Error; err != nil {
				return err
			}
			if current.Status == common.RedemptionCodeStatusUsed && current.UsedUserId == userId && current.Quota == expectedQuota {
				result = DreamboxRedeemResult{
					RedemptionId: current.Id,
					UserId:       userId,
					Quota:        current.Quota,
					RedeemedTime: current.RedeemedTime,
					Idempotent:   true,
				}
				return nil
			}
			return ErrDreamboxRedeemOwnershipConflict
		}

		credit := tx.Model(&User{}).Where("id = ?", userId).
			Update("quota", gorm.Expr("quota + ?", expectedQuota))
		if credit.Error != nil {
			return credit.Error
		}
		if credit.RowsAffected != 1 {
			return ErrDreamboxRedeemUserNotFound
		}
		result = DreamboxRedeemResult{
			RedemptionId: redemption.Id,
			UserId:       userId,
			Quota:        expectedQuota,
			RedeemedTime: redeemedTime,
			Idempotent:   false,
		}
		return nil
	})
	if err != nil {
		return DreamboxRedeemResult{}, err
	}
	if !result.Idempotent {
		RecordLog(userId, LogTypeTopup, fmt.Sprintf(
			"通过 Dreambox 原生充值兑换码充值 %s，兑换码ID %d",
			logger.LogQuota(result.Quota),
			result.RedemptionId,
		))
	}
	return result, nil
}
