package application

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/logger"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
)

const (
	cloudflareBlockDuration = 24 * time.Hour
	defaultRateLimitBackoff = 30 * time.Second
)

// Options 汇总 FateAI 应用服务依赖。
type Options struct {
	Store          fateaicontract.Store
	Client         fateaicontract.Client
	Orders         fateaicontract.OrderGateway
	Products       fateaicontract.ProductGateway
	AppSecretKey   string
	EnvAPIKeyFunc  func() string
	EnvBaseURLFunc func() string
}

// Service 编排 FateAI 配置、商品绑定、自动购卡与 KYC 自动核销流程。
type Service struct {
	store          fateaicontract.Store
	client         fateaicontract.Client
	orders         fateaicontract.OrderGateway
	products       fateaicontract.ProductGateway
	encryptKey     []byte
	envAPIKeyFunc  func() string
	envBaseURLFunc func() string
	wakeCh         chan struct{}
}

func NewService(opts Options) *Service {
	envKey := opts.EnvAPIKeyFunc
	if envKey == nil {
		envKey = func() string { return os.Getenv("FATEAI_API_KEY") }
	}
	envBase := opts.EnvBaseURLFunc
	if envBase == nil {
		envBase = func() string { return os.Getenv("FATEAI_BASE_URL") }
	}
	return &Service{
		store:          opts.Store,
		client:         opts.Client,
		orders:         opts.Orders,
		products:       opts.Products,
		encryptKey:     crypto.DeriveKey(opts.AppSecretKey),
		envAPIKeyFunc:  envKey,
		envBaseURLFunc: envBase,
		wakeCh:         make(chan struct{}, 1),
	}
}

// WakeChannel 返回供后台 Worker 监听的即时唤醒通道。
func (s *Service) WakeChannel() <-chan struct{} {
	return s.wakeCh
}

func (s *Service) signalWorker() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

type resolvedRuntimeConfig struct {
	Enabled             bool
	BaseURL             string
	APIKey              string
	APIKeySource        string // "database" | "env" | "none"
	APIKeyPrefix        string
	PollIntervalSeconds int
}

// AdminConfigView 返回给管理后台的安全配置视图（绝不返回 API Key 明文）。
type AdminConfigView struct {
	Enabled                 bool       `json:"enabled"`
	BaseURL                 string     `json:"base_url"`
	APIKeyConfigured        bool       `json:"api_key_configured"`
	APIKeySource            string     `json:"api_key_source"`
	APIKeyPrefix            string     `json:"api_key_prefix"`
	PollIntervalSeconds     int        `json:"poll_interval_seconds"`
	NextSince               string     `json:"next_since"`
	RateLimitPerMin         int        `json:"rate_limit_per_min"`
	CloudflareBlocked       bool       `json:"cloudflare_blocked"`
	CloudflareBlockedUntil  *time.Time `json:"cloudflare_blocked_until,omitempty"`
	CloudflareLastCFRay     string     `json:"cloudflare_last_cf_ray,omitempty"`
	CloudflareLastBlockedAt *time.Time `json:"cloudflare_last_blocked_at,omitempty"`
	RateLimitedUntil        *time.Time `json:"rate_limited_until,omitempty"`
	LastPolledAt            *time.Time `json:"last_polled_at,omitempty"`
}

// UpdateConfigInput 管理后台更新配置入参。
type UpdateConfigInput struct {
	Enabled             *bool
	BaseURL             *string
	APIKey              *string // 非空时加密覆盖；ClearAPIKey 为 true 时清空数据库覆盖回落环境变量
	ClearAPIKey         bool
	PollIntervalSeconds *int
}

// BindingInput 管理后台创建/更新商品绑定入参。
type BindingInput struct {
	LocalProductID          uint
	LocalSKUID              uint
	FateAIProductID         string
	FateAIProductType       string
	FateAISKU               string
	FateAIProductName       string
	LastUnitPriceFen        int64
	MaxUnitPriceFen         int64
	AutoRedeemEnabled       bool
	AccountFieldKey         string
	LinkFieldKey            string
	IsActive                bool
	AttachOptionalFormField bool
}

