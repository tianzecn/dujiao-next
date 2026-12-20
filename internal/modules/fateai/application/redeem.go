package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/logger"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	manualRefreshCooldown = 5 * time.Second
	maxCursorLookback     = 6*24*time.Hour + 23*time.Hour
)

// CardView 前台与管理端通用的卡密核销视图（包含完整卡密明文与核销进度）。
type CardView struct {
	ID                    uint                           `json:"id"`
	PurchaseID            uint                           `json:"purchase_id"`
	LocalOrderID          uint                           `json:"local_order_id"`
	LocalOrderNo          string                         `json:"local_order_no"`
	Seq                   int                            `json:"seq"`
	FateAIOrderNo         string                         `json:"fateai_order_no"`
	FateAIProductID       string                         `json:"fateai_product_id"`
	FateAISKU             string                         `json:"fateai_sku"`
	ItemType              string                         `json:"item_type"`
	CardCode              string                         `json:"card_code"`
	CardStatus            string                         `json:"card_status"`
	ExpiresAt             *time.Time                     `json:"expires_at,omitempty"`
	RedeemState           string                         `json:"redeem_state"`
	Retryable             bool                           `json:"retryable"`
	CanSubmit             bool                           `json:"can_submit"`
	AttemptCount          int                            `json:"attempt_count"`
	SubmittedAccount      string                         `json:"submitted_account,omitempty"`
	MaskedLink            string                         `json:"masked_link,omitempty"`
	UpstreamOrderNo       string                         `json:"upstream_order_no,omitempty"`
	RedeemMessage         string                         `json:"redeem_message,omitempty"`
	RedeemedAccount       string                         `json:"redeemed_account,omitempty"`
	RedeemedAt            *time.Time                     `json:"redeemed_at,omitempty"`
	Attempts              []fateaicontract.RedeemAttempt `json:"attempts"`
	LastErrorCode         string                         `json:"last_error_code,omitempty"`
	LastErrorMessage      string                         `json:"last_error_message,omitempty"`
	LastUpstreamUpdatedAt *time.Time                     `json:"last_upstream_updated_at,omitempty"`
	UpdatedAt             time.Time                      `json:"updated_at"`
}

// PurchaseSummaryView 前台订单页展示的购卡任务摘要。
type PurchaseSummaryView struct {
	ID                uint       `json:"id"`
	LocalOrderID      uint       `json:"local_order_id"`
	LocalOrderNo      string     `json:"local_order_no"`
	FateAIProductID   string     `json:"fateai_product_id"`
	FateAIProductType string     `json:"fateai_product_type"`
	FateAISKU         string     `json:"fateai_sku"`
	Quantity          int        `json:"quantity"`
	Status            string     `json:"status"`
	AutoRedeemEnabled bool       `json:"auto_redeem_enabled"`
	CheckoutAccount   string     `json:"checkout_account,omitempty"`
	LastErrorCode     string     `json:"last_error_code,omitempty"`
	LastErrorMessage  string     `json:"last_error_message,omitempty"`
	PurchasedAt       *time.Time `json:"purchased_at,omitempty"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// OrderFateAIView 订单详情页所需的 FateAI 全量视图。
type OrderFateAIView struct {
	OrderNo   string                `json:"order_no"`
	HasFateAI bool                  `json:"has_fateai"`
	Purchases []PurchaseSummaryView `json:"purchases"`
	Cards     []CardView            `json:"cards"`
}

// PublicRedeemView 是公開自助核銷中心使用的最小回應，避免暴露本地訂單資料。
type PublicRedeemView struct {
	CardStatus    string     `json:"card_status"`
	RedeemState   string     `json:"redeem_state"`
	Retryable     bool       `json:"retryable"`
	CanSubmit     bool       `json:"can_submit"`
	AttemptCount  int        `json:"attempt_count"`
	RedeemedAt    *time.Time `json:"redeemed_at,omitempty"`
	RedeemMessage string     `json:"redeem_message,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toPublicRedeemView(view CardView) PublicRedeemView {
	return PublicRedeemView{
		CardStatus:    view.CardStatus,
		RedeemState:   view.RedeemState,
		Retryable:     view.Retryable,
		CanSubmit:     view.CanSubmit,
		AttemptCount:  view.AttemptCount,
		RedeemedAt:    view.RedeemedAt,
		RedeemMessage: view.RedeemMessage,
		UpdatedAt:     view.UpdatedAt,
	}
}

