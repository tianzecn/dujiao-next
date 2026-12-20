package fateaihttp

import "github.com/gin-gonic/gin"

// RegisterAdminRoutes 注册管理后台 FateAI 配置、商品绑定、购卡与核销路由。
func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	admin.GET("/fateai/config", handler.GetConfig)
	admin.PUT("/fateai/config", handler.UpdateConfig)
	admin.POST("/fateai/clear-block", handler.ClearCloudflareBlock)
	admin.GET("/fateai/account", handler.GetAccount)
	admin.GET("/fateai/products", handler.ListUpstreamProducts)
	admin.GET("/fateai/bindings", handler.ListBindings)
	admin.POST("/fateai/bindings", handler.CreateBinding)
	admin.PUT("/fateai/bindings/:id", handler.UpdateBinding)
	admin.DELETE("/fateai/bindings/:id", handler.DeleteBinding)
	admin.POST("/fateai/bindings/:id/attach-form", handler.AttachOptionalForm)
	admin.GET("/fateai/purchases", handler.ListPurchases)
	admin.POST("/fateai/purchases/:id/retry", handler.RetryPurchase)
	admin.GET("/fateai/cards", handler.ListCards)
	admin.POST("/fateai/cards/:id/refresh", handler.RefreshCard)
	admin.POST("/fateai/cards/:id/redeem", handler.SubmitCardRedeem)
	admin.POST("/fateai/sync", handler.TriggerSync)
}

// RegisterPublicRoutes 註冊不需要登入的自助核銷路由。
func RegisterPublicRoutes(public gin.IRoutes, handler *StorefrontHandler, rateLimit gin.HandlerFunc) {
	public.POST("/fateai/redeem", rateLimit, handler.SubmitPublicCardRedeem)
}

// RegisterUserRoutes 注册前台会员订单 FateAI 自动核销路由。
func RegisterUserRoutes(user gin.IRoutes, handler *StorefrontHandler) {
	user.GET("/orders/:order_no/fateai", handler.GetUserOrderFateAI)
	user.POST("/orders/:order_no/fateai/cards/:card_id/redeem", handler.SubmitUserCardRedeem)
	user.POST("/orders/:order_no/fateai/cards/:card_id/refresh", handler.RefreshUserCard)
}

// RegisterGuestReadRoutes 注册前台游客订单 FateAI 状态查询路由。
func RegisterGuestReadRoutes(guestRead gin.IRoutes, handler *StorefrontHandler) {
	guestRead.GET("/orders/:order_no/fateai", handler.GetGuestOrderFateAI)
}

// RegisterGuestWriteRoutes 注册前台游客订单 FateAI 核销提交与刷新路由。
func RegisterGuestWriteRoutes(guestWrite gin.IRoutes, handler *StorefrontHandler) {
	guestWrite.POST("/orders/:order_no/fateai/cards/:card_id/redeem", handler.SubmitGuestCardRedeem)
	guestWrite.POST("/orders/:order_no/fateai/cards/:card_id/refresh", handler.RefreshGuestCard)
}
