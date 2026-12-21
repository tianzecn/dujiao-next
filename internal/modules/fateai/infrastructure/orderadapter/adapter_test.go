package orderadapter

import (
	"encoding/json"
	"testing"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type fakeProductRepo struct {
	productcontract.Repository
	product *productdomain.Product
	updates int
}

func (f *fakeProductRepo) GetAdminByID(string) (*productdomain.Product, error) {
	return f.product, nil
}

func (f *fakeProductRepo) Update(item *productdomain.Product) error {
	f.updates++
	f.product = item
	return nil
}

func decodeSchema(t *testing.T, raw string) jsonmap.JSON {
	t.Helper()
	var schema jsonmap.JSON
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	return schema
}

func schemaFieldKeys(t *testing.T, schema jsonmap.JSON) map[string]map[string]interface{} {
	t.Helper()
	encoded, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("encode schema: %v", err)
	}
	var decoded struct {
		Fields []map[string]interface{} `json:"fields"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode normalized schema: %v", err)
	}
	result := make(map[string]map[string]interface{}, len(decoded.Fields))
	for _, field := range decoded.Fields {
		key, _ := field["key"].(string)
		result[key] = field
	}
	return result
}

func TestEnsureOptionalKYCFormSchemaAddsOptionalFields(t *testing.T) {
	repo := &fakeProductRepo{product: &productdomain.Product{ID: 1, ManualFormSchemaJSON: decodeSchema(t, `{"fields":[]}`)}}
	adapter := New(nil, repo, nil)

	if err := adapter.EnsureOptionalKYCFormSchema(1, "", ""); err != nil {
		t.Fatalf("EnsureOptionalKYCFormSchema: %v", err)
	}
	if repo.updates != 1 {
		t.Fatalf("product updates = %d, want 1", repo.updates)
	}
	fields := schemaFieldKeys(t, repo.product.ManualFormSchemaJSON)
	if len(fields) != 2 {
		t.Fatalf("fields = %v, want account and link", fields)
	}
	if fields["account"]["type"] != "text" || fields["link"]["type"] != "textarea" {
		t.Fatalf("unexpected field types: %v", fields)
	}
	for key, field := range fields {
		if field["required"] != false {
			t.Errorf("field %s should be optional: %v", key, field)
		}
		label, _ := field["label"].(map[string]interface{})
		if label["zh-CN"] == "" || label["zh-TW"] == "" || label["en-US"] == "" {
			t.Errorf("field %s label missing locales: %v", key, field["label"])
		}
	}

	if err := adapter.EnsureOptionalKYCFormSchema(1, "", ""); err != nil {
		t.Fatalf("second EnsureOptionalKYCFormSchema: %v", err)
	}
	if repo.updates != 1 {
		t.Fatalf("idempotent call updated product again: %d", repo.updates)
	}
}

func TestEnsureOptionalKYCFormSchemaKeepsExistingFields(t *testing.T) {
	existing := `{"fields":[{"key":"account","type":"text","label":{"zh-CN":"账号"},"required":true}]}`
	repo := &fakeProductRepo{product: &productdomain.Product{ID: 2, ManualFormSchemaJSON: decodeSchema(t, existing)}}
	adapter := New(nil, repo, nil)

	if err := adapter.EnsureOptionalKYCFormSchema(2, "account", "link"); err != nil {
		t.Fatalf("EnsureOptionalKYCFormSchema: %v", err)
	}
	fields := schemaFieldKeys(t, repo.product.ManualFormSchemaJSON)
	if len(fields) != 2 {
		t.Fatalf("fields = %v, want existing account plus link", fields)
	}
	if fields["account"]["required"] != true {
		t.Fatalf("existing account field was overwritten: %v", fields["account"])
	}
	if fields["link"]["required"] != false {
		t.Fatalf("link field should be optional: %v", fields["link"])
	}
}
