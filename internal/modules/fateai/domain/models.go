package domain

import (
	"strings"
	"time"
)

const (
	DefaultBaseURL             = "https://fate86.com/api/v1"
	DefaultPollIntervalSeconds = 15
	MinPollIntervalSeconds     = 10
	MaxPollIntervalSeconds     = 30
	DefaultRateLimitPerMin     = 60
	DefaultAccountFieldKey     = "account"
	DefaultLinkFieldKey        = "link"
)

// 采购任务状态
const (
	PurchaseStatusPending    = "pending"
	PurchaseStatusPurchasing = "purchasing"
	PurchaseStatusPurchased  = "purchased"
	PurchaseStatusFailed     = "failed"
	PurchaseStatusPaused     = "paused"
	PurchaseStatusRejected   = "rejected"
)

// 卡密核销状态
const (
	RedeemStateNotSubmitted = "not_submitted"
	RedeemStateSubmitting   = "submitting"
	RedeemStateQueued       = "queued"
	RedeemStateProcessing   = "processing"
	RedeemStateSucceeded    = "succeeded"
	RedeemStateFailed       = "failed"
	RedeemStateRejected     = "rejected"
	RedeemStateManualReview = "manual_review"
	RedeemStateVoided       = "voided"
)

// FateAI 商品与交付类型
const (
	ProductTypeKYCCard        = "kyc_card"
	ProductTypeAccountVoucher = "account_voucher"
	ItemTypeRedeemCard        = "redeem_card"
)

// Config 保存 FateAI 对接配置（单例记录，ID 恒为 1）。
type Config struct {
	ID                  uint      `gorm:"primarykey" json:"id"`
	Enabled             bool      `gorm:"not null;default:true" json:"enabled"`
	BaseURL             string    `gorm:"type:varchar(255);not null;default:'https://fate86.com/api/v1'" json:"base_url"`
	APIKeyEncrypted     string    `gorm:"type:text" json:"-"`
	APIKeyPrefix        string    `gorm:"type:varchar(32)" json:"api_key_prefix"`
	PollIntervalSeconds int       `gorm:"not null;default:15" json:"poll_interval_seconds"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func (Config) TableName() string {
	return "fateai_configs"
}

// Binding 将本地商品（及可选 SKU）绑定到 FateAI 商品。
type Binding struct {
	ID                uint       `gorm:"primarykey" json:"id"`
	LocalProductID    uint       `gorm:"index;not null" json:"local_product_id"`
	LocalSKUID        uint       `gorm:"column:local_sku_id;index;not null;default:0" json:"local_sku_id"`
	FateAIProductID   string     `gorm:"column:fateai_product_id;type:varchar(64);not null;index" json:"fateai_product_id"`
	FateAIProductType string     `gorm:"column:fateai_product_type;type:varchar(32);not null;default:'kyc_card'" json:"fateai_product_type"`
	FateAISKU         string     `gorm:"column:fateai_sku;type:varchar(64)" json:"fateai_sku"`
	FateAIProductName string     `gorm:"column:fateai_product_name;type:varchar(128)" json:"fateai_product_name"`
	LastUnitPriceFen  int64      `gorm:"not null;default:0" json:"last_unit_price_fen"`
	MaxUnitPriceFen   int64      `gorm:"not null;default:0" json:"max_unit_price_fen"`
	AutoRedeemEnabled bool       `gorm:"not null;default:true" json:"auto_redeem_enabled"`
	AccountFieldKey   string     `gorm:"type:varchar(64);not null;default:'account'" json:"account_field_key"`
	LinkFieldKey      string     `gorm:"type:varchar(64);not null;default:'link'" json:"link_field_key"`
	IsActive          bool       `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt         time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt         time.Time  `gorm:"index" json:"updated_at"`
	DeletedAt         *time.Time `gorm:"index" json:"-"`
}

func (Binding) TableName() string {
	return "fateai_product_bindings"
}

