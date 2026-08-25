package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDreamboxRechargeControllerTest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousSQLite := common.UsingSQLite
	previousMySQL := common.UsingMySQL
	previousPostgreSQL := common.UsingPostgreSQL
	previousRedis := common.RedisEnabled

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db
	common.UsingSQLite = true
	common.UsingMySQL = false
	common.UsingPostgreSQL = false
	common.RedisEnabled = false
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Redemption{}, &model.Log{}))

	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.UsingSQLite = previousSQLite
		common.UsingMySQL = previousMySQL
		common.UsingPostgreSQL = previousPostgreSQL
		common.RedisEnabled = previousRedis
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func performDreamboxRechargeControllerRequest(t *testing.T, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := common.Marshal(body)
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/internal/dreambox/native-recharge/redeem", bytes.NewReader(payload))
	ctx.Request.Header.Set("Content-Type", "application/json")
	DreamboxNativeRechargeRedeem(ctx)
	return recorder
}

func TestDreamboxNativeRechargeRedeemReturnsFrozenReceipt(t *testing.T) {
	db := setupDreamboxRechargeControllerTest(t)
	require.NoError(t, db.Create(&model.User{Id: 155, Username: "dreambox_user_155", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Redemption{Key: "SERVER-CODE", Quota: 2000, Status: common.RedemptionCodeStatusEnabled}).Error)

	recorder := performDreamboxRechargeControllerRequest(t, gin.H{
		"order_id":       "DR20260825080834FA42E1",
		"user_id":        155,
		"expected_quota": 2000,
		"key":            "SERVER-CODE",
	})
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"success":true`)
	require.Contains(t, recorder.Body.String(), `"order_id":"DR20260825080834FA42E1"`)
	require.Contains(t, recorder.Body.String(), `"user_id":155`)
	require.Contains(t, recorder.Body.String(), `"quota":2000`)
}

func TestDreamboxNativeRechargeRedeemRejectsQuotaMismatch(t *testing.T) {
	db := setupDreamboxRechargeControllerTest(t)
	require.NoError(t, db.Create(&model.User{Id: 156, Username: "dreambox_user_156", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Redemption{Key: "WRONG-QUOTA-CODE", Quota: 3000, Status: common.RedemptionCodeStatusEnabled}).Error)

	recorder := performDreamboxRechargeControllerRequest(t, gin.H{
		"order_id":       "DR-WRONG-QUOTA",
		"user_id":        156,
		"expected_quota": 2000,
		"key":            "WRONG-QUOTA-CODE",
	})
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"code":"DREAMBOX_REDEMPTION_QUOTA_MISMATCH"`)

	var user model.User
	require.NoError(t, db.First(&user, "id = ?", 156).Error)
	require.Zero(t, user.Quota)
}
