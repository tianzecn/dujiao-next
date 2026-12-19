package gormstore

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db *gorm.DB
}

var _ fateaicontract.Store = (*Store)(nil)

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) GetConfig() (*fateaidomain.Config, error) {
	var cfg fateaidomain.Config
	err := s.db.Where("id = ?", 1).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &cfg, nil
}

func (s *Store) SaveConfig(cfg *fateaidomain.Config) error {
	if cfg == nil {
		return nil
	}
	cfg.ID = 1
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"enabled", "base_url", "api_key_encrypted", "api_key_prefix", "poll_interval_seconds", "updated_at",
		}),
	}).Create(cfg).Error
}

func (s *Store) GetSyncState() (*fateaidomain.SyncState, error) {
	var state fateaidomain.SyncState
	err := s.db.Where("id = ?", 1).First(&state).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &state, nil
}

func (s *Store) SaveSyncState(state *fateaidomain.SyncState) error {
	if state == nil {
		return nil
	}
	state.ID = 1
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"next_since", "rate_limit_per_min", "cloudflare_blocked_until",
			"cloudflare_last_cf_ray", "cloudflare_last_blocked_at",
			"rate_limited_until", "last_polled_at", "updated_at",
		}),
	}).Create(state).Error
}

func (s *Store) ListBindings() ([]fateaidomain.Binding, error) {
	var items []fateaidomain.Binding
	if err := s.db.Where("deleted_at IS NULL").Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) GetBindingByID(id uint) (*fateaidomain.Binding, error) {
	var item fateaidomain.Binding
	if err := s.db.Where("deleted_at IS NULL AND id = ?", id).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) FindActiveBinding(productID, skuID uint) (*fateaidomain.Binding, error) {
	if productID == 0 {
		return nil, nil
	}
	var item fateaidomain.Binding
	if skuID > 0 {
		err := s.db.Where("deleted_at IS NULL AND is_active = ? AND local_product_id = ? AND local_sku_id = ?", true, productID, skuID).
			First(&item).Error
		if err == nil {
			return &item, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	err := s.db.Where("deleted_at IS NULL AND is_active = ? AND local_product_id = ? AND local_sku_id = 0", true, productID).
		First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) CreateBinding(binding *fateaidomain.Binding) error {
	var count int64
	if err := s.db.Model(&fateaidomain.Binding{}).
		Where("deleted_at IS NULL AND local_product_id = ? AND local_sku_id = ?", binding.LocalProductID, binding.LocalSKUID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fateaicontract.ErrBindingExists
	}
	return s.db.Create(binding).Error
}

func (s *Store) UpdateBinding(binding *fateaidomain.Binding) error {
	var count int64
	if err := s.db.Model(&fateaidomain.Binding{}).
		Where("deleted_at IS NULL AND id <> ? AND local_product_id = ? AND local_sku_id = ?", binding.ID, binding.LocalProductID, binding.LocalSKUID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fateaicontract.ErrBindingExists
	}
	return s.db.Save(binding).Error
}

func (s *Store) DeleteBinding(id uint) error {
	now := time.Now()
	res := s.db.Model(&fateaidomain.Binding{}).
		Where("deleted_at IS NULL AND id = ?", id).
		Update("deleted_at", &now)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fateaicontract.ErrBindingNotFound
	}
	return nil
}

func (s *Store) CreatePurchase(purchase *fateaidomain.Purchase) error {
	return s.db.Create(purchase).Error
}

func (s *Store) GetPurchaseByID(id uint) (*fateaidomain.Purchase, error) {
	var item fateaidomain.Purchase
	if err := s.db.Where("deleted_at IS NULL AND id = ?", id).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) GetPurchaseByIdempotencyKey(key string) (*fateaidomain.Purchase, error) {
	var item fateaidomain.Purchase
	if err := s.db.Where("deleted_at IS NULL AND purchase_idempotency_key = ?", key).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) ListPurchasesByOrderIDs(orderIDs []uint) ([]fateaidomain.Purchase, error) {
	if len(orderIDs) == 0 {
		return []fateaidomain.Purchase{}, nil
	}
	var items []fateaidomain.Purchase
	if err := s.db.Where("deleted_at IS NULL AND (local_order_id IN ? OR parent_order_id IN ?)", orderIDs, orderIDs).
		Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ListPurchases(filter fateaicontract.PurchaseListFilter) ([]fateaidomain.Purchase, int64, error) {
	query := s.db.Model(&fateaidomain.Purchase{}).Where("deleted_at IS NULL")
	if status := strings.TrimSpace(filter.Status); status != "" {
		query = query.Where("status = ?", status)
	}
	if orderNo := strings.TrimSpace(filter.OrderNo); orderNo != "" {
		like := "%" + orderNo + "%"
		query = query.Where("local_order_no LIKE ? OR fateai_order_no LIKE ?", like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	var items []fateaidomain.Purchase
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) ListDuePurchases(now time.Time, limit int) ([]fateaidomain.Purchase, error) {
	if limit <= 0 {
		limit = 20
	}
	var items []fateaidomain.Purchase
	err := s.db.Where(
		"deleted_at IS NULL AND ((status = ?) OR (status = ? AND next_retry_at IS NOT NULL AND next_retry_at <= ?))",
		fateaidomain.PurchaseStatusPending,
		fateaidomain.PurchaseStatusFailed,
		now,
	).Order("id ASC").Limit(limit).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ClaimPurchaseForProcessing(id uint, expectedStatuses []string, now time.Time) (bool, error) {
	if len(expectedStatuses) == 0 {
		return false, nil
	}
	res := s.db.Model(&fateaidomain.Purchase{}).
		Where("deleted_at IS NULL AND id = ? AND status IN ?", id, expectedStatuses).
		Updates(map[string]interface{}{
			"status":     fateaidomain.PurchaseStatusPurchasing,
			"updated_at": now,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (s *Store) UpdatePurchaseFields(id uint, fields map[string]interface{}) error {
	if len(fields) == 0 {
		return nil
	}
	return s.db.Model(&fateaidomain.Purchase{}).Where("deleted_at IS NULL AND id = ?", id).Updates(fields).Error
}

func (s *Store) CreateCardsAndMarkPurchased(purchaseID uint, purchaseUpdates map[string]interface{}, cards []fateaidomain.Card) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		for i := range cards {
			card := &cards[i]
			var existing fateaidomain.Card
			err := tx.Where("card_code = ?", card.CardCode).First(&existing).Error
			if err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				if err := tx.Create(card).Error; err != nil {
					return err
				}
			} else {
				card.ID = existing.ID
			}
		}
		if len(purchaseUpdates) > 0 {
			if err := tx.Model(&fateaidomain.Purchase{}).Where("id = ?", purchaseID).Updates(purchaseUpdates).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) GetCardByID(id uint) (*fateaidomain.Card, error) {
	var item fateaidomain.Card
	if err := s.db.Where("deleted_at IS NULL AND id = ?", id).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) GetCardByCode(cardCode string) (*fateaidomain.Card, error) {
	var item fateaidomain.Card
	if err := s.db.Where("deleted_at IS NULL AND card_code = ?", strings.TrimSpace(cardCode)).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) ListCardsByOrderIDs(orderIDs []uint) ([]fateaidomain.Card, error) {
	if len(orderIDs) == 0 {
		return []fateaidomain.Card{}, nil
	}
	var items []fateaidomain.Card
	if err := s.db.Where("deleted_at IS NULL AND (local_order_id IN ? OR parent_order_id IN ?)", orderIDs, orderIDs).
		Order("purchase_id ASC, seq ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ListCardsByPurchaseID(purchaseID uint) ([]fateaidomain.Card, error) {
	var items []fateaidomain.Card
	if err := s.db.Where("deleted_at IS NULL AND purchase_id = ?", purchaseID).
		Order("seq ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ListCards(filter fateaicontract.CardListFilter) ([]fateaidomain.Card, int64, error) {
	query := s.db.Model(&fateaidomain.Card{}).Where("deleted_at IS NULL")
	if state := strings.TrimSpace(filter.RedeemState); state != "" {
		query = query.Where("redeem_state = ?", state)
	}
	if orderNo := strings.TrimSpace(filter.OrderNo); orderNo != "" {
		like := "%" + orderNo + "%"
		query = query.Where("local_order_no LIKE ? OR fateai_order_no LIKE ?", like, like)
	}
	if code := strings.TrimSpace(filter.CardCode); code != "" {
		query = query.Where("card_code LIKE ?", "%"+code+"%")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	var items []fateaidomain.Card
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) ListInFlightCards(limit int) ([]fateaidomain.Card, error) {
	if limit <= 0 {
		limit = 200
	}
	var items []fateaidomain.Card
	err := s.db.Where("deleted_at IS NULL AND redeem_state IN ?", []string{
		fateaidomain.RedeemStateSubmitting,
		fateaidomain.RedeemStateQueued,
		fateaidomain.RedeemStateProcessing,
	}).Order("updated_at ASC").Limit(limit).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ClaimCardForRedeem(cardID uint, account string, now time.Time) (*fateaidomain.Card, error) {
	var claimed *fateaidomain.Card
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var card fateaidomain.Card
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("deleted_at IS NULL AND id = ?", cardID).
			First(&card).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fateaicontract.ErrCardNotFound
			}
			return err
		}
		if !card.CanSubmitRedeem() {
			return fateaicontract.ErrCardNotRedeemable
		}
		nextAttempt := card.AttemptCount + 1
		idempotencyKey := fmt.Sprintf("frd_%d_a%d", card.ID, nextAttempt)
		updates := map[string]interface{}{
			"redeem_state":            fateaidomain.RedeemStateSubmitting,
			"attempt_count":           nextAttempt,
			"current_idempotency_key": idempotencyKey,
			"submitted_account":       strings.TrimSpace(account),
			"last_error_code":         "",
			"last_error_message":      "",
			"updated_at":              now,
		}
		if err := tx.Model(&fateaidomain.Card{}).Where("id = ?", card.ID).Updates(updates).Error; err != nil {
			return err
		}
		card.RedeemState = fateaidomain.RedeemStateSubmitting
		card.AttemptCount = nextAttempt
		card.CurrentIdempotencyKey = idempotencyKey
		card.SubmittedAccount = strings.TrimSpace(account)
		card.LastErrorCode = ""
		card.LastErrorMessage = ""
		card.UpdatedAt = now
		claimed = &card
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *Store) UpdateCardFields(id uint, fields map[string]interface{}) error {
	if len(fields) == 0 {
		return nil
	}
	return s.db.Model(&fateaidomain.Card{}).Where("deleted_at IS NULL AND id = ?", id).Updates(fields).Error
}

// ── 本地订单交付同步（私有持久化结构，遵循 procurement lifecycle 同款隔离模式）──

type localOrderRecord struct {
	ID       uint               `gorm:"primarykey"`
	ParentID *uint              `gorm:"index"`
	Status   string             `gorm:"index;not null"`
	Children []localOrderRecord `gorm:"foreignKey:ParentID"`
}

func (localOrderRecord) TableName() string { return "orders" }

type localFulfillmentRecord struct {
	ID            uint           `gorm:"primarykey"`
	OrderID       uint           `gorm:"uniqueIndex;not null"`
	Type          string         `gorm:"not null"`
	Status        string         `gorm:"not null"`
	Payload       string         `gorm:"type:text"`
	LogisticsJSON jsonmap.JSON   `gorm:"type:json"`
	DeliveredAt   *time.Time     `gorm:"index"`
	CreatedAt     time.Time      `gorm:"index"`
	UpdatedAt     time.Time      `gorm:"index"`
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

func (localFulfillmentRecord) TableName() string { return "fulfillments" }

// SyncOrderFulfillment 原子同步本地订单交付记录，并在卡密签发后将订单置为已交付（不覆盖已退款/已取消订单）。
func (s *Store) SyncOrderFulfillment(orderID uint, payload string, deliveryData jsonmap.JSON, now time.Time) error {
	var parentID *uint
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order localOrderRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("deleted_at IS NULL AND id = ?", orderID).
			First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if order.Status == constants.OrderStatusRefunded || order.Status == constants.OrderStatusCanceled {
			return nil
		}
		parentID = order.ParentID

		var existing localFulfillmentRecord
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("deleted_at IS NULL AND order_id = ?", orderID).
			First(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			record := &localFulfillmentRecord{
				OrderID:       orderID,
				Type:          constants.FulfillmentTypeManual,
				Status:        constants.FulfillmentStatusDelivered,
				Payload:       payload,
				LogisticsJSON: deliveryData,
				DeliveredAt:   &now,
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			if err := tx.Create(record).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Model(&localFulfillmentRecord{}).Where("id = ?", existing.ID).Updates(map[string]interface{}{
				"status":         constants.FulfillmentStatusDelivered,
				"payload":        payload,
				"logistics_json": deliveryData,
				"updated_at":     now,
			}).Error; err != nil {
				return err
			}
		}

		if order.Status == constants.OrderStatusPaid || order.Status == constants.OrderStatusFulfilling {
			if err := tx.Model(&localOrderRecord{}).Where("id = ?", orderID).Updates(map[string]interface{}{
				"status":     constants.OrderStatusDelivered,
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if parentID != nil && *parentID > 0 {
		_ = s.syncParentOrderStatus(*parentID, now)
	}
	return nil
}

func (s *Store) syncParentOrderStatus(parentID uint, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var parent localOrderRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("deleted_at IS NULL AND id = ?", parentID).
			First(&parent).Error; err != nil {
			return err
		}
		if parent.Status == constants.OrderStatusCanceled || parent.Status == constants.OrderStatusRefunded {
			return nil
		}
		var children []localOrderRecord
		if err := tx.Where("deleted_at IS NULL AND parent_id = ?", parentID).Find(&children).Error; err != nil {
			return err
		}
		if len(children) == 0 {
			return nil
		}
		deliveredCount := 0
		for _, child := range children {
			if child.Status == constants.OrderStatusDelivered || child.Status == constants.OrderStatusCompleted {
				deliveredCount++
			}
		}
		target := ""
		switch {
		case deliveredCount == len(children):
			target = constants.OrderStatusDelivered
		case deliveredCount > 0:
			target = constants.OrderStatusPartiallyDelivered
		}
		if target == "" || target == parent.Status {
			return nil
		}
		return tx.Model(&localOrderRecord{}).Where("id = ?", parentID).Updates(map[string]interface{}{
			"status":     target,
			"updated_at": now,
		}).Error
	})
}

func normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}