func toCardView(card *fateaidomain.Card) CardView {
	if card == nil {
		return CardView{}
	}
	attempts := make([]fateaicontract.RedeemAttempt, 0)
	if strings.TrimSpace(card.AttemptsJSON) != "" {
		_ = json.Unmarshal([]byte(card.AttemptsJSON), &attempts)
	}
	return CardView{
		ID:                    card.ID,
		PurchaseID:            card.PurchaseID,
		LocalOrderID:          card.LocalOrderID,
		LocalOrderNo:          card.LocalOrderNo,
		Seq:                   card.Seq,
		FateAIOrderNo:         card.FateAIOrderNo,
		FateAIProductID:       card.FateAIProductID,
		FateAISKU:             card.FateAISKU,
		ItemType:              card.ItemType,
		CardCode:              card.CardCode,
		CardStatus:            card.CardStatus,
		ExpiresAt:             card.ExpiresAt,
		RedeemState:           card.RedeemState,
		Retryable:             card.Retryable,
		CanSubmit:             card.CanSubmitRedeem(),
		AttemptCount:          card.AttemptCount,
		SubmittedAccount:      card.SubmittedAccount,
		MaskedLink:            card.MaskedLink,
		UpstreamOrderNo:       card.UpstreamOrderNo,
		RedeemMessage:         card.RedeemMessage,
		RedeemedAccount:       card.RedeemedAccount,
		RedeemedAt:            card.RedeemedAt,
		Attempts:              attempts,
		LastErrorCode:         card.LastErrorCode,
		LastErrorMessage:      card.LastErrorMessage,
		LastUpstreamUpdatedAt: card.LastUpstreamUpdatedAt,
		UpdatedAt:             card.UpdatedAt,
	}
}

func (s *Service) buildOrderView(order *fateaicontract.LocalOrderSnapshot) (*OrderFateAIView, error) {
	if order == nil {
		return nil, fateaicontract.ErrOrderNotFound
	}
	orderIDs := collectOrderIDs(order)
	purchases, err := s.store.ListPurchasesByOrderIDs(orderIDs)
	if err != nil {
		return nil, err
	}
	cards, err := s.store.ListCardsByOrderIDs(orderIDs)
	if err != nil {
		return nil, err
	}

	view := &OrderFateAIView{
		OrderNo:   order.OrderNo,
		HasFateAI: len(purchases) > 0 || len(cards) > 0,
		Purchases: make([]PurchaseSummaryView, 0, len(purchases)),
		Cards:     make([]CardView, 0, len(cards)),
	}
	for i := range purchases {
		p := &purchases[i]
		view.Purchases = append(view.Purchases, PurchaseSummaryView{
			ID:                p.ID,
			LocalOrderID:      p.LocalOrderID,
			LocalOrderNo:      p.LocalOrderNo,
			FateAIProductID:   p.FateAIProductID,
			FateAIProductType: p.FateAIProductType,
			FateAISKU:         p.FateAISKU,
			Quantity:          p.Quantity,
			Status:            p.Status,
			AutoRedeemEnabled: p.AutoRedeemEnabled,
			CheckoutAccount:   p.CheckoutAccount,
			LastErrorCode:     p.LastErrorCode,
			LastErrorMessage:  p.LastErrorMessage,
			PurchasedAt:       p.PurchasedAt,
			UpdatedAt:         p.UpdatedAt,
		})
	}
	for i := range cards {
		view.Cards = append(view.Cards, toCardView(&cards[i]))
	}
	return view, nil
}

// GetOrderViewForUser 查询已登录会员订单的 FateAI 卡密与核销进度。
func (s *Service) GetOrderViewForUser(orderNo string, userID uint) (*OrderFateAIView, error) {
	order, err := s.orders.GetByOrderNoForUser(orderNo, userID)
	if err != nil {
		return nil, err
	}
	return s.buildOrderView(order)
}

// GetOrderViewForGuest 查询游客订单的 FateAI 卡密与核销进度。
func (s *Service) GetOrderViewForGuest(orderNo, email, password string) (*OrderFateAIView, error) {
	order, err := s.orders.GetByOrderNoForGuest(orderNo, email, password)
	if err != nil {
		return nil, err
	}
	return s.buildOrderView(order)
}

