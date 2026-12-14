package usecase

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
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
	ImageDir   string
}

const maxServiceImageBytes = 5 << 20

func NewPaymentMethodMasterUseCase(db *gorm.DB, validate *validator.Validate, repo *repository.PaymentMethodMasterRepository, imageDir string) *PaymentMethodMasterUseCase {
	if strings.TrimSpace(imageDir) == "" {
		imageDir = filepath.Join("storage", "service-images")
	}
	return &PaymentMethodMasterUseCase{DB: db, Validate: validate, Repository: repo, ImageDir: imageDir}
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
	if method.ImagePath != nil {
		_ = os.Remove(u.imageFilePath(*method.ImagePath))
	}
	return nil
}

func (u *PaymentMethodMasterUseCase) UploadImage(ctx *fiber.Ctx, code string, file *multipart.FileHeader) (*entity.PaymentMethodMaster, error) {
	if file == nil {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "image file is required")
	}
	if file.Size > maxServiceImageBytes {
		return nil, u.fail(ctx, fiber.StatusRequestEntityTooLarge, "image must be 5 MB or smaller")
	}

	input, err := file.Open()
	if err != nil {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "invalid image file")
	}
	defer input.Close()

	data, err := io.ReadAll(io.LimitReader(input, maxServiceImageBytes+1))
	if err != nil {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "unable to read image file")
	}
	if len(data) == 0 {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "image file is empty")
	}
	if len(data) > maxServiceImageBytes {
		return nil, u.fail(ctx, fiber.StatusRequestEntityTooLarge, "image must be 5 MB or smaller")
	}
	extension := serviceImageFormat(data)
	if extension == "" {
		return nil, u.fail(ctx, fiber.StatusBadRequest, "image must be PNG, JPEG, or WebP")
	}

	code = strings.ToUpper(strings.TrimSpace(code))
	db := u.DB.WithContext(ctx.UserContext())
	var method entity.PaymentMethodMaster
	if err := u.Repository.FindByCode(db, code, &method); errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, u.fail(ctx, fiber.StatusNotFound, "payment method not found")
	} else if err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	previousImagePath := method.ImagePath

	if err := os.MkdirAll(u.ImageDir, 0750); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	filename := uuid.NewString() + extension
	fullPath := u.imageFilePath(filename)
	if err := os.WriteFile(fullPath, data, 0640); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}

	now := time.Now().UTC()
	updates := map[string]any{"image_path": filename, "updated_at": now}
	if err := u.Repository.Update(db, code, updates); err != nil {
		_ = os.Remove(fullPath)
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if err := u.Repository.FindByCode(db, code, &method); err != nil {
		return nil, u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if previousImagePath != nil && *previousImagePath != filename {
		_ = os.Remove(u.imageFilePath(*previousImagePath))
	}
	return &method, nil
}

func (u *PaymentMethodMasterUseCase) DeleteImage(ctx *fiber.Ctx, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	db := u.DB.WithContext(ctx.UserContext())
	var method entity.PaymentMethodMaster
	if err := u.Repository.FindByCode(db, code, &method); errors.Is(err, gorm.ErrRecordNotFound) {
		return u.fail(ctx, fiber.StatusNotFound, "payment method not found")
	} else if err != nil {
		return u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if method.ImagePath == nil || *method.ImagePath == "" {
		return nil
	}
	imagePath := *method.ImagePath
	if err := u.Repository.Update(db, code, map[string]any{
		"image_path": nil,
		"updated_at": time.Now().UTC(),
	}); err != nil {
		return u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	_ = os.Remove(u.imageFilePath(imagePath))
	return nil
}

func (u *PaymentMethodMasterUseCase) GetImage(ctx *fiber.Ctx, code string) (string, string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	var method entity.PaymentMethodMaster
	if err := u.Repository.FindByCode(u.DB.WithContext(ctx.UserContext()), code, &method); errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", u.fail(ctx, fiber.StatusNotFound, "service image not found")
	} else if err != nil {
		return "", "", u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if method.ImagePath == nil || *method.ImagePath == "" {
		return "", "", u.fail(ctx, fiber.StatusNotFound, "service image not found")
	}
	filename := *method.ImagePath
	if filepath.Base(filename) != filename {
		return "", "", u.fail(ctx, fiber.StatusNotFound, "service image not found")
	}
	path := u.imageFilePath(filename)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", "", u.fail(ctx, fiber.StatusNotFound, "service image not found")
	} else if err != nil {
		return "", "", u.fail(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	contentType := "application/octet-stream"
	switch filepath.Ext(filename) {
	case ".png":
		contentType = "image/png"
	case ".jpg":
		contentType = "image/jpeg"
	case ".webp":
		contentType = "image/webp"
	}
	return path, contentType, nil
}

func serviceImageFormat(data []byte) string {
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp"
	}
	return ""
}

func (u *PaymentMethodMasterUseCase) imageFilePath(filename string) string {
	if filepath.Base(filename) != filename {
		return filepath.Join(u.ImageDir, "invalid-image-path")
	}
	return filepath.Join(u.ImageDir, filename)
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
