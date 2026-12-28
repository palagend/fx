package models

import (
	"time"

	"gorm.io/gorm"
)

// ExchangeLossRecord 汇率兑换损耗记录（持久化到数据库，支持备注区分卡片消费）
type ExchangeLossRecord struct {
	ID                uint           `gorm:"primarykey" json:"id"`
	UserID            uint           `gorm:"index;not null" json:"user_id"`
	FromCurrency      string         `gorm:"size:10;not null" json:"from_currency"`
	ToCurrency        string         `gorm:"size:10;not null" json:"to_currency"`
	Amount            float64        `gorm:"type:decimal(20,8);not null" json:"amount"`            // 兑换金额（源货币）
	TheoreticalAmount float64        `gorm:"type:decimal(20,8);not null" json:"theoretical_amount"` // 理论到账金额
	Rate              float64        `gorm:"type:decimal(20,8);not null" json:"rate"`             // 使用的汇率
	ActualAmount      float64        `gorm:"type:decimal(20,8);not null" json:"actual_amount"`    // 实际到账金额
	CurrentLoss       float64        `gorm:"type:decimal(20,8);not null" json:"current_loss"`     // 本次损耗
	Per10000Loss      float64        `gorm:"type:decimal(20,8);not null" json:"per_10000_loss"`   // 每万元损耗
	LossRate          float64        `gorm:"type:decimal(10,4);not null" json:"loss_rate"`        // 损耗率（百分比数值）
	Cashback          float64        `gorm:"type:decimal(20,8);not null;default:0" json:"cashback"` // 返现金额
	CashbackCurrency  string         `gorm:"size:10;not null;default:''" json:"cashback_currency"` // 返现计价货币
	CashbackInTo      float64        `gorm:"type:decimal(20,8);not null;default:0" json:"cashback_in_to"` // 返现折算到账货币
	NetLoss           float64        `gorm:"type:decimal(20,8);not null" json:"net_loss"`         // 返现后综合损耗
	NetLossRate       float64        `gorm:"type:decimal(10,4);not null" json:"net_loss_rate"`    // 综合损耗率
	Remark            string         `gorm:"size:200;not null;default:''" json:"remark"`          // 备注（如卡片名称/卡号后四位）
	CreatedAt         time.Time      `json:"created_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}