// SubmitCardRedeemByUser 会员在订单详情页自助提交或重试单张卡密核销。
func (s *Service) SubmitCardRedeemByUser(ctx context.Context, orderNo string, userID, cardID uint, account, link string) (*CardView, error) {
	order, err := s.orders.GetByOrderNoForUser(orderNo, userID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, fateaicontract.ErrOrderNotFound
	}
	if err := s.verifyCardBelongsToOrder(order, cardID); err != nil {
		return nil, err
	}
	return s.submitCardRedeemInternal(ctx, cardID, account, link)
}

// SubmitCardRedeemByGuest 游客在查单详情页自助提交或重试单张卡密核销。
func (s *Service) SubmitCardRedeemByGuest(ctx context.Context, orderNo, email, password string, cardID uint, account, link string) (*CardView, error) {
	order, err := s.orders.GetByOrderNoForGuest(orderNo, email, password)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, fateaicontract.ErrOrderNotFound
	}
	if err := s.verifyCardBelongsToOrder(order, cardID); err != nil {
		return nil, err
	}
	return s.submitCardRedeemInternal(ctx, cardID, account, link)
}

// SubmitCardRedeemByAdmin 管理员代提交或重试单张卡密核销。
func (s *Service) SubmitCardRedeemByAdmin(ctx context.Context, cardID uint, account, link string) (*CardView, error) {
	return s.submitCardRedeemInternal(ctx, cardID, account, link)
}

// SubmitCardRedeemPublic 由公開自助核銷中心使用卡密查找卡片並提交核銷。
// 卡密本身是提交者的授權憑證，回應只包含核銷狀態，不暴露本地訂單資訊。
func (s *Service) SubmitCardRedeemPublic(ctx context.Context, cardCode, account, link string) (*PublicRedeemView, error) {
	card, err := s.store.GetCardByCode(strings.TrimSpace(cardCode))
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, fateaicontract.ErrCardNotFound
	}
	view, err := s.submitCardRedeemInternal(ctx, card.ID, account, link)
	if err != nil {
		return nil, err
	}
	publicView := toPublicRedeemView(*view)
	return &publicView, nil
}

// RefreshCardByUser 会员手动刷新单张卡密核销状态（带防频刷冷却）。
func (s *Service) RefreshCardByUser(ctx context.Context, orderNo string, userID, cardID uint) (*CardView, error) {
	order, err := s.orders.GetByOrderNoForUser(orderNo, userID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, fateaicontract.ErrOrderNotFound
	}
	if err := s.verifyCardBelongsToOrder(order, cardID); err != nil {
		return nil, err
	}
	return s.RefreshCardStatus(ctx, cardID, false)
}

// RefreshCardByGuest 游客手动刷新单张卡密核销状态（带防频刷冷却）。
func (s *Service) RefreshCardByGuest(ctx context.Context, orderNo, email, password string, cardID uint) (*CardView, error) {
	order, err := s.orders.GetByOrderNoForGuest(orderNo, email, password)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, fateaicontract.ErrOrderNotFound
	}
	if err := s.verifyCardBelongsToOrder(order, cardID); err != nil {
		return nil, err
	}
	return s.RefreshCardStatus(ctx, cardID, false)
}

// ListCardsAdmin 管理端分页列出卡密与核销状态。
func (s *Service) ListCardsAdmin(filter fateaicontract.CardListFilter) ([]CardView, int64, error) {
	cards, total, err := s.store.ListCards(filter)
	if err != nil {
		return nil, 0, err
	}
	views := make([]CardView, 0, len(cards))
	for i := range cards {
		views = append(views, toCardView(&cards[i]))
	}
	return views, total, nil
}

func (s *Service) verifyCardBelongsToOrder(order *fateaicontract.LocalOrderSnapshot, cardID uint) error {
	card, err := s.store.GetCardByID(cardID)
	if err != nil {
		return err
	}
	if card == nil {
		return fateaicontract.ErrCardNotFound
	}
	allowed := make(map[uint]struct{})
	for _, id := range collectOrderIDs(order) {
		allowed[id] = struct{}{}
	}
	if _, ok := allowed[card.LocalOrderID]; !ok {
		return fateaicontract.ErrCardNotFound
	}
	return nil
}

