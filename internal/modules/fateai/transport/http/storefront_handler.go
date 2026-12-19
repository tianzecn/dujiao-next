package fateaihttp

import (
	"context"
	"strings"
	"time"

	fateaiapp "github.com/dujiao-next/internal/modules/fateai/application"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type StorefrontHandler struct {
	service *fateaiapp.Service
}

func NewStorefrontHandler(service *fateaiapp.Service) *StorefrontHandler {
	return &StorefrontHandler{service: service}
}

func (h *StorefrontHandler) GetUserOrderFateAI(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	view, err := h.service.GetOrderViewForUser(orderNo, userID)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, view)
}

func (h *StorefrontHandler) SubmitUserCardRedeem(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	cardID, ok := parseUintParam(c, "card_id")
	if !ok || orderNo == "" {
		return
	}
	var req redeemSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	card, err := h.service.SubmitCardRedeemByUser(ctx, orderNo, userID, cardID, req.Account, req.Link)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}

func (h *StorefrontHandler) RefreshUserCard(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	cardID, ok := parseUintParam(c, "card_id")
	if !ok || orderNo == "" {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	card, err := h.service.RefreshCardByUser(ctx, orderNo, userID, cardID)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}

func (h *StorefrontHandler) GetGuestOrderFateAI(c *gin.Context) {
	email, password, ok := ginutil.GetGuestCredentials(c)
	if !ok || email == "" || password == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.guest_email_required", nil)
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	view, err := h.service.GetOrderViewForGuest(orderNo, email, password)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, view)
}

func (h *StorefrontHandler) SubmitGuestCardRedeem(c *gin.Context) {
	email, password, ok := ginutil.GetGuestCredentials(c)
	if !ok || email == "" || password == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.guest_email_required", nil)
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	cardID, ok := parseUintParam(c, "card_id")
	if !ok || orderNo == "" {
		return
	}
	var req redeemSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	card, err := h.service.SubmitCardRedeemByGuest(ctx, orderNo, email, password, cardID, req.Account, req.Link)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}

func (h *StorefrontHandler) RefreshGuestCard(c *gin.Context) {
	email, password, ok := ginutil.GetGuestCredentials(c)
	if !ok || email == "" || password == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.guest_email_required", nil)
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	cardID, ok := parseUintParam(c, "card_id")
	if !ok || orderNo == "" {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	card, err := h.service.RefreshCardByGuest(ctx, orderNo, email, password, cardID)
	if err != nil {
		respondFateAIError(c, err)
		return
	}
	response.Success(c, card)
}
