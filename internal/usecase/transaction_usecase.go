package usecase

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/common/constants"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/entity"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/exception"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/logger"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/converter"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/repository"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type TransactionUseCase struct {
	DB                    *gorm.DB
	Log                   *logrus.Logger
	TransactionRepository *repository.TransactionRepository
}

func NewTransactionUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	trxRepo *repository.TransactionRepository,
) *TransactionUseCase {
	return &TransactionUseCase{
		DB:                    db,
		Log:                   log,
		TransactionRepository: trxRepo,
	}
}

// FindAll returns a paginated and filtered list of transactions.
func (u *TransactionUseCase) FindAll(ctx *fiber.Ctx, req *payload.QueryTransactionRequest, adminID *uuid.UUID) (*payload.PageResponse[payload.TransactionResponse], error) {
	var transactions []entity.Transaction
	paging, err := u.TransactionRepository.FindAllWithFilter(u.DB, req, &transactions, adminID)
	if err != nil {
		logger.WithContext(ctx, u.Log).Errorf("Failed querying transactions: %+v", err)
		ctx.Locals(constants.Response, payload.ResponseInterface{
			Status:       constants.ResponseNameError,
			ResponseData: exception.NewHandleError(ctx, constants.ErrInternalServerError, fiber.ErrInternalServerError),
		})
		ctx.Status(fiber.StatusInternalServerError)
		return nil, fiber.ErrInternalServerError
	}

	return &payload.PageResponse[payload.TransactionResponse]{
		Data:         converter.TransactionsToResponses(transactions),
		PageMetadata: *paging,
	}, nil
}

func (u *TransactionUseCase) GetBundlingReport(ctx *fiber.Ctx, req *payload.BundlingReportRequest, adminID *uuid.UUID) (*payload.BundlingReportResponse, error) {
	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		location = time.Local
	}
	start, startErr := time.ParseInLocation("2006-01-02", req.StartDate, location)
	end, endErr := time.ParseInLocation("2006-01-02", req.EndDate, location)
	if startErr != nil || endErr != nil || !start.Before(end) {
		ctx.Locals(constants.Response, payload.ResponseInterface{
			Status:       constants.ResponseNameError,
			ResponseData: exception.NewHandleError(ctx, constants.ErrInvalidRequest, fiber.ErrBadRequest),
		})
		ctx.Status(fiber.StatusBadRequest)
		return nil, fiber.ErrBadRequest
	}

	totals, err := u.TransactionRepository.GetBundlingTotals(u.DB, start, end, req, adminID)
	if err == nil {
		var trend []repository.RawBundlingTrendItem
		trend, err = u.TransactionRepository.GetBundlingTrend(u.DB, start, end, req, adminID)
		if err == nil {
			response := &payload.BundlingReportResponse{
				Totals: make([]payload.BundlingAmountTotal, 0, len(totals)),
				Trend:  make([]payload.BundlingTrendItem, 0, len(trend)),
			}
			for _, total := range totals {
				response.Totals = append(response.Totals, payload.BundlingAmountTotal{
					Type: total.Type, Amount: total.Amount, TransactionCount: total.TransactionCount,
				})
			}
			for _, item := range trend {
				response.Trend = append(response.Trend, payload.BundlingTrendItem{
					Period: item.Period, Type: item.Type, Amount: item.Amount,
				})
			}
			return response, nil
		}
	}

	logger.WithContext(ctx, u.Log).Errorf("Failed querying bundling report: %+v", err)
	ctx.Locals(constants.Response, payload.ResponseInterface{
		Status:       constants.ResponseNameError,
		ResponseData: exception.NewHandleError(ctx, constants.ErrInternalServerError, fiber.ErrInternalServerError),
	})
	ctx.Status(fiber.StatusInternalServerError)
	return nil, fiber.ErrInternalServerError
}

func (u *TransactionUseCase) FindPaymentMethods(ctx *fiber.Ctx) ([]string, error) {
	methods, err := u.TransactionRepository.FindPaymentMethods(u.DB)
	if err != nil {
		logger.WithContext(ctx, u.Log).Errorf("Failed querying transaction payment methods: %+v", err)
		ctx.Locals(constants.Response, payload.ResponseInterface{
			Status:       constants.ResponseNameError,
			ResponseData: exception.NewHandleError(ctx, constants.ErrInternalServerError, fiber.ErrInternalServerError),
		})
		ctx.Status(fiber.StatusInternalServerError)
		return nil, fiber.ErrInternalServerError
	}
	return methods, nil
}

// FindByID returns detailed transaction info including merchant and webhook dispatches.
func (u *TransactionUseCase) FindByID(ctx *fiber.Ctx, id uuid.UUID, adminID *uuid.UUID) (*payload.TransactionDetailResponse, error) {
	var trx entity.Transaction
	if err := u.TransactionRepository.FindByID(u.DB, &trx, id, adminID); err != nil {
		logger.WithContext(ctx, u.Log).Warnf("Transaction not found: %s", id.String())
		ctx.Locals(constants.Response, payload.ResponseInterface{
			Status:       constants.ResponseNameError,
			ResponseData: exception.NewHandleError(ctx, constants.ErrTransactionNotFound, fiber.ErrNotFound),
		})
		ctx.Status(fiber.StatusNotFound)
		return nil, fiber.ErrNotFound
	}

	return converter.TransactionToDetailResponse(&trx), nil
}