func (s *Service) submitCardRedeemInternal(ctx context.Context, cardID uint, account, link string) (*CardView, error) {
	account = strings.TrimSpace(account)
	link = strings.TrimSpace(link)
	if account == "" || len(account) > 255 || !isValidVerifyLink(link) {
		return nil, fateaicontract.ErrRedeemInput
	}

	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, fateaicontract.ErrDisabled
	}
	if cfg.APIKey == "" {
		return nil, fateaicontract.ErrNotConfigured
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return nil, err
	}

	now := time.Now()
	claimed, err := s.store.ClaimCardForRedeem(cardID, account, now)
	if err != nil {
		return nil, err
	}

	resp, submitErr := s.client.SubmitRedeem(ctx, cfg.BaseURL, cfg.APIKey, fateaicontract.RedeemSubmitRequest{
		CardCode:       claimed.CardCode,
		Account:        account,
		Link:           link,
		IdempotencyKey: claimed.CurrentIdempotencyKey,
	})
	if submitErr != nil {
		s.recordClientError(submitErr)
		return s.handleRedeemSubmitError(ctx, cfg, claimed, submitErr)
	}

	if _, applyErr := s.applyRedeemRecord(claimed, &resp.Redeem, true); applyErr != nil {
		return nil, applyErr
	}
	_ = s.syncOrderFulfillment(claimed.LocalOrderID)

	logger.Infow("fateai_redeem_submitted",
		"card_id", claimed.ID,
		"local_order_id", claimed.LocalOrderID,
		"masked_card", fateaidomain.MaskCardCode(claimed.CardCode),
		"state", resp.Redeem.State,
		"replayed", resp.Replayed,
	)

	updated, err := s.store.GetCardByID(claimed.ID)
	if err != nil {
		return nil, err
	}
	view := toCardView(updated)
	return &view, nil
}

func (s *Service) handleRedeemSubmitError(ctx context.Context, cfg *resolvedRuntimeConfig, card *fateaidomain.Card, err error) (*CardView, error) {
	now := time.Now()
	var apiErr *fateaicontract.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "card_locked", "card_redeemed", "card_manual_review", "card_voided", "card_expired", "card_unavailable":
			// 立即拉取单卡真实状态对齐本地
			if fetched, getErr := s.client.GetRedeem(ctx, cfg.BaseURL, cfg.APIKey, card.CardCode); getErr == nil && fetched != nil {
				_, _ = s.applyRedeemRecord(card, &fetched.Redeem, true)
				_ = s.syncOrderFulfillment(card.LocalOrderID)
			} else {
				_ = s.store.UpdateCardFields(card.ID, map[string]interface{}{
					"redeem_state":       fateaidomain.RedeemStateFailed,
					"retryable":          false,
					"last_error_code":    apiErr.Code,
					"last_error_message": apiErr.Detail,
					"last_request_id":    apiErr.RequestID,
					"updated_at":         now,
				})
			}
			return nil, apiErr
		case "invalid_account", "invalid_link", "invalid_card_format", "duplicate_expired_inquiry_id", "invalid_request", "invalid_idempotency_key":
			// 输入参数或过期链接错误：回退为可重新提交状态，让买家更换新链接再试
			rollbackState := fateaidomain.RedeemStateNotSubmitted
			if card.AttemptCount > 1 {
				rollbackState = fateaidomain.RedeemStateFailed
			}
			_ = s.store.UpdateCardFields(card.ID, map[string]interface{}{
				"redeem_state":       rollbackState,
				"retryable":          true,
				"last_error_code":    apiErr.Code,
				"last_error_message": apiErr.Detail,
				"last_request_id":    apiErr.RequestID,
				"updated_at":         now,
			})
			return nil, apiErr
		default:
			rollbackState := fateaidomain.RedeemStateNotSubmitted
			if card.AttemptCount > 1 {
				rollbackState = fateaidomain.RedeemStateFailed
			}
			_ = s.store.UpdateCardFields(card.ID, map[string]interface{}{
				"redeem_state":       rollbackState,
				"retryable":          true,
				"last_error_code":    apiErr.Code,
				"last_error_message": apiErr.Detail,
				"last_request_id":    apiErr.RequestID,
				"updated_at":         now,
			})
			return nil, apiErr
		}
	}

	// 网络超时/断开：先查询单卡状态确认上游是否已受理，避免误回退
	if fetched, getErr := s.client.GetRedeem(ctx, cfg.BaseURL, cfg.APIKey, card.CardCode); getErr == nil && fetched != nil {
		if _, applyErr := s.applyRedeemRecord(card, &fetched.Redeem, true); applyErr == nil {
			_ = s.syncOrderFulfillment(card.LocalOrderID)
			if updated, loadErr := s.store.GetCardByID(card.ID); loadErr == nil && updated != nil {
				view := toCardView(updated)
				return &view, nil
			}
		}
	}

	rollbackState := fateaidomain.RedeemStateNotSubmitted
	if card.AttemptCount > 1 {
		rollbackState = fateaidomain.RedeemStateFailed
	}
	_ = s.store.UpdateCardFields(card.ID, map[string]interface{}{
		"redeem_state":       rollbackState,
		"retryable":          true,
		"last_error_code":    "network_error",
		"last_error_message": err.Error(),
		"updated_at":         now,
	})
	return nil, err
}

