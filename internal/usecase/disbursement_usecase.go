package usecase

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/client/msgateway"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/common/constants"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/exception"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/logger"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/repository"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// DisbursementUseCase reads the shared disbursement table for filtering and
// pagination, and forwards detail requests to ms-gateway.
type DisbursementUseCase struct {
	DB               *gorm.DB
	Log              *logrus.Logger
	UserRepository   *repository.UserRepository
	DisbursementList *repository.DisbursementListRepository
	MS               *msgateway.MerchantClient
	TimeLocation     *time.Location
}

func NewDisbursementUseCase(db *gorm.DB, log *logrus.Logger, userRepo *repository.UserRepository, ms *msgateway.MerchantClient, disbursementList *repository.DisbursementListRepository, timezone string) *DisbursementUseCase {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	return &DisbursementUseCase{
		DB: db, Log: log, UserRepository: userRepo, MS: ms,
		DisbursementList: disbursementList, TimeLocation: location,
	}
}

func (u *DisbursementUseCase) FindAll(ctx *fiber.Ctx, request *payload.QueryDisbursementRequest, adminID *uuid.UUID) (*payload.PageResponse[payload.DisbursementResponse], error) {
	page := request.Page
	if page < 1 {
		page = 1
	}
	limit := request.Limit
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	request.Page = page
	request.Limit = limit
	request.Status = strings.ToUpper(strings.TrimSpace(request.Status))
	switch request.Status {
	case "", "WAITING_SETTLEMENT", "PROCESSING", "SUCCESS", "FAILED", "CANCELLED":
	default:
		return nil, u.localError(ctx, fiber.StatusBadRequest, "invalid disbursement status")
	}
	if request.Month < 0 || request.Month > 12 || (request.Month != 0 && request.Year == 0) {
		return nil, u.localError(ctx, fiber.StatusBadRequest, "month requires a year and must be between 1 and 12")
	}
	if request.Year != 0 && (request.Year < 2000 || request.Year > 2100) {
		return nil, u.localError(ctx, fiber.StatusBadRequest, "year must be between 2000 and 2100")
	}
	var merchantID *uuid.UUID
	if strings.TrimSpace(request.MerchantID) != "" {
		parsedID, err := uuid.Parse(strings.TrimSpace(request.MerchantID))
		if err != nil {
			return nil, u.localError(ctx, fiber.StatusBadRequest, "merchant_id must be a UUID")
		}
		merchantID = &parsedID
	}
	var start, end *time.Time
	if request.Year != 0 {
		startMonth := request.Month
		if startMonth == 0 {
			startMonth = 1
		}
		startDate := time.Date(request.Year, time.Month(startMonth), 1, 0, 0, 0, 0, u.TimeLocation)
		endDate := startDate.AddDate(0, 1, 0)
		if request.Month == 0 {
			endDate = startDate.AddDate(1, 0, 0)
		}
		start, end = &startDate, &endDate
	}
	rows, total, err := u.DisbursementList.FindAll(u.DB.WithContext(ctx.UserContext()), request, merchantID, adminID, start, end)
	if err != nil {
		logger.WithContext(ctx, u.Log).Errorf("Failed querying disbursements: %+v", err)
		return nil, u.localError(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	data := make([]payload.DisbursementResponse, 0, len(rows))
	for i := range rows {
		data = append(data, disbursementToResponse(&rows[i]))
	}
	totalPage := int64(0)
	if total > 0 {
		totalPage = int64(math.Ceil(float64(total) / float64(limit)))
	}
	return &payload.PageResponse[payload.DisbursementResponse]{
		Data: data,
		PageMetadata: payload.PageMetadata{
			Page: page, PerPage: limit, TotalData: total, TotalPage: totalPage,
		},
	}, nil
}

func (u *DisbursementUseCase) FindMethods(ctx *fiber.Ctx, adminID *uuid.UUID) ([]string, error) {
	methods, err := u.DisbursementList.FindMethods(u.DB.WithContext(ctx.UserContext()), adminID)
	if err != nil {
		logger.WithContext(ctx, u.Log).Errorf("Failed querying disbursement methods: %+v", err)
		return nil, u.localError(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	return methods, nil
}

func (u *DisbursementUseCase) FindByID(ctx *fiber.Ctx, id string) (*payload.DisbursementDetailResponse, error) {
	masterKey, err := u.currentMSMasterKey(ctx)
	if err != nil {
		return nil, err
	}
	result, err := u.MS.GetDisbursement(ctx.UserContext(), masterKey, id)
	if err != nil {
		return nil, u.remoteError(ctx, "get disbursement", err)
	}
	return result, nil
}

func (u *DisbursementUseCase) currentMSMasterKey(ctx *fiber.Ctx) (string, error) {
	auth, ok := ctx.Locals(constants.AuthUserLocalKey).(payload.Auth)
	if !ok || auth.UUID == "" {
		return "", u.localError(ctx, fiber.StatusUnauthorized, constants.ErrUnauthorized)
	}
	userID, err := uuid.Parse(auth.UUID)
	if err != nil {
		return "", u.localError(ctx, fiber.StatusUnauthorized, constants.ErrUnauthorized)
	}
	user := new(entity.User)
	if err := u.UserRepository.FindByID(u.DB, user, userID, nil); err != nil {
		logger.WithContext(ctx, u.Log).Errorf("Failed loading dashboard user MS key: %+v", err)
		return "", u.localError(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
	}
	if user.MSMasterKey == nil || *user.MSMasterKey == "" {
		return "", u.localError(ctx, fiber.StatusForbidden, "MS key is not provisioned for this user")
	}
	return *user.MSMasterKey, nil
}

func (u *DisbursementUseCase) remoteError(ctx *fiber.Ctx, operation string, err error) error {
	logger.WithContext(ctx, u.Log).Errorf("MS disbursement service %s failed: %+v", operation, err)
	status := fiber.StatusBadGateway
	message := "disbursement service unavailable"
	var apiErr *msgateway.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case fiber.StatusBadRequest, fiber.StatusUnauthorized, fiber.StatusForbidden, fiber.StatusNotFound, fiber.StatusConflict, fiber.StatusUnprocessableEntity:
			status = apiErr.StatusCode
			message = apiErr.Message
		}
	}
	return u.localError(ctx, status, fmt.Sprintf("%s: %s", operation, message))
}

func (u *DisbursementUseCase) localError(ctx *fiber.Ctx, status int, message string) error {
	fiberErr := fiber.NewError(status, message)
	ctx.Locals(constants.Response, payload.ResponseInterface{
		Status:       constants.ResponseNameError,
		ResponseData: exception.NewHandleError(ctx, message, fiberErr),
	})
	ctx.Status(status)
	return fiberErr
}

func disbursementToResponse(row *entity.Disbursement) payload.DisbursementResponse {
	response := payload.DisbursementResponse{
		ID: row.ID.String(), TransactionID: row.TransactionID.String(), RequestID: row.RequestID,
		MerchantRef: row.MerchantRef, Provider: row.Provider,
		ProviderDisbursementRef: row.ProviderDisbursementRef, ChannelCode: row.ChannelCode,
		Amount: row.Amount, AmountAdmin: row.AmountAdmin, MDR: row.MDR, AmountDiscount: row.AmountDiscount,
		AmountTotal: row.AmountTotal, Currency: row.Currency, BeneficiaryName: row.BeneficiaryName,
		BeneficiaryBankCode: row.BeneficiaryBankCode, BeneficiaryBankName: row.BeneficiaryBankName,
		Note: row.Note, Status: row.Status, EligibleAt: row.EligibleAt, InquiryAt: row.InquiryAt,
		TransferredAt: row.TransferredAt, Attempts: row.Attempts, MaxAttempts: row.MaxAttempts,
		PaidAt: row.PaidAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.Merchant != nil {
		response.Merchant = &payload.DisbursementMerchantSummary{
			ID: row.Merchant.ID.String(), Code: row.Merchant.Code, Name: row.Merchant.Name,
		}
	}
	return response
}
