package fateaihttp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	fateaiapp "github.com/dujiao-next/internal/modules/fateai/application"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	service *fateaiapp.Service
}

func NewAdminHandler(service *fateaiapp.Service) *AdminHandler {
	return &AdminHandler{service: service}
}

func (h *AdminHandler) GetConfig(c *gin.Context) {
	view, err := h.service.GetAdminConfig()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_config_fetch_failed", err)
		return
	}
	response.Success(c, view)
}

type updateConfigRequest struct {
	Enabled             *bool   `json:"enabled"`
	BaseURL             *string `json:"base_url"`
	APIKey              *string `json:"api_key"`
	ClearAPIKey         bool    `json:"clear_api_key"`
	PollIntervalSeconds *int    `json:"poll_interval_seconds"`
}

func (h *AdminHandler) UpdateConfig(c *gin.Context) {
	var req updateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	view, err := h.service.UpdateConfig(fateaiapp.UpdateConfigInput{
		Enabled:             req.Enabled,
		BaseURL:             req.BaseURL,
		APIKey:              req.APIKey,
		ClearAPIKey:         req.ClearAPIKey,
		PollIntervalSeconds: req.PollIntervalSeconds,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_config_save_failed", err)
		return
	}
	response.Success(c, view)
}

func (h *AdminHandler) ClearCloudflareBlock(c *gin.Context) {
	if err := h.service.ClearCloudflareBlock(); err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_config_save_failed", err)
		return
	}
	view, _ := h.service.GetAdminConfig()
	response.Success(c, view)
}

func (h *AdminHandler) GetAccount(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	account, err := h.service.GetAccount(ctx)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, account)
}

func (h *AdminHandler) ListUpstreamProducts(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	products, err := h.service.ListUpstreamProducts(ctx)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, products)
}

func (h *AdminHandler) ListBindings(c *gin.Context) {
	items, err := h.service.ListBindings()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_binding_fetch_failed", err)
		return
	}
	response.Success(c, items)
}

type bindingRequest struct {
	LocalProductID          uint   `json:"local_product_id" binding:"required"`
	LocalSKUID              uint   `json:"local_sku_id"`
	FateAIProductID         string `json:"fateai_product_id" binding:"required"`
	FateAIProductType       string `json:"fateai_product_type"`
	FateAISKU               string `json:"fateai_sku"`
	FateAIProductName       string `json:"fateai_product_name"`
	LastUnitPriceFen        int64  `json:"last_unit_price_fen"`
	MaxUnitPriceFen         int64  `json:"max_unit_price_fen"`
	AutoRedeemEnabled       *bool  `json:"auto_redeem_enabled"`
	AccountFieldKey         string `json:"account_field_key"`
	LinkFieldKey            string `json:"link_field_key"`
	IsActive                *bool  `json:"is_active"`
	AttachOptionalFormField bool   `json:"attach_optional_form_field"`
}

