package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	maxPurchaseRetries        = 8
	maxPriceChangeAutoConfirm = 2
)

var purchaseRetryBackoffs = []time.Duration{
	15 * time.Second,
	30 * time.Second,
	60 * time.Second,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
}

// HandleOrderPaid 支付成功后的入口：匹配已绑定的 FateAI 商品并异步触发自动购卡与核销。
func (s *Service) HandleOrderPaid(orderID uint) error {
	if s == nil || s.store == nil || s.orders == nil || orderID == 0 {
		return nil
	}
	order, err := s.orders.GetByID(orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return nil
	}

	targets := collectLeafOrders(order)
	createdAny := false
	for i := range targets {
		target := &targets[i]
		if target.Status == constants.OrderStatusCanceled || target.Status == constants.OrderStatusRefunded || target.Status == constants.OrderStatusPendingPayment {
			continue
		}
		for _, item := range target.Items {
			binding, err := s.store.FindActiveBinding(item.ProductID, item.SKUID)
			if err != nil {
				logger.Warnw("fateai_find_binding_failed", "order_id", target.ID, "product_id", item.ProductID, "error", err)
				continue
			}
			if binding == nil {
				continue
			}
			qty := item.Quantity
			if qty <= 0 {
				qty = 1
			}
			idemKey := buildPurchaseIdempotencyKey(target.ID, item.ID)
			existing, err := s.store.GetPurchaseByIdempotencyKey(idemKey)
			if err != nil {
				logger.Warnw("fateai_check_existing_purchase_failed", "order_id", target.ID, "error", err)
				continue
			}
			if existing != nil {
				continue
			}

			checkoutAccount, checkoutLink := extractCheckoutRedeemFields(item.ManualFormSubmissionJSON, binding.AccountFieldKey, binding.LinkFieldKey)
			now := time.Now()
			purchase := &fateaidomain.Purchase{
				LocalOrderID:           target.ID,
				ParentOrderID:          target.ParentID,
				LocalOrderNo:           target.OrderNo,
				OrderItemID:            item.ID,
				BindingID:              binding.ID,
				LocalProductID:         item.ProductID,
				LocalSKUID:             item.SKUID,
				FateAIProductID:        binding.FateAIProductID,
				FateAIProductType:      binding.FateAIProductType,
				FateAISKU:              binding.FateAISKU,
				Quantity:               qty,
				PurchaseIdempotencyKey: idemKey,
				ExpectedUnitPriceFen:   binding.LastUnitPriceFen,
				Status:                 fateaidomain.PurchaseStatusPending,
				AutoRedeemEnabled:      binding.AutoRedeemEnabled,
				CheckoutAccount:        checkoutAccount,
				CheckoutLink:           checkoutLink,
				CreatedAt:              now,
				UpdatedAt:              now,
			}
			if err := s.store.CreatePurchase(purchase); err != nil {
				logger.Warnw("fateai_create_purchase_failed", "order_id", target.ID, "product_id", item.ProductID, "error", err)
				continue
			}
			createdAny = true
			logger.Infow("fateai_purchase_scheduled",
				"purchase_id", purchase.ID,
				"local_order_id", target.ID,
				"fateai_product_id", binding.FateAIProductID,
				"quantity", qty,
				"has_checkout_redeem_info", checkoutAccount != "" && checkoutLink != "",
			)
		}
	}

	if createdAny {
		s.signalWorker()
	}
	return nil
}

// ListPurchases 管理端分页查询购卡任务。
func (s *Service) ListPurchases(filter fateaicontract.PurchaseListFilter) ([]fateaidomain.Purchase, int64, error) {
	return s.store.ListPurchases(filter)
}

// RetryPurchase 管理端手动重试失败或暂停的购卡任务（复用固定幂等键，安全防重复扣款）。
func (s *Service) RetryPurchase(ctx context.Context, purchaseID uint) (*fateaidomain.Purchase, error) {
	purchase, err := s.store.GetPurchaseByID(purchaseID)
	if err != nil {
		return nil, err
	}
	if purchase == nil {
		return nil, fateaicontract.ErrPurchaseNotFound
	}
	if purchase.Status == fateaidomain.PurchaseStatusPurchased || purchase.Status == fateaidomain.PurchaseStatusPurchasing {
		return nil, fateaicontract.ErrPurchaseStatus
	}
	now := time.Now()
	if err := s.store.UpdatePurchaseFields(purchase.ID, map[string]interface{}{
		"status":             fateaidomain.PurchaseStatusPending,
		"next_retry_at":      nil,
		"last_error_code":    "",
		"last_error_message": "",
		"updated_at":         now,
	}); err != nil {
		return nil, err
	}
	if err := s.ProcessPurchase(ctx, purchase.ID); err != nil {
		updated, _ := s.store.GetPurchaseByID(purchase.ID)
		return updated, err
	}
	return s.store.GetPurchaseByID(purchase.ID)
}