// RefreshCardStatus 按单卡调用 GET /redeem/{cardCode} 同步最新核销状态。
func (s *Service) RefreshCardStatus(ctx context.Context, cardID uint, bypassCooldown bool) (*CardView, error) {
	card, err := s.store.GetCardByID(cardID)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, fateaicontract.ErrCardNotFound
	}
	if !bypassCooldown && card.LastPolledAt != nil && time.Since(*card.LastPolledAt) < manualRefreshCooldown {
		view := toCardView(card)
		return &view, nil
	}

	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, fateaicontract.ErrDisabled
	}
	if cfg.APIKey == "" {
		return nil, fateaicontract.ErrNotConfigured
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return nil, err
	}

	resp, err := s.client.GetRedeem(ctx, cfg.BaseURL, cfg.APIKey, card.CardCode)
	if err != nil {
		s.recordClientError(err)
		return nil, err
	}

	changed, err := s.applyRedeemRecord(card, &resp.Redeem, true)
	if err != nil {
		return nil, err
	}
	if changed {
		_ = s.syncOrderFulfillment(card.LocalOrderID)
	}

	updated, err := s.store.GetCardByID(card.ID)
	if err != nil {
		return nil, err
	}
	view := toCardView(updated)
	return &view, nil
}

// PollIncrementalRedeems 按 FateAI 轮询规范使用 updatedSince 游标增量拉取核销状态变更并按 (cardCode, updatedAt) 去重。
func (s *Service) PollIncrementalRedeems(ctx context.Context, force bool) (int, error) {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil || !cfg.Enabled || cfg.APIKey == "" {
		return 0, nil
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return 0, err
	}

	inFlight, err := s.store.ListInFlightCards(200)
	if err != nil {
		return 0, err
	}
	if !force && len(inFlight) == 0 {
		return 0, nil
	}

	state, err := s.store.GetSyncState()
	if err != nil {
		return 0, err
	}
	if state == nil {
		state = &fateaidomain.SyncState{
			ID:              1,
			RateLimitPerMin: fateaidomain.DefaultRateLimitPerMin,
		}
	}

	now := time.Now().UTC()
	cursor := resolvePollCursor(state.NextSince, inFlight, now)

	limit := 100
	resp, pollErr := s.client.ListRedeems(ctx, cfg.BaseURL, cfg.APIKey, cursor, limit)
	if pollErr != nil {
		s.recordClientError(pollErr)
		var apiErr *fateaicontract.APIError
		if errors.As(pollErr, &apiErr) && apiErr.Code == "since_too_old" {
			// 游标超过 7 天回溯上限：重置游标并单卡补查在途卡密
			state.NextSince = now.Add(-maxCursorLookback).Format(time.RFC3339)
			state.LastPolledAt = &now
			state.UpdatedAt = now
			_ = s.store.SaveSyncState(state)
			return s.pollInFlightSingleCards(ctx, cfg, inFlight), nil
		}
		return 0, pollErr
	}

	updatedOrders := make(map[uint]struct{})
	updatedCount := 0

	applyBatch := func(items []fateaicontract.RedeemRecord) {
		for i := range items {
			rec := &items[i]
			card, findErr := s.store.GetCardByCode(rec.CardCode)
			if findErr != nil || card == nil {
				continue
			}
			changed, applyErr := s.applyRedeemRecord(card, rec, false)
			if applyErr == nil && changed {
				updatedCount++
				updatedOrders[card.LocalOrderID] = struct{}{}
			}
		}
	}

	applyBatch(resp.Items)

	// 规范要求：若页面已满且游标未推进，先提高 limit（最多 200），仍未推进时回退单卡查询
	if len(resp.Items) >= limit && (resp.NextSince == "" || resp.NextSince == cursor) {
		resp2, err2 := s.client.ListRedeems(ctx, cfg.BaseURL, cfg.APIKey, cursor, 200)
		if err2 == nil && resp2 != nil {
			applyBatch(resp2.Items)
			resp = resp2
		}
		if resp.NextSince == "" || resp.NextSince == cursor {
			updatedCount += s.pollInFlightSingleCards(ctx, cfg, inFlight)
		}
	}

	if resp.NextSince != "" {
		state.NextSince = resp.NextSince
	}
	state.LastPolledAt = &now
	state.UpdatedAt = now
	_ = s.store.SaveSyncState(state)

	for orderID := range updatedOrders {
		_ = s.syncOrderFulfillment(orderID)
	}
	return updatedCount, nil
}