// Purchase 表示一笔本地订单对应的 FateAI 自动购卡任务。
type Purchase struct {
	ID                     uint       `gorm:"primarykey" json:"id"`
	LocalOrderID           uint       `gorm:"index;not null" json:"local_order_id"`
	ParentOrderID          *uint      `gorm:"index" json:"parent_order_id,omitempty"`
	LocalOrderNo           string     `gorm:"type:varchar(64);index;not null" json:"local_order_no"`
	OrderItemID            uint       `gorm:"index;not null" json:"order_item_id"`
	BindingID              uint       `gorm:"index;not null" json:"binding_id"`
	LocalProductID         uint       `gorm:"index;not null" json:"local_product_id"`
	LocalSKUID             uint       `gorm:"column:local_sku_id;not null;default:0" json:"local_sku_id"`
	FateAIProductID        string     `gorm:"column:fateai_product_id;type:varchar(64);not null" json:"fateai_product_id"`
	FateAIProductType      string     `gorm:"column:fateai_product_type;type:varchar(32);not null;default:'kyc_card'" json:"fateai_product_type"`
	FateAISKU              string     `gorm:"column:fateai_sku;type:varchar(64)" json:"fateai_sku"`
	Quantity               int        `gorm:"not null;default:1" json:"quantity"`
	PurchaseIdempotencyKey string     `gorm:"type:varchar(64);uniqueIndex;not null" json:"purchase_idempotency_key"`
	PriceRevision          int        `gorm:"not null;default:0" json:"price_revision"`
	ExpectedUnitPriceFen   int64      `gorm:"not null;default:0" json:"expected_unit_price_fen"`
	ActualUnitPriceFen     int64      `gorm:"not null;default:0" json:"actual_unit_price_fen"`
	TotalFen               int64      `gorm:"not null;default:0" json:"total_fen"`
	FateAIOrderNo          string     `gorm:"column:fateai_order_no;type:varchar(64);index" json:"fateai_order_no,omitempty"`
	Status                 string     `gorm:"type:varchar(32);not null;default:'pending';index" json:"status"`
	AutoRedeemEnabled      bool       `gorm:"not null;default:true" json:"auto_redeem_enabled"`
	CheckoutAccount        string     `gorm:"type:varchar(255)" json:"checkout_account,omitempty"`
	CheckoutLink           string     `gorm:"type:text" json:"-"`
	LastErrorCode          string     `gorm:"type:varchar(64)" json:"last_error_code,omitempty"`
	LastErrorMessage       string     `gorm:"type:text" json:"last_error_message,omitempty"`
	LastRequestID          string     `gorm:"type:varchar(128)" json:"last_request_id,omitempty"`
	RetryCount             int        `gorm:"not null;default:0" json:"retry_count"`
	NextRetryAt            *time.Time `gorm:"index" json:"next_retry_at,omitempty"`
	PurchasedAt            *time.Time `json:"purchased_at,omitempty"`
	CreatedAt              time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt              time.Time  `gorm:"index" json:"updated_at"`
	DeletedAt              *time.Time `gorm:"index" json:"-"`
}

func (Purchase) TableName() string {
	return "fateai_purchases"
}