// ProcessDuePurchases 扫描并处理待执行的购卡任务。
func (s *Service) ProcessDuePurchases(ctx context.Context) error {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil || !cfg.Enabled || cfg.APIKey == "" {
		return nil
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return nil
	}
	due, err := s.store.ListDuePurchases(time.Now(), 20)
	if err != nil {
		return err
	}
	for i := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.ProcessPurchase(ctx, due[i].ID); err != nil {
			if errors.Is(err, fateaicontract.ErrCloudflareBlocked) || errors.Is(err, fateaicontract.ErrRateLimited) {
				return nil
			}
		}
	}
	return nil
}

// ProcessPurchase 执行单笔 FateAI 自动购卡，并在下单表单已填账号和链接时立即自动提交核销。
func (s *Service) ProcessPurchase(ctx context.Context, purchaseID uint) error {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return fateaicontract.ErrDisabled
	}
	if cfg.APIKey == "" {
		return fateaicontract.ErrNotConfigured
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return err
	}

	now := time.Now()
	claimed, err := s.store.ClaimPurchaseForProcessing(purchaseID, []string{
		fateaidomain.PurchaseStatusPending,
		fateaidomain.PurchaseStatusFailed,
	}, now)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	purchase, err := s.store.GetPurchaseByID(purchaseID)
	if err != nil || purchase == nil {
		return err
	}

	// 二次核查本地订单状态，避免对已取消/已退款订单扣款
	localOrder, err := s.orders.GetByID(purchase.LocalOrderID)
	if err != nil {
		return s.schedulePurchaseRetry(purchase, "local_order_fetch_failed", err.Error(), "", 0)
	}
	if localOrder == nil || (localOrder.Status != constants.OrderStatusPaid && localOrder.Status != constants.OrderStatusFulfilling && localOrder.Status != constants.OrderStatusDelivered) {
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusRejected, "local_order_invalid", "local order is canceled, refunded, or unpaid", "")
	}

	binding, _ := s.store.GetBindingByID(purchase.BindingID)
	var maxUnitPriceFen int64
	if binding != nil {
		maxUnitPriceFen = binding.MaxUnitPriceFen
	}

	// 1. 先查询最新商品现价与库存状态（按 FateAI 文档要求）
	productsResp, err := s.client.ListProducts(ctx, cfg.BaseURL, cfg.APIKey)
	if err != nil {
		return s.handlePurchaseClientError(purchase, err)
	}

	var matchedProduct *fateaicontract.ProductItem
	for i := range productsResp.Products {
		if productsResp.Products[i].ProductID == purchase.FateAIProductID {
			matchedProduct = &productsResp.Products[i]
			break
		}
	}
	if matchedProduct == nil {
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, "product_not_found", "FateAI product not found: "+purchase.FateAIProductID, "")
	}
	if !matchedProduct.Available || strings.EqualFold(matchedProduct.StockStatus, "out_of_stock") {
		return s.schedulePurchaseRetry(purchase, "out_of_stock", "FateAI product currently out of stock or unavailable", "", 0)
	}
	if matchedProduct.MaxQty > 0 && purchase.Quantity > matchedProduct.MaxQty {
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusRejected, "max_qty_exceeded",
			fmt.Sprintf("quantity %d exceeds FateAI maxQty %d", purchase.Quantity, matchedProduct.MaxQty), "")
	}

	unitPriceFen := matchedProduct.UnitPriceFen
	if maxUnitPriceFen > 0 && unitPriceFen > maxUnitPriceFen {
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, "price_limit_exceeded",
			fmt.Sprintf("upstream price %d fen exceeds configured max limit %d fen", unitPriceFen, maxUnitPriceFen), "")
	}

	if binding != nil && binding.LastUnitPriceFen != unitPriceFen {
		binding.LastUnitPriceFen = unitPriceFen
		binding.FateAIProductName = matchedProduct.Name
		binding.FateAIProductType = matchedProduct.Type
		binding.FateAISKU = matchedProduct.SKU
		binding.UpdatedAt = time.Now()
		_ = s.store.UpdateBinding(binding)
	}

	// 2. 使用固定幂等键下单，遇 price_changed 在上限内重新确认价格
	expectedPrice := unitPriceFen
	priceRev := purchase.PriceRevision
	var orderResp *fateaicontract.CreateOrderResponse

	for attempt := 0; attempt <= maxPriceChangeAutoConfirm; attempt++ {
		idemKey := purchaseKeyWithRevision(purchase.PurchaseIdempotencyKey, priceRev)
		_ = s.store.UpdatePurchaseFields(purchase.ID, map[string]interface{}{
			"expected_unit_price_fen": expectedPrice,
			"price_revision":          priceRev,
			"updated_at":              time.Now(),
		})

		resp, orderErr := s.client.CreateOrder(ctx, cfg.BaseURL, cfg.APIKey, fateaicontract.CreateOrderRequest{
			ProductID:            purchase.FateAIProductID,
			Quantity:             purchase.Quantity,
			ExpectedUnitPriceFen: expectedPrice,
			IdempotencyKey:       idemKey,
		})
		if orderErr == nil {
			orderResp = resp
			break
		}

		var apiErr *fateaicontract.APIError
		if errors.As(orderErr, &apiErr) && apiErr.Code == "price_changed" && apiErr.UnitPriceFen != nil && *apiErr.UnitPriceFen > 0 {
			newPrice := *apiErr.UnitPriceFen
			if maxUnitPriceFen > 0 && newPrice > maxUnitPriceFen {
				return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, "price_limit_exceeded",
					fmt.Sprintf("upstream price changed to %d fen which exceeds max limit %d fen", newPrice, maxUnitPriceFen), apiErr.RequestID)
			}
			expectedPrice = newPrice
			priceRev++
			continue
		}
		return s.handlePurchaseClientError(purchase, orderErr)
	}

	if orderResp == nil {
		return s.schedulePurchaseRetry(purchase, "price_changed", "FateAI price changed repeatedly during purchase", "", 0)
	}

	// 3. 落库卡密并同步本地订单交付（绝不在事务内发 HTTP）
	purchasedAt := time.Now()
	if orderResp.Order.FulfilledAt != nil {
		purchasedAt = *orderResp.Order.FulfilledAt
	}
	cards := make([]fateaidomain.Card, 0, len(orderResp.Order.Items))
	for idx, item := range orderResp.Order.Items {
		seq := item.Seq
		if seq <= 0 {
			seq = idx + 1
		}
		cardCode := strings.TrimSpace(item.CardCode)
		if cardCode == "" {
			continue
		}
		itemType := strings.TrimSpace(item.Type)
		if itemType == "" {
			itemType = fateaidomain.ItemTypeRedeemCard
		}
		cardStatus := strings.TrimSpace(item.CardStatus)
		if cardStatus == "" {
			cardStatus = "unused"
		}
		sku := strings.TrimSpace(orderResp.Order.SKU)
		if sku == "" {
			sku = purchase.FateAISKU
		}
		cards = append(cards, fateaidomain.Card{
			PurchaseID:      purchase.ID,
			LocalOrderID:    purchase.LocalOrderID,
			ParentOrderID:   purchase.ParentOrderID,
			LocalOrderNo:    purchase.LocalOrderNo,
			Seq:             seq,
			FateAIOrderNo:   orderResp.Order.OrderNo,
			FateAIProductID: orderResp.Order.ProductID,
			FateAISKU:       sku,
			ItemType:        itemType,
			CardCode:        cardCode,
			CardStatus:      cardStatus,
			ExpiresAt:       item.ExpiresAt,
			RedeemState:     fateaidomain.RedeemStateNotSubmitted,
			Retryable:       true,
			CreatedAt:       purchasedAt,
			UpdatedAt:       purchasedAt,
		})
	}

	checkoutAccount := strings.TrimSpace(purchase.CheckoutAccount)
	checkoutLink := strings.TrimSpace(purchase.CheckoutLink)

	purchaseUpdates := map[string]interface{}{
		"status":                fateaidomain.PurchaseStatusPurchased,
		"fateai_order_no":       orderResp.Order.OrderNo,
		"actual_unit_price_fen": orderResp.Order.UnitPrice,
		"total_fen":             orderResp.Order.TotalFen,
		"purchased_at":          &purchasedAt,
		"checkout_link":         "", // 核销链接不长期明文驻留数据库
		"last_error_code":       "",
		"last_error_message":    "",
		"next_retry_at":         nil,
		"updated_at":            time.Now(),
	}
	if err := s.store.CreateCardsAndMarkPurchased(purchase.ID, purchaseUpdates, cards); err != nil {
		return err
	}

	logger.Infow("fateai_purchase_succeeded",
		"purchase_id", purchase.ID,
		"local_order_id", purchase.LocalOrderID,
		"fateai_order_no", orderResp.Order.OrderNo,
		"cards_count", len(cards),
		"replayed", orderResp.Replayed,
	)

	// 同步本地订单交付内容（向买家展示完整卡密与核销状态）
	_ = s.syncOrderFulfillment(purchase.LocalOrderID)

	// 4. 若买家在下单时已填写账号和验证链接，且启用自动核销，则立即为首张 KYC 卡提交核销
	if purchase.AutoRedeemEnabled && checkoutAccount != "" && checkoutLink != "" {
		persistedCards, listErr := s.store.ListCardsByPurchaseID(purchase.ID)
		if listErr == nil {
			for i := range persistedCards {
				if persistedCards[i].CanSubmitRedeem() {
					if _, redeemErr := s.submitCardRedeemInternal(ctx, persistedCards[i].ID, checkoutAccount, checkoutLink); redeemErr != nil {
						logger.Warnw("fateai_auto_redeem_after_purchase_failed",
							"purchase_id", purchase.ID,
							"card_id", persistedCards[i].ID,
							"masked_card", fateaidomain.MaskCardCode(persistedCards[i].CardCode),
							"error", redeemErr,
						)
					}
					break // 验证长链接为单次有效，仅自动提交首张卡，其余卡密由买家在订单页自助提交
				}
			}
		}
	}

	return nil
}

