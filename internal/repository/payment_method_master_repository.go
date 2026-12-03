package repository

import (
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"gorm.io/gorm"
)

type PaymentMethodMasterRepository struct{}

func NewPaymentMethodMasterRepository() *PaymentMethodMasterRepository {
	return &PaymentMethodMasterRepository{}
}

func (r *PaymentMethodMasterRepository) FindAll(db *gorm.DB, methods *[]entity.PaymentMethodMaster) error {
	return db.Order("method_type ASC, code ASC").Find(methods).Error
}

func (r *PaymentMethodMasterRepository) FindByCode(db *gorm.DB, code string, method *entity.PaymentMethodMaster) error {
	return db.Where("code = ?", code).First(method).Error
}

func (r *PaymentMethodMasterRepository) Create(db *gorm.DB, method *entity.PaymentMethodMaster) error {
	return db.Create(method).Error
}

func (r *PaymentMethodMasterRepository) Update(db *gorm.DB, code string, updates map[string]any) error {
	return db.Model(&entity.PaymentMethodMaster{}).Where("code = ?", code).Updates(updates).Error
}

func (r *PaymentMethodMasterRepository) CountTransactions(db *gorm.DB, code string) (int64, error) {
	var count int64
	err := db.Table("transactions").Where("payment_method = ?", code).Count(&count).Error
	return count, err
}

func (r *PaymentMethodMasterRepository) Delete(db *gorm.DB, code string) (int64, error) {
	result := db.Where("code = ?", code).Delete(&entity.PaymentMethodMaster{})
	return result.RowsAffected, result.Error
}