func (h *AdminHandler) CreateBinding(c *gin.Context) {
	var req bindingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	autoRedeem := true
	if req.AutoRedeemEnabled != nil {
		autoRedeem = *req.AutoRedeemEnabled
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	item, err := h.service.CreateBinding(fateaiapp.BindingInput{
		LocalProductID:          req.LocalProductID,
		LocalSKUID:              req.LocalSKUID,
		FateAIProductID:         req.FateAIProductID,
		FateAIProductType:       req.FateAIProductType,
		FateAISKU:               req.FateAISKU,
		FateAIProductName:       req.FateAIProductName,
		LastUnitPriceFen:        req.LastUnitPriceFen,
		MaxUnitPriceFen:         req.MaxUnitPriceFen,
		AutoRedeemEnabled:       autoRedeem,
		AccountFieldKey:         req.AccountFieldKey,
		LinkFieldKey:            req.LinkFieldKey,
		IsActive:                isActive,
		AttachOptionalFormField: req.AttachOptionalFormField,
	})
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *AdminHandler) UpdateBinding(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req bindingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	autoRedeem := true
	if req.AutoRedeemEnabled != nil {
		autoRedeem = *req.AutoRedeemEnabled
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	item, err := h.service.UpdateBinding(id, fateaiapp.BindingInput{
		LocalProductID:          req.LocalProductID,
		LocalSKUID:              req.LocalSKUID,
		FateAIProductID:         req.FateAIProductID,
		FateAIProductType:       req.FateAIProductType,
		FateAISKU:               req.FateAISKU,
		FateAIProductName:       req.FateAIProductName,
		LastUnitPriceFen:        req.LastUnitPriceFen,
		MaxUnitPriceFen:         req.MaxUnitPriceFen,
		AutoRedeemEnabled:       autoRedeem,
		AccountFieldKey:         req.AccountFieldKey,
		LinkFieldKey:            req.LinkFieldKey,
		IsActive:                isActive,
		AttachOptionalFormField: req.AttachOptionalFormField,
	})
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *AdminHandler) DeleteBinding(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteBinding(id); err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *AdminHandler) AttachOptionalForm(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.AttachOptionalFormSchema(id); err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, gin.H{"attached": true})
}

func (h *AdminHandler) ListPurchases(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	items, total, err := h.service.ListPurchases(fateaicontract.PurchaseListFilter{
		Page:     page,
		PageSize: pageSize,
		Status:   strings.TrimSpace(c.Query("status")),
		OrderNo:  strings.TrimSpace(c.Query("order_no")),
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_purchase_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) RetryPurchase(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	item, err := h.service.RetryPurchase(ctx, id)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *AdminHandler) ListCards(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	items, total, err := h.service.ListCardsAdmin(fateaicontract.CardListFilter{
		Page:        page,
		PageSize:    pageSize,
		RedeemState: strings.TrimSpace(c.Query("redeem_state")),
		OrderNo:     strings.TrimSpace(c.Query("order_no")),
		CardCode:    strings.TrimSpace(c.Query("card_code")),
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_card_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) RefreshCard(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	card, err := h.service.RefreshCardStatus(ctx, id, true)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}

type redeemSubmitRequest struct {
	Account string `json:"account" binding:"required"`
	Link    string `json:"link" binding:"required"`
}

func (h *AdminHandler) SubmitCardRedeem(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req redeemSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	card, err := h.service.SubmitCardRedeemByAdmin(ctx, id, req.Account, req.Link)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}

func (h *AdminHandler) TriggerSync(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	updated, err := h.service.PollIncrementalRedeems(ctx, true)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, gin.H{"updated": updated})
}

func parseUintParam(c *gin.Context, name string) (uint, bool) {
	raw := strings.TrimSpace(c.Param(name))
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || v == 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return 0, false
	}
	return uint(v), true
}

func respondFateAIError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	var apiErr *fateaicontract.APIError
	if errors.As(err, &apiErr) {
		if apiErr.IsCloudflare {
			ginutil.RespondError(c, response.CodeInternal, "error.fateai_cloudflare_blocked", nil)
			return
		}
		if apiErr.Detail != "" {
			code := response.CodeBadRequest
			switch {
			case apiErr.StatusCode == 401 || apiErr.StatusCode == 403:
				code = response.CodeForbidden
			case apiErr.StatusCode == 404:
				code = response.CodeNotFound
			case apiErr.StatusCode == 429:
				code = response.CodeTooManyRequests
			case apiErr.StatusCode >= 500:
				code = response.CodeInternal
			}
			ginutil.RespondErrorWithMsg(c, code, apiErr.Detail, nil)
			return
		}
	}

	switch {
	case errors.Is(err, fateaicontract.ErrDisabled):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_disabled", nil)
	case errors.Is(err, fateaicontract.ErrNotConfigured):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_not_configured", nil)
	case errors.Is(err, fateaicontract.ErrBindingNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.fateai_binding_not_found", nil)
	case errors.Is(err, fateaicontract.ErrBindingExists):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_binding_exists", nil)
	case errors.Is(err, fateaicontract.ErrBindingInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_binding_invalid", nil)
	case errors.Is(err, fateaicontract.ErrPurchaseNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.fateai_purchase_not_found", nil)
	case errors.Is(err, fateaicontract.ErrPurchaseStatus):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_purchase_status_invalid", nil)
	case errors.Is(err, fateaicontract.ErrCardNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.fateai_card_not_found", nil)
	case errors.Is(err, fateaicontract.ErrCardNotRedeemable):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_card_not_redeemable", nil)
	case errors.Is(err, fateaicontract.ErrRedeemInput):
		ginutil.RespondError(c, response.CodeBadRequest, "error.fateai_redeem_input_invalid", nil)
	case errors.Is(err, fateaicontract.ErrOrderNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
	case errors.Is(err, fateaicontract.ErrCloudflareBlocked):
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_cloudflare_blocked", nil)
	case errors.Is(err, fateaicontract.ErrRateLimited):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.fateai_rate_limited", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.fateai_request_failed", err)
	}
}
