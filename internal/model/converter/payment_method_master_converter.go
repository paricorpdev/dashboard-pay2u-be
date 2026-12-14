package converter

import (
	"net/url"
	"time"

	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
)

func PaymentMethodMasterToResponse(method *entity.PaymentMethodMaster) payload.PaymentMethodMasterResponse {
	var imageURL *string
	if method.ImagePath != nil && *method.ImagePath != "" {
		value := "/api/v1/service-masters/" + url.PathEscape(method.Code) + "/image"
		imageURL = &value
	}

	return payload.PaymentMethodMasterResponse{
		Code:               method.Code,
		DisplayName:        method.DisplayName,
		Provider:           method.Provider,
		MethodType:         method.MethodType,
		ProviderMethodCode: method.ProviderMethodCode,
		FeeType:            method.FeeType,
		FeeValue:           method.FeeValue,
		MinAmount:          method.MinAmount,
		MaxAmount:          method.MaxAmount,
		ImageURL:           imageURL,
		IsActive:           method.IsActive,
		CreatedAt:          method.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          method.UpdatedAt.Format(time.RFC3339),
	}
}

func PaymentMethodMastersToResponses(methods []entity.PaymentMethodMaster) []payload.PaymentMethodMasterResponse {
	responses := make([]payload.PaymentMethodMasterResponse, 0, len(methods))
	for i := range methods {
		responses = append(responses, PaymentMethodMasterToResponse(&methods[i]))
	}
	return responses
}
