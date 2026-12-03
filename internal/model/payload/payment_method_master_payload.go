package payload

import (
	"errors"
	"math"
	"regexp"
	"strings"

	"github.com/go-playground/validator/v10"
)

type PaymentMethodMasterRequest struct {
	Code               string   `json:"code" validate:"required,max=50"`
	DisplayName        string   `json:"display_name" validate:"required,max=100"`
	Provider           string   `json:"provider" validate:"required,max=50"`
	MethodType         string   `json:"method_type" validate:"required,oneof=QRIS CC VA TRANSFER"`
	ProviderMethodCode string   `json:"provider_method_code" validate:"required,max=100"`
	FeeType            string   `json:"fee_type" validate:"required,oneof=FIXED RATE"`
	FeeValue           *float64 `json:"fee_value" validate:"required,gte=0"`
	MinAmount          int64    `json:"min_amount" validate:"required,gte=1"`
	MaxAmount          *int64   `json:"max_amount"`
	IsActive           *bool    `json:"is_active" validate:"required"`
}

var paymentMethodCodePattern = regexp.MustCompile(`^[A-Z0-9_-]+$`)

func (r *PaymentMethodMasterRequest) NormalizeAndValidate(validate *validator.Validate) error {
	r.Code = strings.ToUpper(strings.TrimSpace(r.Code))
	r.DisplayName = strings.TrimSpace(r.DisplayName)
	r.Provider = strings.ToLower(strings.TrimSpace(r.Provider))
	r.MethodType = strings.ToUpper(strings.TrimSpace(r.MethodType))
	r.ProviderMethodCode = strings.TrimSpace(r.ProviderMethodCode)
	r.FeeType = strings.ToUpper(strings.TrimSpace(r.FeeType))
	if !paymentMethodCodePattern.MatchString(r.Code) {
		return errors.New("code may contain only letters, numbers, underscores, and hyphens")
	}

	if err := validate.Struct(r); err != nil {
		return err
	}
	if r.FeeValue != nil && (math.IsNaN(*r.FeeValue) || math.IsInf(*r.FeeValue, 0)) {
		return errors.New("fee_value must be finite and non-negative")
	}
	if r.MaxAmount != nil && (*r.MaxAmount < 1 || *r.MaxAmount < r.MinAmount) {
		return errors.New("max_amount must be at least min_amount")
	}
	return nil
}
