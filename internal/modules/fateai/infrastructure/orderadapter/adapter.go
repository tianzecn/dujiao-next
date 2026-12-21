package orderadapter

import (
	"strconv"
	"strings"
	"time"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	"github.com/dujiao-next/internal/modules/catalog/product/manualform"
	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type FulfillmentSyncer interface {
	SyncOrderFulfillment(orderID uint, payload string, deliveryData jsonmap.JSON, now time.Time) error
}

// Adapter 桥接订单仓储、商品仓储与 FateAI 交付同步端口。
type Adapter struct {
	orders      ordercontract.Store
	products    productcontract.Repository
	fulfillment FulfillmentSyncer
}

var (
	_ fateaicontract.OrderGateway   = (*Adapter)(nil)
	_ fateaicontract.ProductGateway = (*Adapter)(nil)
)

func New(orders ordercontract.Store, products productcontract.Repository, fulfillment FulfillmentSyncer) *Adapter {
	return &Adapter{
		orders:      orders,
		products:    products,
		fulfillment: fulfillment,
	}
}

func (a *Adapter) GetByID(orderID uint) (*fateaicontract.LocalOrderSnapshot, error) {
	if a.orders == nil || orderID == 0 {
		return nil, nil
	}
	order, err := a.orders.GetByID(orderID)
	if err != nil || order == nil {
		return nil, err
	}
	return toOrderSnapshot(order), nil
}

func (a *Adapter) GetByOrderNoForUser(orderNo string, userID uint) (*fateaicontract.LocalOrderSnapshot, error) {
	if a.orders == nil || userID == 0 || strings.TrimSpace(orderNo) == "" {
		return nil, nil
	}
	order, err := a.orders.GetAnyByOrderNoAndUser(strings.TrimSpace(orderNo), userID)
	if err != nil || order == nil {
		return nil, err
	}
	return toOrderSnapshot(order), nil
}

func (a *Adapter) GetByOrderNoForGuest(orderNo, email, password string) (*fateaicontract.LocalOrderSnapshot, error) {
	if a.orders == nil || strings.TrimSpace(orderNo) == "" {
		return nil, nil
	}
	order, err := a.orders.GetAnyByOrderNoAndGuest(strings.TrimSpace(orderNo), strings.TrimSpace(email), strings.TrimSpace(password))
	if err != nil || order == nil {
		return nil, err
	}
	return toOrderSnapshot(order), nil
}

func (a *Adapter) SyncOrderFulfillment(orderID uint, payload string, deliveryData jsonmap.JSON, now time.Time) error {
	if a.fulfillment == nil {
		return nil
	}
	return a.fulfillment.SyncOrderFulfillment(orderID, payload, deliveryData, now)
}

// EnsureOptionalKYCFormSchema 为绑定了 FateAI 的商品追加可选的 Claude 账号与验证长链接表单字段。
// 若已有同名字段则保留不覆盖，买家下单时可选择先填（自动核销）或留空（付款后在订单详情页自助提交）。
func (a *Adapter) EnsureOptionalKYCFormSchema(productID uint, accountKey, linkKey string) error {
	if a.products == nil || productID == 0 {
		return nil
	}
	product, err := a.products.GetAdminByID(strconv.FormatUint(uint64(productID), 10))
	if err != nil || product == nil {
		return err
	}

	accountKey = strings.ToLower(strings.TrimSpace(accountKey))
	if accountKey == "" {
		accountKey = fateaidomain.DefaultAccountFieldKey
	}
	linkKey = strings.ToLower(strings.TrimSpace(linkKey))
	if linkKey == "" {
		linkKey = fateaidomain.DefaultLinkFieldKey
	}

	existingFields := make([]interface{}, 0)
	existingKeys := make(map[string]struct{})
	if rawFields, ok := product.ManualFormSchemaJSON["fields"]; ok {
		switch typed := rawFields.(type) {
		case []interface{}:
			for _, item := range typed {
				existingFields = append(existingFields, item)
				if m, ok := item.(map[string]interface{}); ok {
					if key, ok := m["key"].(string); ok {
						existingKeys[strings.ToLower(strings.TrimSpace(key))] = struct{}{}
					}
				}
			}
		case []jsonmap.JSON:
			for _, item := range typed {
				existingFields = append(existingFields, map[string]interface{}(item))
				if key, ok := item["key"].(string); ok {
					existingKeys[strings.ToLower(strings.TrimSpace(key))] = struct{}{}
				}
			}
		}
	}

	// NormalizeSchema 只接受 map[string]interface{} 形式的字段与多语言文案（与 JSON 解码结果一致），
	// 不能用 jsonmap.JSON 这类具名 map 类型，否则会被判定为 schema 无效。
	changed := false
	if _, exists := existingKeys[accountKey]; !exists {
		existingFields = append(existingFields, map[string]interface{}{
			"key":  accountKey,
			"type": "text",
			"label": map[string]interface{}{
				"zh-CN": "Claude 账号（选填，填写后付款自动核销）",
				"zh-TW": "Claude 帳號（選填，填寫後付款自動核銷）",
				"en-US": "Claude Account (Optional, auto-redeem after payment)",
			},
			"placeholder": map[string]interface{}{
				"zh-CN": "例如 customer@example.com（可留空，付款后在订单页提交）",
				"zh-TW": "例如 customer@example.com（可留空，付款後在訂單頁提交）",
				"en-US": "e.g. customer@example.com (optional, can submit after payment)",
			},
			"required": false,
		})
		changed = true
	}
	if _, exists := existingKeys[linkKey]; !exists {
		existingFields = append(existingFields, map[string]interface{}{
			"key":  linkKey,
			"type": "textarea",
			"label": map[string]interface{}{
				"zh-CN": "KYC 验证长链接（选填，填写后付款自动核销）",
				"zh-TW": "KYC 驗證長連結（選填，填寫後付款自動核銷）",
				"en-US": "KYC Verification Link (Optional, auto-redeem after payment)",
			},
			"placeholder": map[string]interface{}{
				"zh-CN": "粘贴以 https:// 开头的完整验证链接（可留空，付款后在订单页提交）",
				"zh-TW": "貼上以 https:// 開頭的完整驗證連結（可留空，付款後在訂單頁提交）",
				"en-US": "Paste full https:// verification link (optional, can submit after payment)",
			},
			"required": false,
		})
		changed = true
	}

	if !changed {
		return nil
	}
	normalized, err := manualform.NormalizeSchema(jsonmap.JSON{"fields": existingFields})
	if err != nil {
		return err
	}
	product.ManualFormSchemaJSON = normalized
	product.UpdatedAt = time.Now()
	return a.products.Update(product)
}

func toOrderSnapshot(order *orderdomain.Order) *fateaicontract.LocalOrderSnapshot {
	if order == nil {
		return nil
	}
	snap := &fateaicontract.LocalOrderSnapshot{
		ID:         order.ID,
		ParentID:   order.ParentID,
		UserID:     order.UserID,
		GuestEmail: order.GuestEmail,
		OrderNo:    order.OrderNo,
		Status:     order.Status,
		PaidAt:     order.PaidAt,
		Items:      make([]fateaicontract.LocalOrderItemSnapshot, 0, len(order.Items)),
		Children:   make([]fateaicontract.LocalOrderSnapshot, 0, len(order.Children)),
	}
	for _, item := range order.Items {
		snap.Items = append(snap.Items, fateaicontract.LocalOrderItemSnapshot{
			ID:                       item.ID,
			ProductID:                item.ProductID,
			SKUID:                    item.SKUID,
			Title:                    item.TitleJSON,
			Quantity:                 item.Quantity,
			FulfillmentType:          item.FulfillmentType,
			ManualFormSubmissionJSON: item.ManualFormSubmissionJSON,
		})
	}
	for i := range order.Children {
		child := toOrderSnapshot(&order.Children[i])
		if child != nil {
			snap.Children = append(snap.Children, *child)
		}
	}
	return snap
}