func (s *Service) resolveRuntimeConfig() (*resolvedRuntimeConfig, error) {
	dbCfg, err := s.store.GetConfig()
	if err != nil {
		return nil, err
	}

	envKey := strings.TrimSpace(s.envAPIKeyFunc())
	envBase := strings.TrimRight(strings.TrimSpace(s.envBaseURLFunc()), "/")

	res := &resolvedRuntimeConfig{
		Enabled:             true,
		BaseURL:             fateaidomain.DefaultBaseURL,
		APIKeySource:        "none",
		PollIntervalSeconds: fateaidomain.DefaultPollIntervalSeconds,
	}
	if envBase != "" {
		res.BaseURL = envBase
	}
	if envKey != "" {
		res.APIKey = envKey
		res.APIKeySource = "env"
		res.APIKeyPrefix = fateaidomain.MaskKeyPrefix(envKey)
	}

	if dbCfg != nil {
		res.Enabled = dbCfg.Enabled
		if base := strings.TrimRight(strings.TrimSpace(dbCfg.BaseURL), "/"); base != "" {
			res.BaseURL = base
		}
		res.PollIntervalSeconds = clampPollInterval(dbCfg.PollIntervalSeconds)
		if strings.TrimSpace(dbCfg.APIKeyEncrypted) != "" {
			plain, decErr := crypto.Decrypt(s.encryptKey, dbCfg.APIKeyEncrypted)
			if decErr != nil {
				return nil, decErr
			}
			plain = strings.TrimSpace(plain)
			if plain != "" {
				res.APIKey = plain
				res.APIKeySource = "database"
				res.APIKeyPrefix = dbCfg.APIKeyPrefix
				if res.APIKeyPrefix == "" {
					res.APIKeyPrefix = fateaidomain.MaskKeyPrefix(plain)
				}
			}
		}
	}

	return res, nil
}

func clampPollInterval(sec int) int {
	if sec < fateaidomain.MinPollIntervalSeconds {
		return fateaidomain.DefaultPollIntervalSeconds
	}
	if sec > fateaidomain.MaxPollIntervalSeconds {
		return fateaidomain.MaxPollIntervalSeconds
	}
	return sec
}

// GetPollInterval 返回当前轮询周期。
func (s *Service) GetPollInterval() time.Duration {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil || cfg == nil {
		return time.Duration(fateaidomain.DefaultPollIntervalSeconds) * time.Second
	}
	return time.Duration(clampPollInterval(cfg.PollIntervalSeconds)) * time.Second
}

// GetAdminConfig 获取管理端配置与运行状态。
func (s *Service) GetAdminConfig() (*AdminConfigView, error) {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return nil, err
	}
	state, err := s.store.GetSyncState()
	if err != nil {
		return nil, err
	}

	view := &AdminConfigView{
		Enabled:             cfg.Enabled,
		BaseURL:             cfg.BaseURL,
		APIKeyConfigured:    cfg.APIKey != "",
		APIKeySource:        cfg.APIKeySource,
		APIKeyPrefix:        cfg.APIKeyPrefix,
		PollIntervalSeconds: cfg.PollIntervalSeconds,
		RateLimitPerMin:     fateaidomain.DefaultRateLimitPerMin,
	}
	if state != nil {
		view.NextSince = state.NextSince
		if state.RateLimitPerMin > 0 {
			view.RateLimitPerMin = state.RateLimitPerMin
		}
		view.CloudflareBlockedUntil = state.CloudflareBlockedUntil
		view.CloudflareLastCFRay = state.CloudflareLastCFRay
		view.CloudflareLastBlockedAt = state.CloudflareLastBlockedAt
		view.RateLimitedUntil = state.RateLimitedUntil
		view.LastPolledAt = state.LastPolledAt
		if state.CloudflareBlockedUntil != nil && time.Now().Before(*state.CloudflareBlockedUntil) {
			view.CloudflareBlocked = true
		}
	}
	return view, nil
}

