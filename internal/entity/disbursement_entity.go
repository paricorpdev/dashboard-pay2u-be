package entity

import (
	"time"

	"github.com/google/uuid"
)

type Disbursement struct {
	ID                      uuid.UUID  `gorm:"type:uuid;primaryKey"`
	TransactionID           uuid.UUID  `gorm:"type:uuid;column:transaction_id"`
	MerchantID              uuid.UUID  `gorm:"type:uuid;column:merchant_id"`
	RequestID               string     `gorm:"column:request_id"`
	MerchantRef             string     `gorm:"column:merchant_ref"`
	Provider                string     `gorm:"column:provider"`
	ProviderDisbursementRef *string    `gorm:"column:provider_disbursement_ref"`
	ChannelCode             string     `gorm:"column:channel_code"`
	Amount                  int64      `gorm:"column:amount"`
	AmountAdmin             int64      `gorm:"column:amount_admin"`
	MDR                     int64      `gorm:"column:mdr"`
	AmountDiscount          int64      `gorm:"column:amount_discount"`
	AmountTotal             int64      `gorm:"column:amount_total"`
	Currency                string     `gorm:"column:currency"`
	BeneficiaryName         string     `gorm:"column:beneficiary_name"`
	BeneficiaryBankCode     string     `gorm:"column:beneficiary_bank_code"`
	BeneficiaryBankName     string     `gorm:"column:beneficiary_bank_name"`
	BeneficiaryAccountRef   string     `gorm:"column:beneficiary_account_ref"`
	Note                    string     `gorm:"column:note"`
	Status                  string     `gorm:"column:status"`
	EligibleAt              *time.Time `gorm:"column:eligible_at"`
	InquiryAt               *time.Time `gorm:"column:inquiry_at"`
	TransferredAt           *time.Time `gorm:"column:transferred_at"`
	Attempts                int        `gorm:"column:attempts"`
	MaxAttempts             int        `gorm:"column:max_attempts"`
	PaidAt                  *time.Time `gorm:"column:paid_at"`
	CreatedAt               time.Time  `gorm:"column:created_at"`
	UpdatedAt               time.Time  `gorm:"column:updated_at"`
	Merchant                *Merchant  `gorm:"foreignKey:MerchantID;references:ID"`
}

func (Disbursement) TableName() string { return "disbursements" }
