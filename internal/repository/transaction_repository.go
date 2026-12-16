package repository

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type TransactionRepository struct {
	Repository[entity.Transaction]
	Log *logrus.Logger
}

func NewTransactionRepository(log *logrus.Logger) *TransactionRepository {
	return &TransactionRepository{
		Log: log,
	}
}

type MonthlySummaryResult struct {
	TotalCount    int64
	TotalVolume   int64
	SuccessCount  int64
	PendingCount  int64
	ExpiredCount  int64
	TotalAdminFee int64
}

type RawDailyTrend struct {
	DayStr       string `gorm:"column:day_str"`
	TotalCount   int64  `gorm:"column:total_count"`
	TotalAmount  int64  `gorm:"column:total_amount"`
	SuccessCount int64  `gorm:"column:success_count"`
	PendingCount int64  `gorm:"column:pending_count"`
	ExpiredCount int64  `gorm:"column:expired_count"`
}

type RawPaymentMethodDist struct {
	PaymentMethod string `gorm:"column:payment_method"`
	Count         int64  `gorm:"column:count"`
	Amount        int64  `gorm:"column:amount"`
}

type RawStatusDist struct {
	Status string `gorm:"column:status"`
	Count  int64  `gorm:"column:count"`
	Amount int64  `gorm:"column:amount"`
}

type RawBundlingAmountTotal struct {
	Type             string `gorm:"column:bundling_type"`
	Amount           int64  `gorm:"column:amount"`
	TransactionCount int64  `gorm:"column:transaction_count"`
}

type RawBundlingTrendItem struct {
	Period string `gorm:"column:period"`
	Type   string `gorm:"column:bundling_type"`
	Amount int64  `gorm:"column:amount"`
}

type DisbursementSummaryResult struct {
	TotalCount              int64
	TotalVolume             int64
	SuccessCount            int64
	WaitingSettlementCount  int64
	WaitingSettlementAmount int64
	ProcessingCount         int64
	ProcessingAmount        int64
	FailedCount             int64
	FailedAmount            int64
	CancelledCount          int64
	CancelledAmount         int64
	TotalAdminFee           int64
	TotalMDR                string `gorm:"column:total_mdr"`
}

type RawDisbursementTrend struct {
	DayStr                 string `gorm:"column:day_str"`
	TotalCount             int64  `gorm:"column:total_count"`
	TotalAmount            int64  `gorm:"column:total_amount"`
	SuccessCount           int64  `gorm:"column:success_count"`
	WaitingSettlementCount int64  `gorm:"column:waiting_settlement_count"`
	ProcessingCount        int64  `gorm:"column:processing_count"`
	FailedCount            int64  `gorm:"column:failed_count"`
	CancelledCount         int64  `gorm:"column:cancelled_count"`
}

type RawDisbursementBankDist struct {
	BankName string `gorm:"column:bank_name"`
	Count    int64  `gorm:"column:count"`
	Amount   int64  `gorm:"column:amount"`
}

func (r *TransactionRepository) FindByID(db *gorm.DB, trx *entity.Transaction, id uuid.UUID, adminID *uuid.UUID) error {
	query := db.Preload("Merchant").Preload("WebhookDispatches").Where("transactions.id = ?", id)
	query = filterTransactionsByAdmin(query, adminID)
	return query.First(trx).Error
}

func (r *TransactionRepository) FindPaymentMethods(db *gorm.DB) ([]string, error) {
	methods := make([]string, 0)
	query := db.Model(&entity.PaymentMethodMaster{}).Distinct("code").Where("code <> ''")
	err := query.Order("code ASC").Pluck("code", &methods).Error
	return methods, err
}