// Card 表示 FateAI 订单交付出的单张卡密/凭证及其核销状态。
type Card struct {
	ID                    uint       `gorm:"primarykey" json:"id"`
	PurchaseID            uint       `gorm:"index;not null" json:"purchase_id"`
	LocalOrderID          uint       `gorm:"index;not null" json:"local_order_id"`
	ParentOrderID         *uint      `gorm:"index" json:"parent_order_id,omitempty"`
	LocalOrderNo          string     `gorm:"type:varchar(64);index;not null" json:"local_order_no"`
	Seq                   int        `gorm:"not null;default:1" json:"seq"`
	FateAIOrderNo         string     `gorm:"column:fateai_order_no;type:varchar(64);index;not null" json:"fateai_order_no"`
	FateAIProductID       string     `gorm:"column:fateai_product_id;type:varchar(64);not null" json:"fateai_product_id"`
	FateAISKU             string     `gorm:"column:fateai_sku;type:varchar(64)" json:"fateai_sku"`
	ItemType              string     `gorm:"type:varchar(32);not null;default:'redeem_card'" json:"item_type"`
	CardCode              string     `gorm:"type:varchar(128);uniqueIndex;not null" json:"card_code"`
	CardStatus            string     `gorm:"type:varchar(32);not null;default:'unused'" json:"card_status"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	RedeemState           string     `gorm:"type:varchar(32);not null;default:'not_submitted';index" json:"redeem_state"`
	Retryable             bool       `gorm:"not null;default:true" json:"retryable"`
	AttemptCount          int        `gorm:"not null;default:0" json:"attempt_count"`
	CurrentIdempotencyKey string     `gorm:"type:varchar(64)" json:"current_idempotency_key,omitempty"`
	SubmittedAccount      string     `gorm:"type:varchar(255)" json:"submitted_account,omitempty"`
	MaskedLink            string     `gorm:"type:varchar(255)" json:"masked_link,omitempty"`
	UpstreamOrderNo       string     `gorm:"type:varchar(64)" json:"upstream_order_no,omitempty"`
	RedeemMessage         string     `gorm:"type:text" json:"redeem_message,omitempty"`
	RedeemedAccount       string     `gorm:"type:varchar(255)" json:"redeemed_account,omitempty"`
	RedeemedAt            *time.Time `json:"redeemed_at,omitempty"`
	AttemptsJSON          string     `gorm:"type:text" json:"-"`
	LastErrorCode         string     `gorm:"type:varchar(64)" json:"last_error_code,omitempty"`
	LastErrorMessage      string     `gorm:"type:text" json:"last_error_message,omitempty"`
	LastRequestID         string     `gorm:"type:varchar(128)" json:"last_request_id,omitempty"`
	LastUpstreamUpdatedAt *time.Time `json:"last_upstream_updated_at,omitempty"`
	LastPolledAt          *time.Time `json:"last_polled_at,omitempty"`
	CreatedAt             time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt             time.Time  `gorm:"index" json:"updated_at"`
	DeletedAt             *time.Time `gorm:"index" json:"-"`
}

func (Card) TableName() string {
	return "fateai_cards"
}

// CanSubmitRedeem 判断卡密当前是否允许提交或重新提交 KYC 核销。
func (c *Card) CanSubmitRedeem() bool {
	if c == nil {
		return false
	}
	if !c.IsKYCRedeemable() {
		return false
	}
	if c.ExpiresAt != nil && time.Now().After(*c.ExpiresAt) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.RedeemState)) {
	case "", RedeemStateNotSubmitted:
		return c.CardStatus == "" || c.CardStatus == "unused"
	case RedeemStateFailed, RedeemStateRejected:
		return c.Retryable
	default:
		return false
	}
}

// IsKYCRedeemable 判断此交付项是否为可核销的 KYC 卡密。
func (c *Card) IsKYCRedeemable() bool {
	if c == nil {
		return false
	}
	itemType := strings.ToLower(strings.TrimSpace(c.ItemType))
	return itemType == "" || itemType == ItemTypeRedeemCard || itemType == ProductTypeKYCCard
}

// IsTerminalRedeemState 判断核销状态是否已进入终态。
func IsTerminalRedeemState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case RedeemStateSucceeded, RedeemStateFailed, RedeemStateRejected, RedeemStateManualReview, RedeemStateVoided:
		return true
	default:
		return false
	}
}

// IsInFlightRedeemState 判断核销是否正在上游处理中。
func IsInFlightRedeemState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case RedeemStateSubmitting, RedeemStateQueued, RedeemStateProcessing:
		return true
	default:
		return false
	}
}

// MaskCardCode 返回日志脱敏用的卡密格式（如 PER-****-****-JKLM）。
func MaskCardCode(code string) string {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:4] + "****" + trimmed[len(trimmed)-4:]
}

// MaskKeyPrefix 安全提取 API Key 前缀（最多 16 位）用于管理端展示。
func MaskKeyPrefix(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 16 {
		if len(trimmed) <= 6 {
			return "****"
		}
		return trimmed[:6] + "****"
	}
	return trimmed[:16]
}

// SyncState 保存增量轮询游标、速率限制与 Cloudflare 熔断状态（单例记录，ID 恒为 1）。
type SyncState struct {
	ID                      uint       `gorm:"primarykey" json:"id"`
	NextSince               string     `gorm:"type:varchar(64)" json:"next_since"`
	RateLimitPerMin         int        `gorm:"not null;default:60" json:"rate_limit_per_min"`
	CloudflareBlockedUntil  *time.Time `json:"cloudflare_blocked_until,omitempty"`
	CloudflareLastCFRay     string     `gorm:"type:varchar(128)" json:"cloudflare_last_cf_ray,omitempty"`
	CloudflareLastBlockedAt *time.Time `json:"cloudflare_last_blocked_at,omitempty"`
	RateLimitedUntil        *time.Time `json:"rate_limited_until,omitempty"`
	LastPolledAt            *time.Time `json:"last_polled_at,omitempty"`
	UpdatedAt               time.Time  `json:"updated_at"`
}

func (SyncState) TableName() string {
	return "fateai_sync_states"
}
