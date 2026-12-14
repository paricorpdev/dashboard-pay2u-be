package payload

type PaymentMethodMasterResponse struct {
	Code               string  `json:"code"`
	DisplayName        string  `json:"display_name"`
	Provider           string  `json:"provider"`
	MethodType         string  `json:"method_type"`
	ProviderMethodCode string  `json:"provider_method_code"`
	FeeType            string  `json:"fee_type"`
	FeeValue           float64 `json:"fee_value"`
	MinAmount          int64   `json:"min_amount"`
	MaxAmount          *int64  `json:"max_amount"`
	ImageURL           *string `json:"image_url"`
	IsActive           bool    `json:"is_active"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}