func (s *Service) pollInFlightSingleCards(ctx context.Context, cfg *resolvedRuntimeConfig, cards []fateaidomain.Card) int {
	updatedCount := 0
	for i := range cards {
		if ctx.Err() != nil {
			break
		}
		card := &cards[i]
		resp, err := s.client.GetRedeem(ctx, cfg.BaseURL, cfg.APIKey, card.CardCode)
		if err != nil {
			s.recordClientError(err)
			var apiErr *fateaicontract.APIError
			if errors.As(err, &apiErr) && (apiErr.IsCloudflare || apiErr.StatusCode == 429) {
				break
			}
			continue
		}
		changed, applyErr := s.applyRedeemRecord(card, &resp.Redeem, true)
		if applyErr == nil && changed {
			updatedCount++
			_ = s.syncOrderFulfillment(card.LocalOrderID)
		}
	}
	return updatedCount
}

// applyRedeemRecord 将 FateAI 核销记录同步到本地卡密，内置 (cardCode, updatedAt) 去重。
func (s *Service) applyRedeemRecord(card *fateaidomain.Card, rec *fateaicontract.RedeemRecord, forceWrite bool) (bool, error) {
	if card == nil || rec == nil {
		return false, nil
	}
	// (cardCode, updatedAt) 去重：游标包含边界时刻，未推进且状态一致时跳过写入
	if !forceWrite && rec.UpdatedAt != nil && card.LastUpstreamUpdatedAt != nil {
		if !rec.UpdatedAt.After(*card.LastUpstreamUpdatedAt) &&
			strings.EqualFold(card.RedeemState, rec.State) &&
			strings.EqualFold(card.CardStatus, rec.CardStatus) {
			return false, nil
		}
	}

	now := time.Now()
	state := strings.ToLower(strings.TrimSpace(rec.State))
	if state == "" {
		state = fateaidomain.RedeemStateNotSubmitted
	}
	cardStatus := strings.TrimSpace(rec.CardStatus)
	if cardStatus == "" {
		cardStatus = card.CardStatus
	}

	var maskedLink string
	var latestAccount string
	if len(rec.Attempts) > 0 {
		last := rec.Attempts[len(rec.Attempts)-1]
		maskedLink = strings.TrimSpace(last.MaskedLink)
		latestAccount = strings.TrimSpace(last.Account)
	}
	attemptsRaw, _ := json.Marshal(rec.Attempts)

	fields := map[string]interface{}{
		"card_status":              cardStatus,
		"redeem_state":             state,
		"retryable":                rec.Retryable,
		"redeem_message":           strings.TrimSpace(rec.Message),
		"attempts_json":            string(attemptsRaw),
		"last_upstream_updated_at": rec.UpdatedAt,
		"last_polled_at":           &now,
		"updated_at":               now,
	}
	if rec.ExpiresAt != nil {
		fields["expires_at"] = rec.ExpiresAt
	}
	if rec.UpstreamOrderNo != nil {
		fields["upstream_order_no"] = strings.TrimSpace(*rec.UpstreamOrderNo)
	}
	if rec.RedeemedAccount != nil {
		fields["redeemed_account"] = strings.TrimSpace(*rec.RedeemedAccount)
	}
	if rec.RedeemedAt != nil {
		fields["redeemed_at"] = rec.RedeemedAt
	}
	if maskedLink != "" {
		fields["masked_link"] = maskedLink
	}
	if latestAccount != "" && card.SubmittedAccount == "" {
		fields["submitted_account"] = latestAccount
	}
	if state == fateaidomain.RedeemStateSucceeded || state == fateaidomain.RedeemStateQueued || state == fateaidomain.RedeemStateProcessing {
		fields["last_error_code"] = ""
		fields["last_error_message"] = ""
	}

	if err := s.store.UpdateCardFields(card.ID, fields); err != nil {
		return false, err
	}
	return true, nil
}