func (s *Service) handlePurchaseClientError(purchase *fateaidomain.Purchase, err error) error {
	s.recordClientError(err)

	var apiErr *fateaicontract.APIError
	if !errors.As(err, &apiErr) {
		return s.schedulePurchaseRetry(purchase, "network_error", err.Error(), "", 0)
	}

	if apiErr.IsCloudflare {
		_ = s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, "cloudflare_blocked",
			fmt.Sprintf("Cloudflare challenge detected (CF-Ray: %s). Retries stopped; contact FateAI support.", apiErr.CFRay), apiErr.RequestID)
		return fateaicontract.ErrCloudflareBlocked
	}

	switch apiErr.Code {
	case "insufficient_balance":
		msg := apiErr.Detail
		if apiErr.BalanceFen != nil && apiErr.ShortfallFen != nil {
			msg = fmt.Sprintf("%s (balanceFen=%d, shortfallFen=%d)", msg, *apiErr.BalanceFen, *apiErr.ShortfallFen)
		}
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, apiErr.Code, msg, apiErr.RequestID)
	case "api_paused", "invalid_api_key", "browser_not_allowed", "api_access_disabled",
		"account_disabled", "ip_not_allowed", "ip_allowlist_required", "insufficient_scope",
		"api_orders_disabled", "order_required_for_api", "product_not_found",
		"idempotency_conflict", "invalid_request", "invalid_idempotency_key", "invalid_quantity":
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, apiErr.Code, apiErr.Detail, apiErr.RequestID)
	case "rate_limited", "too_many_misses":
		_ = s.schedulePurchaseRetry(purchase, apiErr.Code, apiErr.Detail, apiErr.RequestID, apiErr.RetryAfterSec)
		return fateaicontract.ErrRateLimited
	case "daily_spend_limit_exceeded", "out_of_stock", "api_unavailable", "shop_unavailable", "wallet_unavailable", "internal_error":
		return s.schedulePurchaseRetry(purchase, apiErr.Code, apiErr.Detail, apiErr.RequestID, apiErr.RetryAfterSec)
	default:
		if apiErr.StatusCode >= 500 || apiErr.StatusCode == 429 {
			return s.schedulePurchaseRetry(purchase, apiErr.Code, apiErr.Detail, apiErr.RequestID, apiErr.RetryAfterSec)
		}
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusPaused, apiErr.Code, apiErr.Detail, apiErr.RequestID)
	}
}