func (r *TransactionRepository) FindAllWithFilter(db *gorm.DB, req *payload.QueryTransactionRequest, transactions *[]entity.Transaction, adminID *uuid.UUID) (*payload.PageMetadata, error) {
	query := db.Model(&entity.Transaction{})
	query = filterTransactionsByAdmin(query, adminID)

	if req.Name != "" {
		query = query.Where("LOWER(customer_name) LIKE ?", "%"+strings.ToLower(req.Name)+"%")
	}
	if req.Search != "" {
		pattern := "%" + strings.ToLower(strings.TrimSpace(req.Search)) + "%"
		query = query.Where(`
			LOWER(COALESCE(customer_name, '')) LIKE ? OR
			LOWER(COALESCE(merchant_reff, '')) LIKE ? OR
			LOWER(COALESCE(request_id, '')) LIKE ? OR
			LOWER(COALESCE(bill_title, '')) LIKE ? OR
			COALESCE(customer_phone, '') LIKE ?
		`, pattern, pattern, pattern, pattern, pattern)
	}
	if req.Phone != "" {
		query = query.Where("customer_phone LIKE ?", "%"+req.Phone+"%")
	}
	if req.Email != "" {
		query = query.Where("LOWER(customer_email) LIKE ?", "%"+strings.ToLower(req.Email)+"%")
	}
	if req.PaymentMethod != "" {
		query = query.Where("payment_method = ?", req.PaymentMethod)
	}
	if req.Status != "" {
		query = query.Where("status = ?", req.Status)
	}
	if req.MerchantReff != "" {
		query = query.Where("LOWER(merchant_reff) LIKE ?", "%"+strings.ToLower(req.MerchantReff)+"%")
	}
	if req.BillTitle != "" {
		query = query.Where("LOWER(bill_title) LIKE ?", "%"+strings.ToLower(req.BillTitle)+"%")
	}
	if req.StatusPaid != nil {
		if *req.StatusPaid {
			query = query.Where("paid_at IS NOT NULL")
		} else {
			query = query.Where("paid_at IS NULL")
		}
	}
	if req.MerchantID != nil && *req.MerchantID != "" {
		if mID, err := uuid.Parse(*req.MerchantID); err == nil {
			query = query.Where("merchant_id = ?", mID)
		}
	}
	if req.StartDate != "" {
		query = query.Where("created_at >= ?", req.StartDate)
	}
	if req.EndDate != "" {
		query = query.Where("created_at < ?", req.EndDate)
	}
	if req.HasBundling != nil {
		bundlingDetails := `CASE
			WHEN jsonb_typeof(COALESCE(bundling_details, '[]'::jsonb)) = 'array'
			THEN COALESCE(bundling_details, '[]'::jsonb)
			ELSE '[]'::jsonb
		END`
		if *req.HasBundling {
			query = query.Where("jsonb_array_length(" + bundlingDetails + ") > 0")
		} else {
			query = query.Where("jsonb_array_length(" + bundlingDetails + ") = 0")
		}
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	limit := req.Limit
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	var totalData int64
	if err := query.Count(&totalData).Error; err != nil {
		r.Log.Warnf("Failed to count transactions: %+v", err)
		return nil, err
	}

	var totalPage int64 = 0
	if totalData > 0 {
		totalPage = int64(math.Ceil(float64(totalData) / float64(limit)))
	}

	sortBy := "created_at"
	if req.SortBy != "" {
		sortBy = req.SortBy
	}
	sortDir := "desc"
	if strings.ToLower(req.SortDir) == "asc" {
		sortDir = "asc"
	}
	query = query.Order(sortBy + " " + sortDir)

	offset := (page - 1) * limit
	if err := query.Preload("Merchant").Offset(offset).Limit(limit).Find(transactions).Error; err != nil {
		r.Log.Warnf("Failed to find transactions: %+v", err)
		return nil, err
	}

	return &payload.PageMetadata{
		Page:      page,
		PerPage:   limit,
		TotalData: totalData,
		TotalPage: totalPage,
	}, nil
}

func (r *TransactionRepository) GetBundlingTotals(db *gorm.DB, start, end time.Time, req *payload.BundlingReportRequest, adminID *uuid.UUID) ([]RawBundlingAmountTotal, error) {
	var rows []RawBundlingAmountTotal
	query := bundlingReportQuery(db, start, end, req, adminID)
	query = query.Select(`
		UPPER(COALESCE(NULLIF(bundling_detail.item->>'type', ''), 'UNKNOWN')) AS bundling_type,
		COALESCE(SUM(CASE
			WHEN COALESCE(bundling_detail.item->>'amount', '') ~ '^[0-9]+$'
			THEN (bundling_detail.item->>'amount')::BIGINT
			ELSE 0
		END), 0) AS amount,
		COUNT(DISTINCT transactions.id) AS transaction_count
	`).
		Group("bundling_type").Order("bundling_type ASC")

	if err := query.Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query bundling totals: %+v", err)
		return nil, err
	}
	return rows, nil
}

