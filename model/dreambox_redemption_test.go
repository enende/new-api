package model

import (
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func resetDreamboxRedemptionTestData(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Exec("DELETE FROM redemptions").Error)
	require.NoError(t, DB.Exec("DELETE FROM users").Error)
	require.NoError(t, DB.Exec("DELETE FROM logs").Error)
	t.Cleanup(func() {
		DB.Exec("DELETE FROM redemptions")
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})
}

func seedDreamboxRedemption(t *testing.T, key string, quota int) {
	t.Helper()
	require.NoError(t, DB.Create(&Redemption{
		Key:    key,
		Quota:  quota,
		Status: common.RedemptionCodeStatusEnabled,
	}).Error)
}

func seedDreamboxRedemptionUser(t *testing.T, id int) {
	t.Helper()
	require.NoError(t, DB.Create(&User{
		Id:       id,
		Username: "dreambox_recharge_user_" + strconv.Itoa(id),
		Status:   common.UserStatusEnabled,
		AffCode:  "dreambox_aff_" + strconv.Itoa(id),
	}).Error)
}

func dreamboxRedemptionUserQuota(t *testing.T, id int) int {
	t.Helper()
	var user User
	require.NoError(t, DB.Select("quota").First(&user, "id = ?", id).Error)
	return user.Quota
}

func TestRedeemForDreamboxCreditsExactUserOnce(t *testing.T) {
	resetDreamboxRedemptionTestData(t)
	seedDreamboxRedemptionUser(t, 501)
	seedDreamboxRedemption(t, "DREAMBOX-EXACT", 2000)

	first, err := RedeemForDreambox("DREAMBOX-EXACT", 501, 2000)
	require.NoError(t, err)
	require.Equal(t, 2000, first.Quota)
	require.False(t, first.Idempotent)
	require.Equal(t, 2000, dreamboxRedemptionUserQuota(t, 501))

	second, err := RedeemForDreambox("DREAMBOX-EXACT", 501, 2000)
	require.NoError(t, err)
	require.True(t, second.Idempotent)
	require.Equal(t, first.RedemptionId, second.RedemptionId)
	require.Equal(t, 2000, dreamboxRedemptionUserQuota(t, 501))

	var logCount int64
	require.NoError(t, DB.Model(&Log{}).Where("user_id = ? AND type = ?", 501, LogTypeTopup).Count(&logCount).Error)
	require.EqualValues(t, 1, logCount)
}

func TestRedeemForDreamboxRejectsWrongQuotaWithoutMutation(t *testing.T) {
	resetDreamboxRedemptionTestData(t)
	seedDreamboxRedemptionUser(t, 502)
	seedDreamboxRedemption(t, "DREAMBOX-WRONG-QUOTA", 3000)

	_, err := RedeemForDreambox("DREAMBOX-WRONG-QUOTA", 502, 2000)
	require.ErrorIs(t, err, ErrDreamboxRedeemQuotaMismatch)
	require.Equal(t, 0, dreamboxRedemptionUserQuota(t, 502))

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "key = ?", "DREAMBOX-WRONG-QUOTA").Error)
	require.Equal(t, common.RedemptionCodeStatusEnabled, redemption.Status)
	require.Zero(t, redemption.UsedUserId)
}

func TestRedeemForDreamboxRejectsMissingOrDifferentUserWithoutDoubleCredit(t *testing.T) {
	resetDreamboxRedemptionTestData(t)
	seedDreamboxRedemptionUser(t, 503)
	seedDreamboxRedemptionUser(t, 504)
	seedDreamboxRedemption(t, "DREAMBOX-OWNER", 2000)
	seedDreamboxRedemption(t, "DREAMBOX-MISSING-USER", 2000)

	_, err := RedeemForDreambox("DREAMBOX-MISSING-USER", 9999, 2000)
	require.ErrorIs(t, err, ErrDreamboxRedeemUserNotFound)

	_, err = RedeemForDreambox("DREAMBOX-OWNER", 503, 2000)
	require.NoError(t, err)
	_, err = RedeemForDreambox("DREAMBOX-OWNER", 504, 2000)
	require.ErrorIs(t, err, ErrDreamboxRedeemOwnershipConflict)
	require.Equal(t, 2000, dreamboxRedemptionUserQuota(t, 503))
	require.Equal(t, 0, dreamboxRedemptionUserQuota(t, 504))
}