func (s *Service) schedulePurchaseRetry(purchase *fateaidomain.Purchase, code, msg, requestID string, retryAfterSec int) error {
	now := time.Now()
	nextCount := purchase.RetryCount + 1
	if nextCount > maxPurchaseRetries {
		return s.markPurchaseTerminal(purchase, fateaidomain.PurchaseStatusFailed, code, msg, requestID)
	}
	idx := nextCount - 1
	if idx >= len(purchaseRetryBackoffs) {
		idx = len(purchaseRetryBackoffs) - 1
	}
	delay := purchaseRetryBackoffs[idx]
	if retryAfterSec > 0 && time.Duration(retryAfterSec)*time.Second > delay {
		delay = time.Duration(retryAfterSec) * time.Second
	}
	nextRetry := now.Add(delay)
	_ = s.store.UpdatePurchaseFields(purchase.ID, map[string]interface{}{
		"status":             fateaidomain.PurchaseStatusFailed,
		"retry_count":        nextCount,
		"next_retry_at":      &nextRetry,
		"last_error_code":    code,
		"last_error_message": msg,
		"last_request_id":    requestID,
		"updated_at":         now,
	})
	logger.Warnw("fateai_purchase_retry_scheduled",
		"purchase_id", purchase.ID,
		"code", code,
		"retry_count", nextCount,
		"next_retry_at", nextRetry.UTC().Format(time.RFC3339),
		"request_id", requestID,
	)
	return fmt.Errorf("%s: %s", code, msg)
}

