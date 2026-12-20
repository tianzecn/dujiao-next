package application

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type memoryStore struct {
	mu        sync.Mutex
	cfg       *fateaidomain.Config
	syncState *fateaidomain.SyncState
	bindings  map[uint]*fateaidomain.Binding
	purchases map[uint]*fateaidomain.Purchase
	cards     map[uint]*fateaidomain.Card
	nextID    uint
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		bindings:  make(map[uint]*fateaidomain.Binding),
		purchases: make(map[uint]*fateaidomain.Purchase),
		cards:     make(map[uint]*fateaidomain.Card),
		nextID:    1,
	}
}

func (m *memoryStore) allocID() uint {
	id := m.nextID
	m.nextID++
	return id
}

func (m *memoryStore) GetConfig() (*fateaidomain.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cfg == nil {
		return nil, nil
	}
	cp := *m.cfg
	return &cp, nil
}

func (m *memoryStore) SaveConfig(cfg *fateaidomain.Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *cfg
	cp.ID = 1
	m.cfg = &cp
	return nil
}

func (m *memoryStore) GetSyncState() (*fateaidomain.SyncState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.syncState == nil {
		return nil, nil
	}
	cp := *m.syncState
	return &cp, nil
}

func (m *memoryStore) SaveSyncState(state *fateaidomain.SyncState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *state
	cp.ID = 1
	m.syncState = &cp
	return nil
}

func (m *memoryStore) ListBindings() ([]fateaidomain.Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]fateaidomain.Binding, 0, len(m.bindings))
	for _, b := range m.bindings {
		out = append(out, *b)
	}
	return out, nil
}

func (m *memoryStore) GetBindingByID(id uint) (*fateaidomain.Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.bindings[id]; ok {
		cp := *b
		return &cp, nil
	}
	return nil, nil
}

func (m *memoryStore) FindActiveBinding(productID, skuID uint) (*fateaidomain.Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bindings {
		if b.IsActive && b.LocalProductID == productID && b.LocalSKUID == skuID && skuID > 0 {
			cp := *b
			return &cp, nil
		}
	}
	for _, b := range m.bindings {
		if b.IsActive && b.LocalProductID == productID && b.LocalSKUID == 0 {
			cp := *b
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memoryStore) CreateBinding(b *fateaidomain.Binding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b.ID = m.allocID()
	cp := *b
	m.bindings[b.ID] = &cp
	return nil
}

func (m *memoryStore) UpdateBinding(b *fateaidomain.Binding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *b
	m.bindings[b.ID] = &cp
	return nil
}

func (m *memoryStore) DeleteBinding(id uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.bindings, id)
	return nil
}

func (m *memoryStore) CreatePurchase(p *fateaidomain.Purchase) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.ID = m.allocID()
	cp := *p
	m.purchases[p.ID] = &cp
	return nil
}

func (m *memoryStore) GetPurchaseByID(id uint) (*fateaidomain.Purchase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.purchases[id]; ok {
		cp := *p
		return &cp, nil
	}
	return nil, nil
}

