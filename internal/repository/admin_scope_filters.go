package repository

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func filterTransactionsByAdmin(query *gorm.DB, adminID *uuid.UUID) *gorm.DB {
	if adminID == nil {
		return query
	}
	return query.Where(`EXISTS (
		SELECT 1 FROM merchants m
		WHERE m.id = transactions.merchant_id AND m.admin_id = ?
	)`, *adminID)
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