func (r *TransactionRepository) GetBundlingTrend(db *gorm.DB, start, end time.Time, req *payload.BundlingReportRequest, adminID *uuid.UUID) ([]RawBundlingTrendItem, error) {
	var rows []RawBundlingTrendItem
	dateFormat := "YYYY-MM-DD"
	if req.GroupBy == "month" {
		dateFormat = "YYYY-MM"
	}
	query := bundlingReportQuery(db, start, end, req, adminID)
	query = query.Select(`
		TO_CHAR(transactions.created_at AT TIME ZONE 'Asia/Jakarta', '` + dateFormat + `') AS period,
		UPPER(COALESCE(NULLIF(bundling_detail.item->>'type', ''), 'UNKNOWN')) AS bundling_type,
		COALESCE(SUM(CASE
			WHEN COALESCE(bundling_detail.item->>'amount', '') ~ '^[0-9]+$'
			THEN (bundling_detail.item->>'amount')::BIGINT
			ELSE 0
		END), 0) AS amount
	`).Group("period, bundling_type").Order("period ASC, bundling_type ASC")

	if err := query.Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query bundling trend: %+v", err)
		return nil, err
	}
	return rows, nil
}

func bundlingReportQuery(db *gorm.DB, start, end time.Time, req *payload.BundlingReportRequest, adminID *uuid.UUID) *gorm.DB {
	details := `CASE
		WHEN jsonb_typeof(COALESCE(transactions.bundling_details, '[]'::jsonb)) = 'array'
		THEN COALESCE(transactions.bundling_details, '[]'::jsonb)
		ELSE '[]'::jsonb
	END`
	query := db.Table("transactions CROSS JOIN LATERAL jsonb_array_elements("+details+") AS bundling_detail(item)").
		Where("transactions.created_at >= ? AND transactions.created_at < ?", start, end)
	query = filterTransactionsByAdmin(query, adminID)

	if req.Status != "" {
		query = query.Where("transactions.status = ?", req.Status)
	}
	if req.PaymentMethod != "" {
		query = query.Where("transactions.payment_method = ?", req.PaymentMethod)
	}
	if req.MerchantID != nil && *req.MerchantID != "" {
		if merchantID, err := uuid.Parse(*req.MerchantID); err == nil {
			query = query.Where("transactions.merchant_id = ?", merchantID)
		}
	}
	if search := strings.TrimSpace(req.Search); search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		query = query.Where(`
			LOWER(COALESCE(transactions.customer_name, '')) LIKE ? OR
			LOWER(COALESCE(transactions.merchant_reff, '')) LIKE ? OR
			LOWER(COALESCE(transactions.request_id, '')) LIKE ? OR
			LOWER(COALESCE(transactions.bill_title, '')) LIKE ? OR
			COALESCE(transactions.customer_phone, '') LIKE ?
		`, pattern, pattern, pattern, pattern, "%"+search+"%")
	}
	return query
}

func (r *TransactionRepository) GetMonthlySummary(db *gorm.DB, start time.Time, end time.Time, merchantID, adminID *uuid.UUID) (*MonthlySummaryResult, error) {
	var res MonthlySummaryResult
	query := db.Table("transactions").
		Select(`
			COUNT(*) AS total_count,
			COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN amount_total ELSE 0 END), 0) AS total_volume,
			COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END), 0) AS success_count,
			COALESCE(SUM(CASE WHEN status = 'PENDING' THEN 1 ELSE 0 END), 0) AS pending_count,
			COALESCE(SUM(CASE WHEN status = 'EXPIRED' THEN 1 ELSE 0 END), 0) AS expired_count,
			COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN amount_admin_provider + amount_platform_fee + amount_bundling_fee ELSE 0 END), 0) AS total_admin_fee
		`).
		Where("created_at >= ? AND created_at <= ?", start, end)
	query = filterTransactionsByAdmin(query, adminID)

	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}

	if err := query.Scan(&res).Error; err != nil {
		r.Log.Warnf("Failed to query monthly summary: %+v", err)
		return nil, err
	}
	return &res, nil
}

