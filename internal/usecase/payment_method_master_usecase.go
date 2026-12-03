package usecase

import (
	"errors"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/common/constants"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/exception"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/repository"
	"gorm.io/gorm"
)

type PaymentMethodMasterUseCase struct {
	DB         *gorm.DB
	Validate   *validator.Validate
	Repository *repository.PaymentMethodMasterRepository
}

func NewPaymentMethodMasterUseCase(db *gorm.DB, validate *validator.Validate, repo *repository.PaymentMethodMasterRepository) *PaymentMethodMasterUseCase {
	return &PaymentMethodMasterUseCase{DB: db, Validate: validate, Repository: repo}
}

func (u *PaymentMethodMasterUseCase) FindAll(ctx *fiber.Ctx) ([]entity.PaymentMethodMaster, error) {
	methods := make([]entity.PaymentMethodMaster, 0)
	if err := u.Repository.FindAll(u.DB.WithContext(ctx.UserContext()), &methods); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	return methods, nil
}

func (u *PaymentMethodMasterUseCase) Create(ctx *fiber.Ctx, request *payload.PaymentMethodMasterRequest) (*entity.PaymentMethodMaster, error) {
	if err := u.validateRequest(ctx, request); err != nil {
		return nil, err
	}
	db := u.DB.WithContext(ctx.UserContext())
	var existing entity.PaymentMethodMaster
	err := u.Repository.FindByCode(db, request.Code, &existing)
	if err == nil {
		return nil, u.fail(ctx, fiber.StatusConflict, "payment method code already exists")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	now := time.Now().UTC()
	method := &entity.PaymentMethodMaster{
		Code: request.Code, DisplayName: request.DisplayName, Provider: request.Provider,
		MethodType: request.MethodType, ProviderMethodCode: request.ProviderMethodCode,
		FeeType: request.FeeType, FeeValue: *request.FeeValue, MinAmount: request.MinAmount,
		MaxAmount: request.MaxAmount, IsActive: *request.IsActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := u.Repository.Create(db, method); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	return method, nil
}

func (u *PaymentMethodMasterUseCase) Update(ctx *fiber.Ctx, code string, request *payload.PaymentMethodMasterRequest) (*entity.PaymentMethodMaster, error) {
	if err := u.validateRequest(ctx, request); err != nil {
		return nil, err
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if request.Code != code {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "payment method code cannot be changed")
	}
	db := u.DB.WithContext(ctx.UserContext())
	var method entity.PaymentMethodMaster
	if err := u.Repository.FindByCode(db, code, &method); errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, u.fail(ctx, fiber.StatusNotFound, "payment method not found")
	} else if err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	updates := map[string]any{
		"display_name": request.DisplayName, "provider": request.Provider,
		"method_type": request.MethodType, "provider_method_code": request.ProviderMethodCode,
		"fee_type": request.FeeType, "fee_value": *request.FeeValue,
		"min_amount": request.MinAmount, "max_amount": request.MaxAmount,
		"is_active": *request.IsActive, "updated_at": time.Now().UTC(),
	}
	if err := u.Repository.Update(db, code, updates); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if err := u.Repository.FindByCode(db, code, &method); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	return &method, nil
}

func (u *PaymentMethodMasterUseCase) Delete(ctx *fiber.Ctx, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	db := u.DB.WithContext(ctx.UserContext())
	var method entity.PaymentMethodMaster
	if err := u.Repository.FindByCode(db, code, &method); errors.Is(err, gorm.ErrRecordNotFound) {
		return u.fail(ctx, fiber.StatusNotFound, "payment method not found")
	} else if err != nil {
		return u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if method.IsActive {
		return u.fail(ctx, fiber.StatusConflict, "deactivate payment method before deleting it")
	}
	count, err := u.Repository.CountTransactions(db, code)
	if err != nil {
		return u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if count > 0 {
		return u.fail(ctx, fiber.StatusConflict, "payment method has transactions and cannot be deleted")
	}
	deleted, err := u.Repository.Delete(db, code)
	if err != nil {
		return u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if deleted == 0 {
		return u.fail(ctx, fiber.StatusNotFound, "payment method not found")
	}
	return nil
}

func (u *PaymentMethodMasterUseCase) validateRequest(ctx *fiber.Ctx, request *payload.PaymentMethodMasterRequest) error {
	if err := request.NormalizeAndValidate(u.Validate); err != nil {
		return u.fail(ctx, fiber.StatusBadRequest, err.Error())
	}
	return nil
}

func (u *PaymentMethodMasterUseCase) fail(ctx *fiber.Ctx, status int, message string) error {
	fiberErr := fiber.NewError(status, message)
	ctx.Locals(constants.Response, payload.ResponseInterface{
		Status:       constants.ResponseNameError,
		ResponseData: exception.NewHandleError(ctx, message, fiberErr),
	})
	ctx.Status(status)
	return fiberErr
}