// UpdateConfig 更新 FateAI 配置。
func (s *Service) UpdateConfig(input UpdateConfigInput) (*AdminConfigView, error) {
	existing, err := s.store.GetConfig()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if existing == nil {
		existing = &fateaidomain.Config{
			ID:                  1,
			Enabled:             true,
			BaseURL:             fateaidomain.DefaultBaseURL,
			PollIntervalSeconds: fateaidomain.DefaultPollIntervalSeconds,
			CreatedAt:           now,
		}
	}

	if input.Enabled != nil {
		existing.Enabled = *input.Enabled
	}
	if input.BaseURL != nil {
		base := strings.TrimRight(strings.TrimSpace(*input.BaseURL), "/")
		if base == "" {
			base = fateaidomain.DefaultBaseURL
		}
		existing.BaseURL = base
	}
	if input.PollIntervalSeconds != nil {
		existing.PollIntervalSeconds = clampPollInterval(*input.PollIntervalSeconds)
	}
	if input.ClearAPIKey {
		existing.APIKeyEncrypted = ""
		existing.APIKeyPrefix = ""
	} else if input.APIKey != nil && strings.TrimSpace(*input.APIKey) != "" {
		rawKey := strings.TrimSpace(*input.APIKey)
		enc, encErr := crypto.Encrypt(s.encryptKey, rawKey)
		if encErr != nil {
			return nil, encErr
		}
		existing.APIKeyEncrypted = enc
		existing.APIKeyPrefix = fateaidomain.MaskKeyPrefix(rawKey)
	}
	existing.UpdatedAt = now

	if err := s.store.SaveConfig(existing); err != nil {
		return nil, err
	}
	return s.GetAdminConfig()
}

// ClearCloudflareBlock 管理员确认恢复后清除 Cloudflare 熔断标记。
func (s *Service) ClearCloudflareBlock() error {
	state, err := s.store.GetSyncState()
	if err != nil {
		return err
	}
	if state == nil {
		return nil
	}
	state.CloudflareBlockedUntil = nil
	state.RateLimitedUntil = nil
	state.UpdatedAt = time.Now()
	return s.store.SaveSyncState(state)
}

// GetAccount 查询 FateAI 账户余额、权限与服务状态，并同步速率限制。
func (s *Service) GetAccount(ctx context.Context) (*fateaicontract.AccountResponse, error) {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return nil, err
	}
	if cfg.APIKey == "" {
		return nil, fateaicontract.ErrNotConfigured
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return nil, err
	}

	resp, err := s.client.GetAccount(ctx, cfg.BaseURL, cfg.APIKey)
	if err != nil {
		s.recordClientError(err)
		return nil, err
	}

	if resp.API.RateLimitPerMin > 0 {
		s.client.SetRateLimitPerMin(resp.API.RateLimitPerMin)
		state, stateErr := s.store.GetSyncState()
		if stateErr == nil {
			if state == nil {
				state = &fateaidomain.SyncState{ID: 1}
			}
			state.RateLimitPerMin = resp.API.RateLimitPerMin
			state.UpdatedAt = time.Now()
			_ = s.store.SaveSyncState(state)
		}
	}
	return resp, nil
}

// ListUpstreamProducts 拉取 FateAI 当前商品、价格与库存状态。
func (s *Service) ListUpstreamProducts(ctx context.Context) (*fateaicontract.ProductsResponse, error) {
	cfg, err := s.resolveRuntimeConfig()
	if err != nil {
		return nil, err
	}
	if cfg.APIKey == "" {
		return nil, fateaicontract.ErrNotConfigured
	}
	if err := s.checkCircuitBreaker(); err != nil {
		return nil, err
	}

	resp, err := s.client.ListProducts(ctx, cfg.BaseURL, cfg.APIKey)
	if err != nil {
		s.recordClientError(err)
		return nil, err
	}
	return resp, nil
}

