package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/common/constants"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/exception"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/model/payload"
	"gorm.io/gorm"
)

func RequireSuperAdmin(db *gorm.DB) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		auth := GetUser(ctx)
		userID, err := uuid.Parse(auth.UUID)
		if err != nil || userID == uuid.Nil {
			return accessError(ctx, fiber.StatusUnauthorized, constants.ErrUnauthorized)
		}
		var count int64
		if err := db.WithContext(ctx.UserContext()).Table("roles").
			Joins("JOIN user_roles ON user_roles.role_id = roles.id").
			Where("user_roles.user_id = ? AND roles.code = ?", userID, constants.RoleSuperAdmin).
			Count(&count).Error; err != nil {
			return accessError(ctx, fiber.StatusInternalServerError, constants.ErrInternalServerError)
		}
		if count == 0 {
			return accessError(ctx, fiber.StatusForbidden, constants.ErrForbiddenAccess)
		}
		return ctx.Next()
	}
}

func RequireDashboardAdminOrSuperAdmin() fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		auth := GetUser(ctx)
		if auth.UUID == "" {
			return accessError(ctx, fiber.StatusUnauthorized, constants.ErrUnauthorized)
		}
		for _, role := range auth.Roles {
			if role == constants.RoleAdmin || role == constants.RoleSuperAdmin {
				return ctx.Next()
			}
		}
		return accessError(ctx, fiber.StatusForbidden, constants.ErrForbiddenAccess)
	}
}

func accessError(ctx *fiber.Ctx, status int, message string) error {
	fiberErr := fiber.NewError(status, message)
	ctx.Locals(constants.Response, payload.ResponseInterface{
		Status:       constants.ResponseNameError,
		ResponseData: exception.NewHandleError(ctx, message, fiberErr),
	})
	ctx.Status(status)
	return fiberErr
}