func (r *TransactionRepository) GetDailyTrend(db *gorm.DB, start time.Time, end time.Time, merchantID, adminID *uuid.UUID) ([]RawDailyTrend, error) {
	var rows []RawDailyTrend
	query := db.Table("transactions").
		Select(`
			TO_CHAR(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') AS day_str,
			COUNT(*) AS total_count,
			COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN amount_total ELSE 0 END), 0) AS total_amount,
			COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END), 0) AS success_count,
			COALESCE(SUM(CASE WHEN status = 'PENDING' THEN 1 ELSE 0 END), 0) AS pending_count,
			COALESCE(SUM(CASE WHEN status = 'EXPIRED' THEN 1 ELSE 0 END), 0) AS expired_count
		`).
		Where("created_at >= ? AND created_at <= ?", start, end)
	query = filterTransactionsByAdmin(query, adminID)

	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}

	query = query.Group("day_str").Order("day_str ASC")

	if err := query.Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query daily trend: %+v", err)
		return nil, err
	}
	return rows, nil
}

func (r *TransactionRepository) GetPaymentMethodDistribution(db *gorm.DB, start time.Time, end time.Time, merchantID, adminID *uuid.UUID) ([]RawPaymentMethodDist, error) {
	var rows []RawPaymentMethodDist
	query := db.Table("transactions").
		Select(`
			payment_method,
			COUNT(*) AS count,
			COALESCE(SUM(amount_total), 0) AS amount
		`).
		Where("created_at >= ? AND created_at <= ? AND status = ?", start, end, "SUCCESS")
	query = filterTransactionsByAdmin(query, adminID)

	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}

	query = query.Group("payment_method").Order("count DESC")

	if err := query.Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query payment method distribution: %+v", err)
		return nil, err
	}
	return rows, nil
}

func (r *TransactionRepository) GetStatusDistribution(db *gorm.DB, start time.Time, end time.Time, merchantID, adminID *uuid.UUID) ([]RawStatusDist, error) {
	var rows []RawStatusDist
	query := db.Table("transactions").
		Select(`
			status,
			COUNT(*) AS count,
			COALESCE(SUM(amount_total), 0) AS amount
		`).
		Where("created_at >= ? AND created_at <= ?", start, end)
	query = filterTransactionsByAdmin(query, adminID)

	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}

	query = query.Group("status").Order("count DESC")

	if err := query.Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query status distribution: %+v", err)
		return nil, err
	}
	return rows, nil
}