func (m *memoryStore) GetPurchaseByIdempotencyKey(key string) (*fateaidomain.Purchase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.purchases {
		if p.PurchaseIdempotencyKey == key {
			cp := *p
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memoryStore) ListPurchasesByOrderIDs(orderIDs []uint) ([]fateaidomain.Purchase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := make(map[uint]struct{}, len(orderIDs))
	for _, id := range orderIDs {
		set[id] = struct{}{}
	}
	var out []fateaidomain.Purchase
	for _, p := range m.purchases {
		if _, ok := set[p.LocalOrderID]; ok {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m *memoryStore) ListPurchases(_ fateaicontract.PurchaseListFilter) ([]fateaidomain.Purchase, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]fateaidomain.Purchase, 0, len(m.purchases))
	for _, p := range m.purchases {
		out = append(out, *p)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) ListDuePurchases(now time.Time, _ int) ([]fateaidomain.Purchase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []fateaidomain.Purchase
	for _, p := range m.purchases {
		if p.Status == fateaidomain.PurchaseStatusPending ||
			(p.Status == fateaidomain.PurchaseStatusFailed && p.NextRetryAt != nil && !p.NextRetryAt.After(now)) {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m *memoryStore) ClaimPurchaseForProcessing(id uint, expected []string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.purchases[id]
	if !ok {
		return false, nil
	}
	for _, s := range expected {
		if p.Status == s {
			p.Status = fateaidomain.PurchaseStatusPurchasing
			p.UpdatedAt = now
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) UpdatePurchaseFields(id uint, fields map[string]interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.purchases[id]
	if !ok {
		return nil
	}
	if v, ok := fields["status"].(string); ok {
		p.Status = v
	}
	if v, ok := fields["expected_unit_price_fen"].(int64); ok {
		p.ExpectedUnitPriceFen = v
	}
	if v, ok := fields["price_revision"].(int); ok {
		p.PriceRevision = v
	}
	if v, ok := fields["last_error_code"].(string); ok {
		p.LastErrorCode = v
	}
	if v, ok := fields["last_error_message"].(string); ok {
		p.LastErrorMessage = v
	}
	if v, ok := fields["checkout_link"].(string); ok {
		p.CheckoutLink = v
	}
	if v, ok := fields["retry_count"].(int); ok {
		p.RetryCount = v
	}
	if v, ok := fields["next_retry_at"].(*time.Time); ok {
		p.NextRetryAt = v
	}
	return nil
}

func (m *memoryStore) CreateCardsAndMarkPurchased(purchaseID uint, purchaseUpdates map[string]interface{}, cards []fateaidomain.Card) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range cards {
		c := cards[i]
		c.ID = m.allocID()
		m.cards[c.ID] = &c
	}
	if p, ok := m.purchases[purchaseID]; ok {
		if v, ok := purchaseUpdates["status"].(string); ok {
			p.Status = v
		}
		if v, ok := purchaseUpdates["fateai_order_no"].(string); ok {
			p.FateAIOrderNo = v
		}
		if v, ok := purchaseUpdates["checkout_link"].(string); ok {
			p.CheckoutLink = v
		}
		if v, ok := purchaseUpdates["actual_unit_price_fen"].(int64); ok {
			p.ActualUnitPriceFen = v
		}
		if v, ok := purchaseUpdates["total_fen"].(int64); ok {
			p.TotalFen = v
		}
	}
	return nil
}

func (m *memoryStore) GetCardByID(id uint) (*fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.cards[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, nil
}

func (m *memoryStore) GetCardByCode(code string) (*fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cards {
		if c.CardCode == code {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memoryStore) ListCardsByOrderIDs(orderIDs []uint) ([]fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := make(map[uint]struct{}, len(orderIDs))
	for _, id := range orderIDs {
		set[id] = struct{}{}
	}
	var out []fateaidomain.Card
	for _, c := range m.cards {
		if _, ok := set[c.LocalOrderID]; ok {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (m *memoryStore) ListCardsByPurchaseID(purchaseID uint) ([]fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []fateaidomain.Card
	for _, c := range m.cards {
		if c.PurchaseID == purchaseID {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (m *memoryStore) ListCards(_ fateaicontract.CardListFilter) ([]fateaidomain.Card, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]fateaidomain.Card, 0, len(m.cards))
	for _, c := range m.cards {
		out = append(out, *c)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) ListInFlightCards(_ int) ([]fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []fateaidomain.Card
	for _, c := range m.cards {
		if fateaidomain.IsInFlightRedeemState(c.RedeemState) {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (m *memoryStore) ClaimCardForRedeem(cardID uint, account string, now time.Time) (*fateaidomain.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cards[cardID]
	if !ok {
		return nil, fateaicontract.ErrCardNotFound
	}
	if !c.CanSubmitRedeem() {
		return nil, fateaicontract.ErrCardNotRedeemable
	}
	c.AttemptCount++
	c.RedeemState = fateaidomain.RedeemStateSubmitting
	c.CurrentIdempotencyKey = fmt.Sprintf("frd_%d_a%d", c.ID, c.AttemptCount)
	c.SubmittedAccount = account
	c.UpdatedAt = now
	cp := *c
	return &cp, nil
}

func (m *memoryStore) UpdateCardFields(id uint, fields map[string]interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cards[id]
	if !ok {
		return nil
	}
	if v, ok := fields["card_status"].(string); ok {
		c.CardStatus = v
	}
	if v, ok := fields["redeem_state"].(string); ok {
		c.RedeemState = v
	}
	if v, ok := fields["retryable"].(bool); ok {
		c.Retryable = v
	}
	if v, ok := fields["redeem_message"].(string); ok {
		c.RedeemMessage = v
	}
	if v, ok := fields["redeemed_account"].(string); ok {
		c.RedeemedAccount = v
	}
	if v, ok := fields["last_upstream_updated_at"].(*time.Time); ok {
		c.LastUpstreamUpdatedAt = v
	}
	return nil
}

type fakeOrders struct {
	order         *fateaicontract.LocalOrderSnapshot
	lastPayload   string
	syncCallCount int
}

func (f *fakeOrders) GetByID(uint) (*fateaicontract.LocalOrderSnapshot, error) { return f.order, nil }
func (f *fakeOrders) GetByOrderNoForUser(string, uint) (*fateaicontract.LocalOrderSnapshot, error) {
	return f.order, nil
}
func (f *fakeOrders) GetByOrderNoForGuest(string, string, string) (*fateaicontract.LocalOrderSnapshot, error) {
	return f.order, nil
}
func (f *fakeOrders) SyncOrderFulfillment(_ uint, payload string, _ jsonmap.JSON, _ time.Time) error {
	f.lastPayload = payload
	f.syncCallCount++
	return nil
}

type fakeClient struct {
	products         []fateaicontract.ProductItem
	createOrderCalls []fateaicontract.CreateOrderRequest
	createOrderFn    func(req fateaicontract.CreateOrderRequest) (*fateaicontract.CreateOrderResponse, error)
	submitCalls      []fateaicontract.RedeemSubmitRequest
	submitFn         func(req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error)
	listRedeemsFn    func(since string, limit int) (*fateaicontract.ListRedeemResponse, error)
}

func (c *fakeClient) GetAccount(context.Context, string, string) (*fateaicontract.AccountResponse, error) {
	return &fateaicontract.AccountResponse{BalanceFen: 12000, API: fateaicontract.AccountAPIConf{RateLimitPerMin: 60}}, nil
}
func (c *fakeClient) ListProducts(context.Context, string, string) (*fateaicontract.ProductsResponse, error) {
	return &fateaicontract.ProductsResponse{Products: c.products}, nil
}
func (c *fakeClient) CreateOrder(_ context.Context, _, _ string, req fateaicontract.CreateOrderRequest) (*fateaicontract.CreateOrderResponse, error) {
	c.createOrderCalls = append(c.createOrderCalls, req)
	return c.createOrderFn(req)
}
func (c *fakeClient) GetOrder(context.Context, string, string, string) (*fateaicontract.GetOrderResponse, error) {
	return nil, nil
}
func (c *fakeClient) SubmitRedeem(_ context.Context, _, _ string, req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error) {
	c.submitCalls = append(c.submitCalls, req)
	return c.submitFn(req)
}
func (c *fakeClient) GetRedeem(context.Context, string, string, string) (*fateaicontract.GetRedeemResponse, error) {
	return nil, nil
}
func (c *fakeClient) ListRedeems(_ context.Context, _, _, since string, limit int) (*fateaicontract.ListRedeemResponse, error) {
	return c.listRedeemsFn(since, limit)
}
func (c *fakeClient) SetRateLimitPerMin(int) {}

func TestAutoPurchasePriceChangeAutoRedeemAndIncrementalPoll(t *testing.T) {
	store := newMemoryStore()
	binding, err := store.CreateBindingWithReturn(&fateaidomain.Binding{
		LocalProductID:    10,
		FateAIProductID:   "persona-single",
		FateAIProductType: fateaidomain.ProductTypeKYCCard,
		FateAISKU:         "persona",
		MaxUnitPriceFen:   9000,
		AutoRedeemEnabled: true,
		AccountFieldKey:   "account",
		LinkFieldKey:      "link",
		IsActive:          true,
	})
	if err != nil {
		t.Fatalf("create binding: %v", err)
	}

	orders := &fakeOrders{
		order: &fateaicontract.LocalOrderSnapshot{
			ID:      101,
			UserID:  7,
			OrderNo: "DJ202612190001",
			Status:  constants.OrderStatusPaid,
			Items: []fateaicontract.LocalOrderItemSnapshot{{
				ID:        201,
				ProductID: binding.LocalProductID,
				Quantity:  1,
				ManualFormSubmissionJSON: jsonmap.JSON{
					"account": "buyer@example.com",
					"link":    "https://verify.example.com/session/abc",
				},
			}},
		},
	}

	newPrice := int64(8500)
	t1 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(30 * time.Second)
	redeemedAccount := "buyer@example.com"

	client := &fakeClient{
		products: []fateaicontract.ProductItem{{
			ProductID:    "persona-single",
			Type:         "kyc_card",
			SKU:          "persona",
			Name:         "Persona",
			UnitPriceFen: 8000,
			StockStatus:  "in_stock",
			MaxQty:       10,
			Available:    true,
		}},
		createOrderFn: func(req fateaicontract.CreateOrderRequest) (*fateaicontract.CreateOrderResponse, error) {
			if req.ExpectedUnitPriceFen == 8000 {
				return nil, &fateaicontract.APIError{StatusCode: 409, Code: "price_changed", Detail: "price changed", UnitPriceFen: &newPrice}
			}
			return &fateaicontract.CreateOrderResponse{
				Order: fateaicontract.OrderInfo{
					OrderNo:   "FW0001",
					ProductID: "persona-single",
					SKU:       "persona",
					Quantity:  1,
					UnitPrice: 8500,
					TotalFen:  8500,
					Items: []fateaicontract.OrderItem{{
						Seq:        1,
						Type:       "redeem_card",
						CardCode:   "PER-AAAA-BBBB-CCCC",
						CardStatus: "unused",
					}},
				},
			}, nil
		},
		submitFn: func(req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error) {
			return &fateaicontract.RedeemSubmitResponse{
				Redeem: fateaicontract.RedeemRecord{
					CardCode:   req.CardCode,
					SKU:        "persona",
					CardStatus: "locked",
					State:      "queued",
					Retryable:  false,
					UpdatedAt:  &t1,
				},
			}, nil
		},
		listRedeemsFn: func(since string, limit int) (*fateaicontract.ListRedeemResponse, error) {
			return &fateaicontract.ListRedeemResponse{
				Items: []fateaicontract.RedeemRecord{{
					CardCode:        "PER-AAAA-BBBB-CCCC",
					SKU:             "persona",
					CardStatus:      "redeemed",
					State:           "succeeded",
					Retryable:       false,
					RedeemedAccount: &redeemedAccount,
					UpdatedAt:       &t2,
				}},
				NextSince: t2.Format(time.RFC3339),
			}, nil
		},
	}

	svc := NewService(Options{
		Store:         store,
		Client:        client,
		Orders:        orders,
		AppSecretKey:  "test-secret-key",
		EnvAPIKeyFunc: func() string { return "fk_live_test_key_123456" },
	})

	if err := svc.HandleOrderPaid(101); err != nil {
		t.Fatalf("HandleOrderPaid: %v", err)
	}
	if err := svc.ProcessDuePurchases(context.Background()); err != nil {
		t.Fatalf("ProcessDuePurchases: %v", err)
	}

	if len(client.createOrderCalls) != 2 {
		t.Fatalf("expected 2 CreateOrder calls (price_changed reconfirm), got %d", len(client.createOrderCalls))
	}
	if len(client.submitCalls) != 1 || client.submitCalls[0].CardCode != "PER-AAAA-BBBB-CCCC" {
		t.Fatalf("expected 1 auto SubmitRedeem call, got %+v", client.submitCalls)
	}

	purchases, _, _ := store.ListPurchases(fateaicontract.PurchaseListFilter{})
	if len(purchases) != 1 || purchases[0].CheckoutLink != "" {
		t.Fatalf("checkout link must be cleared after purchase, got %+v", purchases)
	}

	updated, err := svc.PollIncrementalRedeems(context.Background(), false)
	if err != nil || updated != 1 {
		t.Fatalf("expected 1 updated card from incremental poll, got updated=%d err=%v", updated, err)
	}

	// 再次用相同 updatedAt 轮询应自动去重，updated == 0
	updatedAgain, err := svc.PollIncrementalRedeems(context.Background(), true)
	if err != nil || updatedAgain != 0 {
		t.Fatalf("expected deduped 0 updates on same updatedAt, got updated=%d err=%v", updatedAgain, err)
	}

	view, err := svc.GetOrderViewForUser("DJ202612190001", 7)
	if err != nil || len(view.Cards) != 1 {
		t.Fatalf("GetOrderViewForUser: %v %+v", err, view)
	}
	if view.Cards[0].CardCode != "PER-AAAA-BBBB-CCCC" || view.Cards[0].RedeemState != "succeeded" {
		t.Fatalf("unexpected card view: %+v", view.Cards[0])
	}
}

func TestRetryableFailedRedeemGeneratesNewIdempotencyKey(t *testing.T) {
	store := newMemoryStore()
	orders := &fakeOrders{
		order: &fateaicontract.LocalOrderSnapshot{
			ID:      301,
			UserID:  9,
			OrderNo: "DJ202612190002",
			Status:  constants.OrderStatusDelivered,
		},
	}
	_ = store.CreateCardsAndMarkPurchased(1, nil, []fateaidomain.Card{{
		PurchaseID:   1,
		LocalOrderID: 301,
		LocalOrderNo: "DJ202612190002",
		Seq:          1,
		CardCode:     "PER-1111-2222-3333",
		CardStatus:   "unused",
		RedeemState:  fateaidomain.RedeemStateNotSubmitted,
		Retryable:    true,
	}})

	t1 := time.Now().UTC()
	attempt := 0
	client := &fakeClient{
		submitFn: func(req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error) {
			attempt++
			if attempt == 1 {
				return &fateaicontract.RedeemSubmitResponse{
					Redeem: fateaicontract.RedeemRecord{
						CardCode:   req.CardCode,
						CardStatus: "unused",
						State:      "failed",
						Retryable:  true,
						Message:    "link expired",
						UpdatedAt:  &t1,
					},
				}, nil
			}
			t2 := t1.Add(time.Second)
			return &fateaicontract.RedeemSubmitResponse{
				Redeem: fateaicontract.RedeemRecord{
					CardCode:   req.CardCode,
					CardStatus: "locked",
					State:      "queued",
					Retryable:  false,
					UpdatedAt:  &t2,
				},
			}, nil
		},
	}

	svc := NewService(Options{
		Store:         store,
		Client:        client,
		Orders:        orders,
		AppSecretKey:  "test-secret-key",
		EnvAPIKeyFunc: func() string { return "fk_live_test_key_123456" },
	})

	cards, _, _ := store.ListCards(fateaicontract.CardListFilter{})
	cardID := cards[0].ID

	view1, err := svc.SubmitCardRedeemByUser(context.Background(), "DJ202612190002", 9, cardID, "user@example.com", "https://verify.example.com/old")
	if err != nil || !view1.CanSubmit || view1.RedeemState != "failed" {
		t.Fatalf("expected retryable failed state, got view=%+v err=%v", view1, err)
	}

	view2, err := svc.SubmitCardRedeemByUser(context.Background(), "DJ202612190002", 9, cardID, "user@example.com", "https://verify.example.com/new")
	if err != nil || view2.RedeemState != "queued" || view2.CanSubmit {
		t.Fatalf("expected queued state on retry, got view=%+v err=%v", view2, err)
	}

	if len(client.submitCalls) != 2 || client.submitCalls[0].IdempotencyKey == client.submitCalls[1].IdempotencyKey {
		t.Fatalf("retry must use a new idempotency key: %+v", client.submitCalls)
	}
}

func TestSubmitCardRedeemPublicUsesCardCodeAndHidesOrderData(t *testing.T) {
	store := newMemoryStore()
	_ = store.CreateCardsAndMarkPurchased(1, nil, []fateaidomain.Card{{
		PurchaseID:   1,
		LocalOrderID: 301,
		LocalOrderNo: "DJ202612190003",
		Seq:          1,
		CardCode:     "PER-PUBLIC-1111",
		CardStatus:   "unused",
		RedeemState:  fateaidomain.RedeemStateNotSubmitted,
		Retryable:    true,
	}})
	client := &fakeClient{
		submitFn: func(req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error) {
			now := time.Now().UTC()
			return &fateaicontract.RedeemSubmitResponse{Redeem: fateaicontract.RedeemRecord{
				CardCode: req.CardCode, CardStatus: "locked", State: "queued", UpdatedAt: &now,
			}}, nil
		},
	}
	svc := NewService(Options{
		Store: store, Client: client, AppSecretKey: "test-secret-key",
		EnvAPIKeyFunc: func() string { return "fk_live_test_key_123456" },
	})

	view, err := svc.SubmitCardRedeemPublic(context.Background(), "PER-PUBLIC-1111", "buyer@example.com", "https://verify.example.com/session/public")
	if err != nil {
		t.Fatalf("SubmitCardRedeemPublic: %v", err)
	}
	if view.RedeemState != fateaidomain.RedeemStateQueued || view.CardStatus != "locked" {
		t.Fatalf("unexpected public redeem view: %+v", view)
	}
	if client.submitCalls[0].CardCode != "PER-PUBLIC-1111" {
		t.Fatalf("unexpected card code submitted: %+v", client.submitCalls[0])
	}
}

func (m *memoryStore) CreateBindingWithReturn(b *fateaidomain.Binding) (*fateaidomain.Binding, error) {
	if err := m.CreateBinding(b); err != nil {
		return nil, err
	}
	return b, nil
}
