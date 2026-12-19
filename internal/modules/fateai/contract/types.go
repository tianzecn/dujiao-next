package contract

import (
	"context"
	"errors"
	"time"

	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

var (
	ErrDisabled          = errors.New("fateai integration disabled")
	ErrNotConfigured     = errors.New("fateai api key not configured")
	ErrBindingNotFound   = errors.New("fateai product binding not found")
	ErrBindingExists     = errors.New("fateai product binding already exists")
	ErrBindingInvalid    = errors.New("fateai product binding invalid")
	ErrPurchaseNotFound  = errors.New("fateai purchase not found")
	ErrPurchaseStatus    = errors.New("fateai purchase status invalid")
	ErrCardNotFound      = errors.New("fateai card not found")
	ErrCardNotRedeemable = errors.New("fateai card cannot be redeemed right now")
	ErrRedeemInput       = errors.New("fateai redeem account or link invalid")
	ErrOrderNotFound     = errors.New("order not found")
	ErrOrderNotPaid      = errors.New("order is not paid")
	ErrCloudflareBlocked = errors.New("fateai temporarily paused due to cloudflare challenge")
	ErrRateLimited       = errors.New("fateai rate limited")
	ErrRefreshTooSoon    = errors.New("fateai refresh too frequent")
)

// AccountResponse 对应 GET /account 响应。
type AccountResponse struct {
	UserID      int64           `json:"userId"`
	Email       string          `json:"email"`
	BalanceFen  int64           `json:"balanceFen"`
	PricingTier string          `json:"pricingTier"`
	API         AccountAPIConf  `json:"api"`
	Services    AccountServices `json:"services"`
}

type AccountAPIConf struct {
	KeyPrefix          string   `json:"keyPrefix"`
	Scopes             []string `json:"scopes"`
	RateLimitPerMin    int      `json:"rateLimitPerMin"`
	DailySpendLimitFen *int64   `json:"dailySpendLimitFen"`
	SpentLast24hFen    int64    `json:"spentLast24hFen"`
	AllowForeignCards  bool     `json:"allowForeignCards"`
}

type AccountServices struct {
	Shop   bool `json:"shop"`
	Wallet bool `json:"wallet"`
	Redeem bool `json:"redeem"`
}

// ProductItem 对应 GET /products 中的商品条目。
type ProductItem struct {
	ProductID        string `json:"productId"`
	Type             string `json:"type"`
	SKU              string `json:"sku"`
	Name             string `json:"name"`
	UnitPriceFen     int64  `json:"unitPriceFen"`
	StandardPriceFen int64  `json:"standardPriceFen"`
	PriceTier        string `json:"priceTier"`
	StockStatus      string `json:"stockStatus"`
	MaxQty           int    `json:"maxQty"`
	Available        bool   `json:"available"`
}

type ProductsResponse struct {
	PricingTier string        `json:"pricingTier"`
	Products    []ProductItem `json:"products"`
}

// CreateOrderRequest 对应 POST /orders 请求体。
type CreateOrderRequest struct {
	ProductID            string `json:"productId"`
	Quantity             int    `json:"quantity"`
	ExpectedUnitPriceFen int64  `json:"expectedUnitPriceFen"`
	IdempotencyKey       string `json:"idempotencyKey"`
}

type OrderItem struct {
	Seq            int        `json:"seq"`
	Type           string     `json:"type"`
	CardCode       string     `json:"cardCode"`
	MaskedCardCode string     `json:"maskedCardCode"`
	CardStatus     string     `json:"cardStatus"`
	ExpiresAt      *time.Time `json:"expiresAt"`
}

type OrderInfo struct {
	OrderNo     string      `json:"orderNo"`
	Source      string      `json:"source"`
	Status      string      `json:"status"`
	ProductID   string      `json:"productId"`
	Type        string      `json:"type"`
	SKU         string      `json:"sku"`
	Quantity    int         `json:"quantity"`
	UnitPrice   int64       `json:"unitPriceFen"`
	TotalFen    int64       `json:"totalFen"`
	CreatedAt   *time.Time  `json:"createdAt"`
	FulfilledAt *time.Time  `json:"fulfilledAt"`
	RefundedAt  *time.Time  `json:"refundedAt"`
	Items       []OrderItem `json:"items"`
}

type WalletInfo struct {
	BalanceFen int64 `json:"balanceFen"`
}

type CreateOrderResponse struct {
	Order    OrderInfo  `json:"order"`
	Wallet   WalletInfo `json:"wallet"`
	Replayed bool       `json:"replayed"`
}

type GetOrderResponse struct {
	Order OrderInfo `json:"order"`
}

// RedeemSubmitRequest 对应 POST /redeem/submit 请求体。
type RedeemSubmitRequest struct {
	CardCode       string `json:"cardCode"`
	Account        string `json:"account"`
	Link           string `json:"link"`
	IdempotencyKey string `json:"idempotencyKey"`
}

type RedeemAttempt struct {
	AttemptID  int64      `json:"attemptId"`
	Account    string     `json:"account"`
	MaskedLink string     `json:"maskedLink"`
	Phase      string     `json:"phase"`
	Outcome    *string    `json:"outcome"`
	Message    string     `json:"message"`
	OrderNo    *string    `json:"orderNo"`
	CreatedAt  *time.Time `json:"createdAt"`
	AcceptedAt *time.Time `json:"acceptedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

type RedeemRecord struct {
	CardCode        string          `json:"cardCode"`
	SKU             string          `json:"sku"`
	CardStatus      string          `json:"cardStatus"`
	Expired         bool            `json:"expired"`
	ExpiresAt       *time.Time      `json:"expiresAt"`
	State           string          `json:"state"`
	Retryable       bool            `json:"retryable"`
	UpstreamOrderNo *string         `json:"upstreamOrderNo"`
	Message         string          `json:"message"`
	RedeemedAccount *string         `json:"redeemedAccount"`
	RedeemedAt      *time.Time      `json:"redeemedAt"`
	UpdatedAt       *time.Time      `json:"updatedAt"`
	Attempts        []RedeemAttempt `json:"attempts"`
}

type RedeemSubmitResponse struct {
	Redeem   RedeemRecord `json:"redeem"`
	Replayed bool         `json:"replayed"`
}

type GetRedeemResponse struct {
	Redeem RedeemRecord `json:"redeem"`
}

type ListRedeemResponse struct {
	Items     []RedeemRecord `json:"items"`
	NextSince string         `json:"nextSince"`
}

// APIError 表示 FateAI 服务端返回的错误（含结构化错误码与 Cloudflare 拦截标记）。
type APIError struct {
	StatusCode    int
	Code          string
	Detail        string
	Fields        map[string]interface{}
	UnitPriceFen  *int64
	BalanceFen    *int64
	ShortfallFen  *int64
	RequiredScope string
	LimitFen      *int64
	SpentFen      *int64
	RetryAfterSec int
	RequestID     string
	CFRay         string
	IsCloudflare  bool
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.IsCloudflare {
		return "cloudflare challenge/block (cf_ray=" + e.CFRay + ")"
	}
	if e.Code != "" && e.Detail != "" {
		return e.Code + ": " + e.Detail
	}
	if e.Code != "" {
		return e.Code
	}
	if e.Detail != "" {
		return e.Detail
	}
	return "fateai api error"
}

// Client 定义 FateAI 服务端 HTTP 客户端端口。
type Client interface {
	GetAccount(ctx context.Context, baseURL, apiKey string) (*AccountResponse, error)
	ListProducts(ctx context.Context, baseURL, apiKey string) (*ProductsResponse, error)
	CreateOrder(ctx context.Context, baseURL, apiKey string, req CreateOrderRequest) (*CreateOrderResponse, error)
	GetOrder(ctx context.Context, baseURL, apiKey, orderNo string) (*GetOrderResponse, error)
	SubmitRedeem(ctx context.Context, baseURL, apiKey string, req RedeemSubmitRequest) (*RedeemSubmitResponse, error)
	GetRedeem(ctx context.Context, baseURL, apiKey, cardCode string) (*GetRedeemResponse, error)
	ListRedeems(ctx context.Context, baseURL, apiKey, updatedSince string, limit int) (*ListRedeemResponse, error)
	SetRateLimitPerMin(limit int)
}

// PurchaseListFilter 采购任务列表过滤条件。
type PurchaseListFilter struct {
	Page     int
	PageSize int
	Status   string
	OrderNo  string
}

// CardListFilter 卡密核销列表过滤条件。
type CardListFilter struct {
	Page        int
	PageSize    int
	RedeemState string
	OrderNo     string
	CardCode    string
}

// Store 定义 FateAI 模块持久化端口。
type Store interface {
	GetConfig() (*fateaidomain.Config, error)
	SaveConfig(cfg *fateaidomain.Config) error

	GetSyncState() (*fateaidomain.SyncState, error)
	SaveSyncState(state *fateaidomain.SyncState) error

	ListBindings() ([]fateaidomain.Binding, error)
	GetBindingByID(id uint) (*fateaidomain.Binding, error)
	FindActiveBinding(productID, skuID uint) (*fateaidomain.Binding, error)
	CreateBinding(binding *fateaidomain.Binding) error
	UpdateBinding(binding *fateaidomain.Binding) error
	DeleteBinding(id uint) error

	CreatePurchase(purchase *fateaidomain.Purchase) error
	GetPurchaseByID(id uint) (*fateaidomain.Purchase, error)
	GetPurchaseByIdempotencyKey(key string) (*fateaidomain.Purchase, error)
	ListPurchasesByOrderIDs(orderIDs []uint) ([]fateaidomain.Purchase, error)
	ListPurchases(filter PurchaseListFilter) ([]fateaidomain.Purchase, int64, error)
	ListDuePurchases(now time.Time, limit int) ([]fateaidomain.Purchase, error)
	ClaimPurchaseForProcessing(id uint, expectedStatuses []string, now time.Time) (bool, error)
	UpdatePurchaseFields(id uint, fields map[string]interface{}) error

	CreateCardsAndMarkPurchased(purchaseID uint, purchaseUpdates map[string]interface{}, cards []fateaidomain.Card) error
	GetCardByID(id uint) (*fateaidomain.Card, error)
	GetCardByCode(cardCode string) (*fateaidomain.Card, error)
	ListCardsByOrderIDs(orderIDs []uint) ([]fateaidomain.Card, error)
	ListCardsByPurchaseID(purchaseID uint) ([]fateaidomain.Card, error)
	ListCards(filter CardListFilter) ([]fateaidomain.Card, int64, error)
	ListInFlightCards(limit int) ([]fateaidomain.Card, error)
	ClaimCardForRedeem(cardID uint, account string, now time.Time) (*fateaidomain.Card, error)
	UpdateCardFields(id uint, fields map[string]interface{}) error
}

// LocalOrderSnapshot 描述订单最小快照。
type LocalOrderSnapshot struct {
	ID         uint
	ParentID   *uint
	UserID     uint
	GuestEmail string
	OrderNo    string
	Status     string
	PaidAt     *time.Time
	Items      []LocalOrderItemSnapshot
	Children   []LocalOrderSnapshot
}

type LocalOrderItemSnapshot struct {
	ID                       uint
	ProductID                uint
	SKUID                    uint
	Title                    jsonmap.JSON
	Quantity                 int
	FulfillmentType          string
	ManualFormSubmissionJSON jsonmap.JSON
}

// OrderGateway 定义 FateAI 对本地订单与交付记录的读写端口。
type OrderGateway interface {
	GetByID(orderID uint) (*LocalOrderSnapshot, error)
	GetByOrderNoForUser(orderNo string, userID uint) (*LocalOrderSnapshot, error)
	GetByOrderNoForGuest(orderNo, email, password string) (*LocalOrderSnapshot, error)
	SyncOrderFulfillment(orderID uint, payload string, deliveryData jsonmap.JSON, now time.Time) error
}

// ProductGateway 定义为本地商品补充可选 KYC 表单字段的端口。
type ProductGateway interface {
	EnsureOptionalKYCFormSchema(productID uint, accountKey, linkKey string) error
}