// ListBindings 列出全部商品绑定。
func (s *Service) ListBindings() ([]fateaidomain.Binding, error) {
	return s.store.ListBindings()
}

// CreateBinding 新增本地商品与 FateAI 商品绑定。
func (s *Service) CreateBinding(input BindingInput) (*fateaidomain.Binding, error) {
	if input.LocalProductID == 0 || strings.TrimSpace(input.FateAIProductID) == "" {
		return nil, fateaicontract.ErrBindingInvalid
	}
	if input.MaxUnitPriceFen < 0 {
		return nil, fateaicontract.ErrBindingInvalid
	}
	accountKey := normalizeFieldKey(input.AccountFieldKey, fateaidomain.DefaultAccountFieldKey)
	linkKey := normalizeFieldKey(input.LinkFieldKey, fateaidomain.DefaultLinkFieldKey)
	productType := strings.TrimSpace(input.FateAIProductType)
	if productType == "" {
		productType = fateaidomain.ProductTypeKYCCard
	}

	now := time.Now()
	binding := &fateaidomain.Binding{
		LocalProductID:    input.LocalProductID,
		LocalSKUID:        input.LocalSKUID,
		FateAIProductID:   strings.TrimSpace(input.FateAIProductID),
		FateAIProductType: productType,
		FateAISKU:         strings.TrimSpace(input.FateAISKU),
		FateAIProductName: strings.TrimSpace(input.FateAIProductName),
		LastUnitPriceFen:  input.LastUnitPriceFen,
		MaxUnitPriceFen:   input.MaxUnitPriceFen,
		AutoRedeemEnabled: input.AutoRedeemEnabled,
		AccountFieldKey:   accountKey,
		LinkFieldKey:      linkKey,
		IsActive:          input.IsActive,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.store.CreateBinding(binding); err != nil {
		return nil, err
	}
	if input.AttachOptionalFormField && s.products != nil {
		if err := s.products.EnsureOptionalKYCFormSchema(binding.LocalProductID, binding.AccountFieldKey, binding.LinkFieldKey); err != nil {
			logger.Warnw("fateai_attach_form_schema_failed", "product_id", binding.LocalProductID, "error", err)
		}
	}
	return binding, nil
}

// UpdateBinding 更新商品绑定。
func (s *Service) UpdateBinding(id uint, input BindingInput) (*fateaidomain.Binding, error) {
	existing, err := s.store.GetBindingByID(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fateaicontract.ErrBindingNotFound
	}
	if input.LocalProductID == 0 || strings.TrimSpace(input.FateAIProductID) == "" || input.MaxUnitPriceFen < 0 {
		return nil, fateaicontract.ErrBindingInvalid
	}

	existing.LocalProductID = input.LocalProductID
	existing.LocalSKUID = input.LocalSKUID
	existing.FateAIProductID = strings.TrimSpace(input.FateAIProductID)
	if t := strings.TrimSpace(input.FateAIProductType); t != "" {
		existing.FateAIProductType = t
	}
	existing.FateAISKU = strings.TrimSpace(input.FateAISKU)
	existing.FateAIProductName = strings.TrimSpace(input.FateAIProductName)
	if input.LastUnitPriceFen > 0 {
		existing.LastUnitPriceFen = input.LastUnitPriceFen
	}
	existing.MaxUnitPriceFen = input.MaxUnitPriceFen
	existing.AutoRedeemEnabled = input.AutoRedeemEnabled
	existing.AccountFieldKey = normalizeFieldKey(input.AccountFieldKey, fateaidomain.DefaultAccountFieldKey)
	existing.LinkFieldKey = normalizeFieldKey(input.LinkFieldKey, fateaidomain.DefaultLinkFieldKey)
	existing.IsActive = input.IsActive
	existing.UpdatedAt = time.Now()

	if err := s.store.UpdateBinding(existing); err != nil {
		return nil, err
	}
	if input.AttachOptionalFormField && s.products != nil {
		if err := s.products.EnsureOptionalKYCFormSchema(existing.LocalProductID, existing.AccountFieldKey, existing.LinkFieldKey); err != nil {
			logger.Warnw("fateai_attach_form_schema_failed", "product_id", existing.LocalProductID, "error", err)
		}
	}
	return existing, nil
}

// DeleteBinding 删除商品绑定。
func (s *Service) DeleteBinding(id uint) error {
	return s.store.DeleteBinding(id)
}

// AttachOptionalFormSchema 为指定绑定对应的本地商品追加可选 KYC 表单字段。
func (s *Service) AttachOptionalFormSchema(bindingID uint) error {
	binding, err := s.store.GetBindingByID(bindingID)
	if err != nil {
		return err
	}
	if binding == nil {
		return fateaicontract.ErrBindingNotFound
	}
	if s.products == nil {
		return nil
	}
	return s.products.EnsureOptionalKYCFormSchema(binding.LocalProductID, binding.AccountFieldKey, binding.LinkFieldKey)
}

func (s *Service) checkCircuitBreaker() error {
	state, err := s.store.GetSyncState()
	if err != nil || state == nil {
		return nil
	}
	now := time.Now()
	if state.CloudflareBlockedUntil != nil && now.Before(*state.CloudflareBlockedUntil) {
		return fateaicontract.ErrCloudflareBlocked
	}
	if state.RateLimitedUntil != nil && now.Before(*state.RateLimitedUntil) {
		return fateaicontract.ErrRateLimited
	}
	return nil
}

func (s *Service) recordClientError(err error) {
	var apiErr *fateaicontract.APIError
	if !errors.As(err, &apiErr) {
		return
	}
	now := time.Now()
	if apiErr.IsCloudflare {
		state, stateErr := s.store.GetSyncState()
		if stateErr != nil {
			return
		}
		if state == nil {
			state = &fateaidomain.SyncState{ID: 1, RateLimitPerMin: fateaidomain.DefaultRateLimitPerMin}
		}
		until := now.Add(cloudflareBlockDuration)
		state.CloudflareBlockedUntil = &until
		state.CloudflareLastCFRay = apiErr.CFRay
		state.CloudflareLastBlockedAt = &now
		state.UpdatedAt = now
		_ = s.store.SaveSyncState(state)
		logger.Errorw("fateai_cloudflare_challenge_detected",
			"cf_ray", apiErr.CFRay,
			"status_code", apiErr.StatusCode,
			"blocked_until", until.UTC().Format(time.RFC3339),
		)
		return
	}
	if apiErr.StatusCode == 429 || apiErr.Code == "rate_limited" || apiErr.Code == "too_many_misses" {
		backoff := defaultRateLimitBackoff
		if apiErr.RetryAfterSec > 0 {
			backoff = time.Duration(apiErr.RetryAfterSec) * time.Second
		}
		state, stateErr := s.store.GetSyncState()
		if stateErr != nil {
			return
		}
		if state == nil {
			state = &fateaidomain.SyncState{ID: 1, RateLimitPerMin: fateaidomain.DefaultRateLimitPerMin}
		}
		until := now.Add(backoff)
		state.RateLimitedUntil = &until
		state.UpdatedAt = now
		_ = s.store.SaveSyncState(state)
		logger.Warnw("fateai_rate_limited",
			"code", apiErr.Code,
			"retry_after_sec", int(backoff.Seconds()),
			"request_id", apiErr.RequestID,
		)
	}
}

func normalizeFieldKey(raw, fallback string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return fallback
	}
	return v
}