// syncOrderFulfillment 将订单下所有 FateAI 卡密（含完整卡密明文与当前核销状态）同步到本地交付记录。
func (s *Service) syncOrderFulfillment(localOrderID uint) error {
	if s.orders == nil || localOrderID == 0 {
		return nil
	}
	cards, err := s.store.ListCardsByOrderIDs([]uint{localOrderID})
	if err != nil || len(cards) == 0 {
		return err
	}

	lines := make([]string, 0, len(cards))
	deliveryItems := make([]map[string]interface{}, 0, len(cards))
	for i := range cards {
		c := &cards[i]
		statusText := formatRedeemStateText(c.RedeemState)
		line := fmt.Sprintf("卡密 #%d: %s | 狀態: %s", c.Seq, c.CardCode, statusText)
		if c.RedeemedAccount != "" {
			line += fmt.Sprintf(" | 核銷帳號: %s", c.RedeemedAccount)
		} else if c.SubmittedAccount != "" {
			line += fmt.Sprintf(" | 提交帳號: %s", c.SubmittedAccount)
		}
		if c.RedeemMessage != "" {
			line += fmt.Sprintf(" | 說明: %s", c.RedeemMessage)
		}
		lines = append(lines, line)
		deliveryItems = append(deliveryItems, map[string]interface{}{
			"card_id":          c.ID,
			"seq":              c.Seq,
			"card_code":        c.CardCode,
			"sku":              c.FateAISKU,
			"card_status":      c.CardStatus,
			"redeem_state":     c.RedeemState,
			"retryable":        c.Retryable,
			"redeemed_account": c.RedeemedAccount,
			"redeem_message":   c.RedeemMessage,
		})
	}

	payload := strings.Join(lines, "\n")
	deliveryData := jsonmap.JSON{
		"provider": "fateai",
		"cards":    deliveryItems,
	}
	return s.orders.SyncOrderFulfillment(localOrderID, payload, deliveryData, time.Now())
}

func formatRedeemStateText(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case fateaidomain.RedeemStateNotSubmitted:
		return "待提交核銷"
	case fateaidomain.RedeemStateSubmitting:
		return "提交核銷中"
	case fateaidomain.RedeemStateQueued:
		return "排隊核銷中"
	case fateaidomain.RedeemStateProcessing:
		return "核銷處理中"
	case fateaidomain.RedeemStateSucceeded:
		return "核銷成功"
	case fateaidomain.RedeemStateFailed:
		return "核銷失敗"
	case fateaidomain.RedeemStateRejected:
		return "核銷被拒"
	case fateaidomain.RedeemStateManualReview:
		return "人工審核中"
	case fateaidomain.RedeemStateVoided:
		return "已作廢"
	default:
		return state
	}
}

func resolvePollCursor(saved string, inFlight []fateaidomain.Card, now time.Time) string {
	earliestAllowed := now.Add(-maxCursorLookback)
	if strings.TrimSpace(saved) != "" {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(saved)); err == nil {
			if !parsed.Before(earliestAllowed) {
				return parsed.UTC().Format(time.RFC3339)
			}
		}
	}
	candidate := now.Add(-1 * time.Hour)
	for i := range inFlight {
		t := inFlight[i].UpdatedAt.UTC().Add(-1 * time.Minute)
		if t.Before(candidate) {
			candidate = t
		}
	}
	if candidate.Before(earliestAllowed) {
		candidate = earliestAllowed
	}
	return candidate.UTC().Format(time.RFC3339)
}

func collectOrderIDs(order *fateaicontract.LocalOrderSnapshot) []uint {
	if order == nil {
		return nil
	}
	ids := []uint{order.ID}
	for i := range order.Children {
		ids = append(ids, order.Children[i].ID)
	}
	return ids
}