func (s *Service) markPurchaseTerminal(purchase *fateaidomain.Purchase, status, code, msg, requestID string) error {
	now := time.Now()
	_ = s.store.UpdatePurchaseFields(purchase.ID, map[string]interface{}{
		"status":             status,
		"next_retry_at":      nil,
		"last_error_code":    code,
		"last_error_message": msg,
		"last_request_id":    requestID,
		"updated_at":         now,
	})
	logger.Warnw("fateai_purchase_stopped",
		"purchase_id", purchase.ID,
		"status", status,
		"code", code,
		"request_id", requestID,
	)
	return fmt.Errorf("%s: %s", code, msg)
}

func collectLeafOrders(order *fateaicontract.LocalOrderSnapshot) []fateaicontract.LocalOrderSnapshot {
	if order == nil {
		return nil
	}
	if order.ParentID == nil && len(order.Children) > 0 {
		return order.Children
	}
	return []fateaicontract.LocalOrderSnapshot{*order}
}

func buildPurchaseIdempotencyKey(orderID, itemID uint) string {
	return fmt.Sprintf("fpo_%d_%d", orderID, itemID)
}

func purchaseKeyWithRevision(base string, rev int) string {
	if rev <= 0 {
		return base
	}
	candidate := fmt.Sprintf("%s_p%d", base, rev)
	if len(candidate) > 64 {
		return candidate[:64]
	}
	return candidate
}

func extractCheckoutRedeemFields(submission jsonmap.JSON, accountKey, linkKey string) (string, string) {
	if len(submission) == 0 {
		return "", ""
	}
	accountCandidates := []string{
		strings.ToLower(strings.TrimSpace(accountKey)),
		"account", "claude_account", "kyc_account", "email",
	}
	linkCandidates := []string{
		strings.ToLower(strings.TrimSpace(linkKey)),
		"link", "verify_link", "kyc_link", "verification_link", "url",
	}

	normalized := make(map[string]string, len(submission))
	for k, v := range submission {
		s, ok := v.(string)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			normalized[strings.ToLower(strings.TrimSpace(k))] = trimmed
		}
	}

	var account, link string
	for _, key := range accountCandidates {
		if key == "" {
			continue
		}
		if val, ok := normalized[key]; ok {
			account = val
			break
		}
	}
	for _, key := range linkCandidates {
		if key == "" {
			continue
		}
		if val, ok := normalized[key]; ok {
			link = val
			break
		}
	}
	if account == "" || !isValidVerifyLink(link) {
		return "", ""
	}
	return account, link
}

func isValidVerifyLink(link string) bool {
	trimmed := strings.TrimSpace(link)
	if trimmed == "" || len(trimmed) > 4096 {
		return false
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}
