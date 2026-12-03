package controller

import (
	"github.com/gofiber/fiber/v2"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/common/constants"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/exception"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/usecase"
)

type PaymentMethodMasterController struct {
	UseCase *usecase.PaymentMethodMasterUseCase
}

func NewPaymentMethodMasterController(useCase *usecase.PaymentMethodMasterUseCase) *PaymentMethodMasterController {
	return &PaymentMethodMasterController{UseCase: useCase}
}

func (c *PaymentMethodMasterController) FindAll(ctx *fiber.Ctx) error {
	response, err := c.UseCase.FindAll(ctx)
	if err != nil {
		return err
	}
	ctx.Locals(constants.Response, payload.ResponseInterface{Status: constants.ResponseNameSuccess, ResponseData: response})
	ctx.Status(fiber.StatusOK)
	return nil
}

func (c *PaymentMethodMasterController) Create(ctx *fiber.Ctx) error {
	request := new(payload.PaymentMethodMasterRequest)
	if err := ctx.BodyParser(request); err != nil {
		return c.badRequest(ctx)
	}
	response, err := c.UseCase.Create(ctx, request)
	if err != nil {
		return err
	}
	ctx.Locals(constants.Response, payload.ResponseInterface{Status: constants.ResponseNameSuccess, ResponseData: response})
	ctx.Status(fiber.StatusCreated)
	return nil
}

func (c *PaymentMethodMasterController) Update(ctx *fiber.Ctx) error {
	request := new(payload.PaymentMethodMasterRequest)
	if err := ctx.BodyParser(request); err != nil {
		return c.badRequest(ctx)
	}
	response, err := c.UseCase.Update(ctx, ctx.Params("code"), request)
	if err != nil {
		return err
	}
	ctx.Locals(constants.Response, payload.ResponseInterface{Status: constants.ResponseNameSuccess, ResponseData: response})
	ctx.Status(fiber.StatusOK)
	return nil
}

func (c *PaymentMethodMasterController) Delete(ctx *fiber.Ctx) error {
	if err := c.UseCase.Delete(ctx, ctx.Params("code")); err != nil {
		return err
	}
	ctx.Locals(constants.Response, payload.ResponseInterface{Status: constants.ResponseNameSuccess, ResponseData: fiber.Map{"deleted": true}})
	ctx.Status(fiber.StatusOK)
	return nil
}

func (c *PaymentMethodMasterController) badRequest(ctx *fiber.Ctx) error {
	ctx.Locals(constants.Response, payload.ResponseInterface{
		Status:       constants.ResponseNameError,
		ResponseData: exception.NewHandleError(ctx, constants.ErrInvalidRequest, fiber.ErrBadRequest),
	})
	ctx.Status(fiber.StatusBadRequest)
	return fiber.ErrBadRequest
}
