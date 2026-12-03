package repository

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"gorm.io/gorm"
)

type DisbursementListRepository struct{}

func NewDisbursementListRepository() *DisbursementListRepository {
	return &DisbursementListRepository{}
}

func (r *DisbursementListRepository) FindAll(
	db *gorm.DB,
	request *payload.QueryDisbursementRequest,
	merchantID, adminID *uuid.UUID,
	start, end *time.Time,
) ([]entity.Disbursement, int64, error) {
	rows := make([]entity.Disbursement, 0)
	query := db.Model(&entity.Disbursement{}).Preload("Merchant")
	query = filterDisbursementsByAdmin(query, adminID)

	if request.Search != "" {
		pattern := "%" + strings.TrimSpace(request.Search) + "%"
		query = query.Where(`
			request_id ILIKE ? OR merchant_ref ILIKE ? OR beneficiary_name ILIKE ? OR
			beneficiary_account_ref ILIKE ? OR beneficiary_bank_name ILIKE ? OR
			COALESCE(provider_disbursement_ref, '') ILIKE ?
		`, pattern, pattern, pattern, pattern, pattern, pattern)
	}
	if request.Status != "" {
		query = query.Where("status = ?", strings.ToUpper(strings.TrimSpace(request.Status)))
	}
	if request.ChannelCode != "" {
		query = query.Where("channel_code = ?", strings.ToUpper(strings.TrimSpace(request.ChannelCode)))
	}
	if merchantID != nil {
		query = query.Where("merchant_id = ?", *merchantID)
	}
	if start != nil && end != nil {
		query = query.Where("created_at >= ? AND created_at < ?", *start, *end)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("created_at DESC").Limit(request.Limit).Offset((request.Page - 1) * request.Limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *DisbursementListRepository) FindMethods(db *gorm.DB, adminID *uuid.UUID) ([]string, error) {
	methods := make([]string, 0)
	query := db.Model(&entity.Disbursement{}).Distinct("channel_code").Where("channel_code <> ''")
	query = filterDisbursementsByAdmin(query, adminID)
	err := query.Order("channel_code ASC").Pluck("channel_code", &methods).Error
	return methods, err
}

func filterDisbursementsByAdmin(query *gorm.DB, adminID *uuid.UUID) *gorm.DB {
	if adminID == nil {
		return query
	}
	return query.Where(`EXISTS (
		SELECT 1 FROM merchants m
		WHERE m.id = disbursements.merchant_id AND m.admin_id = ?
	)`, *adminID)
}
