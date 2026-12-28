// Package exchangeloss 提供汇率兑换损耗记录的持久化接口。
// POST   /api/exchange-loss         保存一条损耗记录
// GET    /api/exchange-loss?limit=N 查询当前用户的损耗记录列表
// DELETE /api/exchange-loss?id=N    删除一条损耗记录
package exchangeloss

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"api/db"
	"api/middleware"
	"api/models"
	"api/utils"
)

// SaveLossRequest 保存损耗记录请求
type SaveLossRequest struct {
	FromCurrency      string  `json:"from_currency"`
	ToCurrency        string  `json:"to_currency"`
	Amount            float64 `json:"amount"`
	TheoreticalAmount float64 `json:"theoretical_amount"`
	Rate              float64 `json:"rate"`
	ActualAmount      float64 `json:"actual_amount"`
	CurrentLoss       float64 `json:"current_loss"`
	Per10000Loss      float64 `json:"per_10000_loss"`
	LossRate          float64 `json:"loss_rate"`
	Cashback          float64 `json:"cashback"`
	CashbackCurrency  string  `json:"cashback_currency"`
	CashbackInTo      float64 `json:"cashback_in_to"`
	NetLoss           float64 `json:"net_loss"`
	NetLossRate       float64 `json:"net_loss_rate"`
	Remark            string  `json:"remark"`
}

func Handler(w http.ResponseWriter, r *http.Request) {
	middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			handleSave(w, r)
		case http.MethodGet:
			handleList(w, r)
		case http.MethodDelete:
			handleDelete(w, r)
		default:
			utils.Error(w, http.StatusMethodNotAllowed, "方法不允许")
		}
	})(w, r)
}

func handleSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r)
	if !ok {
		utils.Unauthorized(w, "未授权")
		return
	}

	var req SaveLossRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.BadRequest(w, "请求体格式错误")
		return
	}

	req.FromCurrency = strings.ToUpper(strings.TrimSpace(req.FromCurrency))
	req.ToCurrency = strings.ToUpper(strings.TrimSpace(req.ToCurrency))
	req.CashbackCurrency = strings.ToUpper(strings.TrimSpace(req.CashbackCurrency))
	req.Remark = strings.TrimSpace(req.Remark)

	if len(req.FromCurrency) != 3 || len(req.ToCurrency) != 3 {
		utils.BadRequest(w, "货币代码无效")
		return
	}
	if req.Amount <= 0 || req.TheoreticalAmount <= 0 || req.ActualAmount <= 0 {
		utils.BadRequest(w, "金额必须大于0")
		return
	}
	if req.Rate <= 0 {
		utils.BadRequest(w, "汇率必须大于0")
		return
	}
	if len(req.Remark) > 200 {
		utils.BadRequest(w, "备注长度不能超过200字符")
		return
	}
	if req.Cashback < 0 {
		utils.BadRequest(w, "返现金额不能为负数")
		return
	}

	record := &models.ExchangeLossRecord{
		UserID:            userID,
		FromCurrency:      req.FromCurrency,
		ToCurrency:        req.ToCurrency,
		Amount:            req.Amount,
		TheoreticalAmount: req.TheoreticalAmount,
		Rate:              req.Rate,
		ActualAmount:      req.ActualAmount,
		CurrentLoss:       req.CurrentLoss,
		Per10000Loss:      req.Per10000Loss,
		LossRate:          req.LossRate,
		Cashback:          req.Cashback,
		CashbackCurrency:  req.CashbackCurrency,
		CashbackInTo:      req.CashbackInTo,
		NetLoss:           req.NetLoss,
		NetLossRate:       req.NetLossRate,
		Remark:            req.Remark,
	}

	if err := db.GetDB().Create(record).Error; err != nil {
		utils.InternalError(w, "保存损耗记录失败")
		return
	}

	utils.Success(w, record)
}

func handleList(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r)
	if !ok {
		utils.Unauthorized(w, "未授权")
		return
	}

	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	var records []models.ExchangeLossRecord
	if err := db.GetDB().
		Where("user_id = ?", userID).
		Order("created_at desc").
		Limit(limit).
		Find(&records).Error; err != nil {
		utils.InternalError(w, "查询损耗记录失败")
		return
	}

	utils.Success(w, records)
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r)
	if !ok {
		utils.Unauthorized(w, "未授权")
		return
	}

	idStr := strings.TrimSpace(r.URL.Query().Get("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		utils.BadRequest(w, "无效的记录ID")
		return
	}

	result := db.GetDB().
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&models.ExchangeLossRecord{})
	if result.Error != nil {
		utils.InternalError(w, "删除损耗记录失败")
		return
	}
	if result.RowsAffected == 0 {
		utils.NotFound(w, "记录不存在")
		return
	}

	utils.Success(w, map[string]interface{}{"id": id})
}
