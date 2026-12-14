package config

import (
	"github.com/paricorpdev/dashboard-pay2u-be/internal/client/msgateway"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/delivery/http/controller"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/delivery/http/middleware"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/delivery/http/route"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/repository"
	"github.com/paricorpdev/dashboard-pay2u-be/internal/usecase"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/storage/redis/v3"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

type BootstrapConfig struct {
	DB       *gorm.DB
	Redis    *redis.Storage
	App      *fiber.App
	Log      *logrus.Logger
	Validate *validator.Validate
	Config   *viper.Viper
}

func Bootstrap(config *BootstrapConfig) {

	// Repository App
	redisRepository := repository.NewRedisRepository(config.Redis, config.Log)

	// Repository
	userRepository := repository.NewUserRepository(config.Log)
	permissionRepository := repository.NewPermissionRepository(config.Log)
	merchantRepository := repository.NewMerchantRepository(config.Log)
	paymentMethodMasterRepository := repository.NewPaymentMethodMasterRepository()
	roleRepository := repository.NewRoleRepository(config.Log)
	transactionRepository := repository.NewTransactionRepository(config.Log)
	disbursementListRepository := repository.NewDisbursementListRepository()

	// Use Case
	jwtUseCase := usecase.NewJwtUseCase(config.Config, config.Log, config.Validate, redisRepository)
	authUseCase := usecase.NewAuthUseCase(config.DB, config.Config, config.Log, config.Validate, jwtUseCase, userRepository, redisRepository)
	merchantService := msgateway.NewMerchantClient(config.Config.GetString("ms_gateway.base_url"))
	merchantUseCase := usecase.NewMerchantUseCase(config.DB, config.Log, config.Validate, merchantRepository, userRepository, merchantService)
	paymentMethodMasterUseCase := usecase.NewPaymentMethodMasterUseCase(
		config.DB,
		config.Validate,
		paymentMethodMasterRepository,
		config.Config.GetString("storage.service_images_dir"),
	)
	disbursementUseCase := usecase.NewDisbursementUseCase(
		config.DB,
		config.Log,
		userRepository,
		merchantService,
		disbursementListRepository,
		config.Config.GetString("app.timezone"),
	)
	userUseCase := usecase.NewUserUseCase(config.DB, config.Log, config.Validate, userRepository, roleRepository)
	rbacUseCase := usecase.NewRBACUseCase(config.DB, config.Log, roleRepository, permissionRepository)
	analyticUseCase := usecase.NewAnalyticUseCase(config.DB, config.Log, transactionRepository, config.Config.GetString("app.timezone"))
	transactionUseCase := usecase.NewTransactionUseCase(config.DB, config.Log, transactionRepository)

	// Controller
	authController := controller.NewAuthController(authUseCase, config.Log)
	userController := controller.NewUserController(userUseCase, config.Log)
	merchantController := controller.NewMerchantController(merchantUseCase, config.Log)
	rbacController := controller.NewRBACController(rbacUseCase, config.Log)
	analyticController := controller.NewAnalyticController(analyticUseCase, config.Log)
	transactionController := controller.NewTransactionController(transactionUseCase, config.Log)
	disbursementController := controller.NewDisbursementController(disbursementUseCase, config.Log)

	paymentMethodMasterController := controller.NewPaymentMethodMasterController(paymentMethodMasterUseCase)

	// Middleware
	authMiddleware := middleware.NewAuth(config.Log, config.Config, jwtUseCase, config.DB, userRepository)
	rbacMiddleware := middleware.NewRBACMiddleware(config.DB, config.Log, permissionRepository)
	superAdminMiddleware := middleware.RequireSuperAdmin(config.DB)
	requestIDMiddleware := middleware.NewRequestIDMiddleware(config.Log)
	responseMiddleware := middleware.NewResponseMiddleware()

	routeConfig := route.RouteConfig{
		App:                           config.App,
		AuthMiddleware:                authMiddleware,
		RBACMiddleware:                rbacMiddleware,
		SuperAdminMiddleware:          superAdminMiddleware,
		RequestIDMiddleware:           requestIDMiddleware,
		ResponseMiddleware:            responseMiddleware,
		AuthController:                authController,
		UserController:                userController,
		MerchantController:            merchantController,
		RBACController:                rbacController,
		AnalyticController:            analyticController,
		TransactionController:         transactionController,
		DisbursementController:        disbursementController,
		PaymentMethodMasterController: paymentMethodMasterController,
	}
	routeConfig.Setup()
}