func (r *TransactionRepository) GetDisbursementSummary(db *gorm.DB, start, end time.Time, merchantID, adminID *uuid.UUID) (*DisbursementSummaryResult, error) {
	var res DisbursementSummaryResult
	query := db.Table("disbursements").Select(`
		COUNT(*) AS total_count,
		COALESCE(SUM(disbursements.amount) FILTER (WHERE disbursements.status = 'SUCCESS'), 0) AS total_volume,
		COUNT(*) FILTER (WHERE disbursements.status = 'SUCCESS') AS success_count,
		COUNT(*) FILTER (WHERE disbursements.status = 'WAITING_SETTLEMENT') AS waiting_settlement_count,
		COALESCE(SUM(disbursements.amount) FILTER (WHERE disbursements.status = 'WAITING_SETTLEMENT'), 0) AS waiting_settlement_amount,
		COUNT(*) FILTER (WHERE disbursements.status = 'PROCESSING') AS processing_count,
		COALESCE(SUM(disbursements.amount) FILTER (WHERE disbursements.status = 'PROCESSING'), 0) AS processing_amount,
		COUNT(*) FILTER (WHERE disbursements.status = 'FAILED') AS failed_count,
		COALESCE(SUM(disbursements.amount) FILTER (WHERE disbursements.status = 'FAILED'), 0) AS failed_amount,
		COUNT(*) FILTER (WHERE disbursements.status = 'CANCELLED') AS cancelled_count,
		COALESCE(SUM(disbursements.amount) FILTER (WHERE disbursements.status = 'CANCELLED'), 0) AS cancelled_amount,
		COALESCE(SUM(disbursements.mdr) FILTER (WHERE disbursements.status = 'SUCCESS'), 0)::text AS total_mdr
	`).Where("disbursements.created_at >= ? AND disbursements.created_at <= ?", start, end)
	query = filterDisbursementsByAdmin(query, adminID)
	if merchantID != nil {
		query = query.Where("disbursements.merchant_id = ?", *merchantID)
	}
	if err := query.Scan(&res).Error; err != nil {
		r.Log.Warnf("Failed to query disbursement summary: %+v", err)
		return nil, err
	}

	feeQuery := db.Table("transactions").
		Select("COALESCE(SUM(amount_platform_fee), 0)").
		Where("created_at >= ? AND created_at <= ? AND status = ?", start, end, "SUCCESS")
	feeQuery = filterTransactionsByAdmin(feeQuery, adminID)
	if merchantID != nil {
		feeQuery = feeQuery.Where("merchant_id = ?", *merchantID)
	}
	if err := feeQuery.Scan(&res.TotalAdminFee).Error; err != nil {
		r.Log.Warnf("Failed to query transaction platform fee for disbursement summary: %+v", err)
		return nil, err
	}

	return &res, nil
}

func (r *TransactionRepository) GetDisbursementDailyTrend(db *gorm.DB, start, end time.Time, merchantID, adminID *uuid.UUID) ([]RawDisbursementTrend, error) {
	var rows []RawDisbursementTrend
	query := db.Table("disbursements").Select(`
		TO_CHAR(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') AS day_str,
		COUNT(*) AS total_count,
		COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN amount ELSE 0 END), 0) AS total_amount,
		COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END), 0) AS success_count,
		COALESCE(SUM(CASE WHEN status = 'WAITING_SETTLEMENT' THEN 1 ELSE 0 END), 0) AS waiting_settlement_count,
		COALESCE(SUM(CASE WHEN status = 'PROCESSING' THEN 1 ELSE 0 END), 0) AS processing_count,
		COALESCE(SUM(CASE WHEN status = 'FAILED' THEN 1 ELSE 0 END), 0) AS failed_count,
		COALESCE(SUM(CASE WHEN status = 'CANCELLED' THEN 1 ELSE 0 END), 0) AS cancelled_count
	`).Where("created_at >= ? AND created_at <= ?", start, end)
	query = filterDisbursementsByAdmin(query, adminID)
	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}
	if err := query.Group("day_str").Order("day_str ASC").Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query disbursement daily trend: %+v", err)
		return nil, err
	}
	return rows, nil
}

func (r *TransactionRepository) GetDisbursementBankDistribution(db *gorm.DB, start, end time.Time, merchantID, adminID *uuid.UUID) ([]RawDisbursementBankDist, error) {
	var rows []RawDisbursementBankDist
	query := db.Table("disbursements").Select(`
		COALESCE(NULLIF(BTRIM(beneficiary_bank_name), ''), 'Tidak diketahui') AS bank_name,
		COUNT(*) AS count,
		COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN amount ELSE 0 END), 0) AS amount
	`).Where("created_at >= ? AND created_at <= ? AND status = ?", start, end, "SUCCESS")
	query = filterDisbursementsByAdmin(query, adminID)
	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}
	if err := query.Group("bank_name").Order("count DESC").Scan(&rows).Error; err != nil {
		r.Log.Warnf("Failed to query disbursement bank distribution: %+v", err)
		return nil, err
	}
	return rows, nil
}
