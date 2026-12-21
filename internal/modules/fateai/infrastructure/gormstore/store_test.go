package gormstore_test

import (
	"errors"
	"testing"
	"time"

	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	fateaigormstore "github.com/dujiao-next/internal/modules/fateai/infrastructure/gormstore"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupFateAIStoreTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&fateaidomain.Binding{}, &fateaidomain.Purchase{}, &fateaidomain.Card{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// 仓储层的原生条件写的是 local_sku_id / fateai_order_no，模型列名必须与之一致。
func TestFateAIStoreColumnNamesMatchRawQueries(t *testing.T) {
	db := setupFateAIStoreTestDB(t)
	for model, columns := range map[interface{}][]string{
		&fateaidomain.Binding{}:  {"local_sku_id", "fateai_product_id", "fateai_product_type", "fateai_sku", "fateai_product_name"},
		&fateaidomain.Purchase{}: {"local_sku_id", "fateai_product_id", "fateai_product_type", "fateai_sku", "fateai_order_no"},
		&fateaidomain.Card{}:     {"fateai_order_no", "fateai_product_id", "fateai_sku"},
	} {
		for _, column := range columns {
			if !db.Migrator().HasColumn(model, column) {
				t.Errorf("%T missing column %s", model, column)
			}
		}
	}
}

func TestFateAIStoreBindingLookup(t *testing.T) {
	store := fateaigormstore.New(setupFateAIStoreTestDB(t))

	skuBinding := &fateaidomain.Binding{LocalProductID: 1, LocalSKUID: 11, FateAIProductID: "persona-single", IsActive: true}
	if err := store.CreateBinding(skuBinding); err != nil {
		t.Fatalf("create sku binding: %v", err)
	}
	productBinding := &fateaidomain.Binding{LocalProductID: 1, FateAIProductID: "portal-single", IsActive: true}
	if err := store.CreateBinding(productBinding); err != nil {
		t.Fatalf("create product binding: %v", err)
	}

	duplicate := &fateaidomain.Binding{LocalProductID: 1, LocalSKUID: 11, FateAIProductID: "persona-single", IsActive: true}
	if err := store.CreateBinding(duplicate); !errors.Is(err, fateaicontract.ErrBindingExists) {
		t.Fatalf("duplicate binding error = %v, want ErrBindingExists", err)
	}

	found, err := store.FindActiveBinding(1, 11)
	if err != nil || found == nil || found.ID != skuBinding.ID {
		t.Fatalf("FindActiveBinding(sku) = %+v, %v; want binding %d", found, err, skuBinding.ID)
	}
	found, err = store.FindActiveBinding(1, 99)
	if err != nil || found == nil || found.ID != productBinding.ID {
		t.Fatalf("FindActiveBinding(fallback) = %+v, %v; want binding %d", found, err, productBinding.ID)
	}

	productBinding.FateAIProductID = "persona-single"
	productBinding.LocalSKUID = 11
	if err := store.UpdateBinding(productBinding); !errors.Is(err, fateaicontract.ErrBindingExists) {
		t.Fatalf("conflicting update error = %v, want ErrBindingExists", err)
	}
}

func TestFateAIStorePurchaseAndCardOrderNoSearch(t *testing.T) {
	store := fateaigormstore.New(setupFateAIStoreTestDB(t))

	purchase := &fateaidomain.Purchase{
		LocalOrderID:           7,
		LocalOrderNo:           "DJ0001",
		OrderItemID:            70,
		BindingID:              1,
		LocalProductID:         1,
		LocalSKUID:             11,
		FateAIProductID:        "persona-single",
		PurchaseIdempotencyKey: "order-7-70",
		Status:                 fateaidomain.PurchaseStatusPurchasing,
	}
	if err := store.CreatePurchase(purchase); err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	now := time.Now()
	cards := []fateaidomain.Card{{
		LocalOrderID:    7,
		LocalOrderNo:    "DJ0001",
		Seq:             1,
		FateAIOrderNo:   "FW0123456789",
		FateAIProductID: "persona-single",
		CardCode:        "PER-ABCD-EFGH-JKLM",
	}}
	updates := map[string]interface{}{
		"status":          fateaidomain.PurchaseStatusPurchased,
		"fateai_order_no": "FW0123456789",
		"purchased_at":    &now,
	}
	if err := store.CreateCardsAndMarkPurchased(purchase.ID, updates, cards); err != nil {
		t.Fatalf("mark purchased: %v", err)
	}

	purchases, total, err := store.ListPurchases(fateaicontract.PurchaseListFilter{OrderNo: "FW01234"})
	if err != nil || total != 1 || len(purchases) != 1 {
		t.Fatalf("ListPurchases by FateAI order no = %d items, total %d, err %v", len(purchases), total, err)
	}
	if purchases[0].FateAIOrderNo != "FW0123456789" || purchases[0].Status != fateaidomain.PurchaseStatusPurchased {
		t.Fatalf("purchase not updated: %+v", purchases[0])
	}

	listed, total, err := store.ListCards(fateaicontract.CardListFilter{OrderNo: "FW01234"})
	if err != nil || total != 1 || len(listed) != 1 {
		t.Fatalf("ListCards by FateAI order no = %d items, total %d, err %v", len(listed), total, err)
	}
}
