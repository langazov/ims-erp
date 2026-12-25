package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ims-erp/system/internal/api"
	"github.com/ims-erp/system/internal/payments"
)

func TestListsAndFilters(t *testing.T) {
	c := newSystem(t).admin()
	client, product := c.client("Acme"), c.product("A1", 10, 5)
	order := c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 1}}})["id"].(string)
	invoice := c.sentInvoice(client, 10)
	payment := c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 4, "method": "cash"})["id"].(string)

	for path, want := range map[string]int{
		"/orders?status=pending&search=acme": 1, "/orders?status=shipped": 0, "/orders?clientId=" + client: 1,
		"/invoices?status=sent": 1, "/invoices?status=overdue": 0, "/invoices?search=INV-": 1, "/invoices?sortBy=total&sortOrder=asc": 1,
		"/payments?method=cash": 1, "/payments?method=check": 0, "/payments?status=completed&search=acme": 1,
		"/products?search=a1": 1, "/products?status=inactive": 0, "/warehouses": 0, "/inventory/items": 0,
		"/users?role=admin": 1, "/users?search=nobody": 0, "/roles": 4, "/products/categories": 0,
	} {
		assert.Len(t, c.list(path), want, path)
	}
	assert.Equal(t, order, c.do(200, "GET", "/orders/"+order, nil)["id"])
	assert.Equal(t, "Acme", c.do(200, "GET", "/payments/"+payment, nil)["clientName"])
	assert.EqualValues(t, 1, c.do(200, "GET", "/users/stats", nil)["admin"])
	assert.NotEmpty(t, c.do(200, "GET", "/roles/permissions", nil)["modules"])
	page := c.do(200, "GET", "/clients?page=1&pageSize=1", nil)
	assert.EqualValues(t, 1, page["total"])
	assert.EqualValues(t, 1, page["totalPages"])
	c.do(200, "POST", "/clients/bulk-status", object{"ids": []string{client}, "status": "inactive"})
	assert.Equal(t, "inactive", c.do(200, "GET", "/clients/"+client, nil)["status"])
	assert.Equal(t, 409, c.send("POST", "/invoices", object{"clientId": client, "items": []object{{"description": "X", "quantity": 1, "unitPrice": 1}}}).Code)
}

func TestProductChanges(t *testing.T) {
	c := newSystem(t).admin()
	id := c.product("A1", 100, 5)
	path := "/products/" + id
	assert.Equal(t, "Renamed", c.do(200, "PATCH", path, object{"name": "Renamed"})["name"])
	c.do(200, "POST", path+"/pricing", object{"type": "base", "price": 120, "cost": 60})
	yesterday, tomorrow := time.Now().AddDate(0, 0, -1).Format(time.DateOnly), time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	c.do(200, "POST", path+"/pricing", object{"type": "sale", "price": 90, "startDate": yesterday, "endDate": tomorrow})
	product := c.do(200, "GET", path, nil)
	assert.EqualValues(t, 120, product["price"])
	assert.EqualValues(t, 90, product["salePrice"])
	pricing := c.do(200, "POST", path+"/pricing/tiers", object{"name": "Bulk", "minQuantity": 10, "price": 80})
	assert.Len(t, pricing["history"], 2)
	tier := path + "/pricing/tiers/" + pricing["tiers"].([]interface{})[0].(object)["id"].(string)
	c.do(200, "PATCH", tier, object{"price": 70})
	assert.EqualValues(t, 70, c.do(200, "GET", path+"/pricing", nil)["tiers"].([]interface{})[0].(object)["price"])
	assert.Less(t, c.send("DELETE", tier, nil).Code, 300)
	assert.Empty(t, c.do(200, "GET", path+"/pricing", nil)["tiers"])

	category := c.do(201, "POST", "/products/categories", object{"name": "Tools"})["id"].(string)
	child := c.do(201, "POST", "/products/categories", object{"name": "Saws", "parentId": category})["id"].(string)
	assert.GreaterOrEqual(t, c.send("PATCH", "/products/categories/"+category, object{"parentId": child}).Code, 400, "no loops")
	assert.Equal(t, 409, c.send("DELETE", "/products/categories/"+category, nil).Code, "it has a subcategory")
	c.do(200, "PATCH", "/products/categories/"+child, object{"name": "Hand saws"})
	assert.Len(t, c.list("/products/categories"), 2)
	c.do(204, "DELETE", "/products/categories/"+child, nil)
	assert.Less(t, c.send("DELETE", path, nil).Code, 500)
}

func TestWarehouseChanges(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	product := c.product("A1", 10, 0)
	warehouse := c.do(201, "POST", "/warehouses", object{"name": "Main", "code": "W1", "type": "main", "capacity": 100})["id"].(string)
	path := "/warehouses/" + warehouse
	assert.Equal(t, "Central", c.do(200, "PATCH", path, object{"name": "Central"})["name"])
	location := path + "/locations/" + c.do(201, "POST", path+"/locations", object{"code": "A-1", "name": "Shelf", "type": "bin", "zone": "A"})["id"].(string)
	c.do(200, "PATCH", location, object{"name": "Top shelf"})
	assert.Len(t, c.list(path+"/locations"), 1)
	c.do(204, "DELETE", location, nil)

	item := c.do(201, "POST", "/inventory/items", object{"productId": product, "warehouseId": warehouse, "quantity": 10})["id"].(string)
	c.do(200, "POST", "/inventory/items/"+item+"/adjust", object{"quantity": -2, "reason": "Broken"})
	assert.EqualValues(t, 8, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"])
	assert.Equal(t, 409, c.send("POST", "/inventory/items/"+item+"/adjust", object{"quantity": -9, "reason": "Too much"}).Code)

	// The second line cannot be fulfilled, so the first one must be undone.
	scarce := c.product("A2", 10, 0)
	operation := path + "/operations/" + c.do(201, "POST", path+"/operations", object{"type": "issue", "items": []object{
		{"productId": product, "expectedQty": 3}, {"productId": scarce, "expectedQty": 1}}})["id"].(string)
	assert.Equal(t, 409, c.send("POST", operation+"/complete", object{}).Code, "not started")
	c.do(200, "POST", operation+"/start", nil)
	assert.Equal(t, 409, c.send("POST", operation+"/complete", object{}).Code)
	assert.EqualValues(t, 8, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"])
	assert.Equal(t, "in_progress", c.do(200, "GET", operation, nil)["status"])
	c.do(200, "POST", operation+"/cancel", nil)
	assert.Len(t, c.list(path+"/operations"), 1)

	reserve := func(quantity int, until time.Time) string {
		return "/inventory/reservations/" + c.do(201, "POST", "/inventory/reservations", object{"itemId": item, "quantity": quantity, "reservedFor": "Order", "expiresAt": until.Format(time.RFC3339)})["id"].(string)
	}
	c.do(200, "POST", reserve(3, time.Now().Add(time.Hour))+"/fulfill", nil)
	assert.EqualValues(t, 5, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"])
	reserve(2, time.Now().Add(time.Second))
	assert.EqualValues(t, 3, c.do(200, "GET", "/inventory/items/"+item, nil)["availableQuantity"])
	time.Sleep(1100 * time.Millisecond)
	require.NoError(t, s.api.ExpireReservations(context.Background()))
	assert.EqualValues(t, 5, c.do(200, "GET", "/inventory/items/"+item, nil)["availableQuantity"])
	assert.Len(t, c.list("/inventory/reservations?status=expired"), 1)

	adjustment := c.do(201, "POST", "/inventory/adjustments", object{"itemId": item, "adjustedQuantity": 1, "reason": "Guess"})["id"].(string)
	c.do(200, "POST", "/inventory/adjustments/"+adjustment+"/reject", nil)
	assert.Equal(t, 409, c.send("POST", "/inventory/adjustments/"+adjustment+"/approve", nil).Code)
	assert.Len(t, c.list("/inventory/adjustments?status=rejected"), 1)
	count := "/inventory/cycle-counts/" + c.do(201, "POST", "/inventory/cycle-counts", object{"name": "Count", "warehouseId": warehouse})["id"].(string)
	c.do(200, "GET", count, nil)
	c.do(200, "POST", count+"/cancel", nil)
	assert.Len(t, c.list("/inventory/cycle-counts"), 1)
	assert.Len(t, c.list("/inventory/items?warehouseId="+warehouse), 1)
}

func TestOwnAccount(t *testing.T) {
	c := newSystem(t).admin()
	assert.GreaterOrEqual(t, c.send("POST", "/auth/change-password", object{"currentPassword": "wrong", "newPassword": "Another-Horse2"}).Code, 400)
	assert.Equal(t, 400, c.send("POST", "/auth/change-password", object{"currentPassword": testPassword, "newPassword": "short"}).Code)
	c.do(204, "POST", "/auth/change-password", object{"currentPassword": testPassword, "newPassword": "Another-Horse2"})
	c.do(204, "POST", "/auth/logout", nil)
	role := "/roles/" + c.do(201, "POST", "/roles", object{"name": "Counter", "permissions": []string{"inventory:read"}})["id"].(string)
	assert.Len(t, c.do(200, "PATCH", role, object{"permissions": []string{"inventory:read", "product:read"}})["permissions"], 2)
	c.do(204, "DELETE", role, nil)
}

func TestStripeProblems(t *testing.T) {
	works := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !works {
			w.WriteHeader(500)
			return
		}
		_, _ = w.Write([]byte(`{"id":"cs_1","url":"https://pay.test/cs_1"}`))
	}))
	defer provider.Close()
	c := newSystem(t, func(o *api.Options) { o.Stripe = payments.NewStripe("sk_test", "whsec").WithBaseURL(provider.URL) }).admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	assert.Equal(t, 503, c.send("POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "stripe"}).Code)
	path := "/payments/" + c.list("/payments?status=pending")[0].(object)["id"].(string)
	works = true
	assert.Equal(t, "processing", c.do(200, "POST", path+"/process", nil)["status"])
	assert.Equal(t, 409, c.send("PATCH", "/invoices/"+invoice, object{"status": "cancelled"}).Code, "it was sent")
	assert.Equal(t, 409, c.send("POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"}).Code, "a payment is open")
	assert.Equal(t, "cancelled", c.do(200, "POST", path+"/cancel", nil)["status"])
	c.do(201, "POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"})
	assert.Equal(t, "credited", c.do(200, "GET", "/invoices/"+invoice, nil)["status"])
}

func TestImageDocument(t *testing.T) {
	c := newSystem(t).admin()
	picture := image.NewRGBA(image.Rect(0, 0, 800, 400))
	picture.Set(5, 5, color.Black)
	var body, data bytes.Buffer
	require.NoError(t, png.Encode(&data, picture))
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "photo.png")
	require.NoError(t, err)
	_, _ = part.Write(data.Bytes())
	require.NoError(t, form.Close())
	request := httptest.NewRequest("POST", "/api/v1/documents", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+c.token)
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	require.Equal(t, 201, recorder.Code, recorder.Body)
	var document object
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &document))
	path := "/documents/" + document["id"].(string)
	assert.Equal(t, "image", document["type"])
	require.Eventually(t, func() bool { return c.do(200, "GET", path, nil)["status"] != "processing" }, 30*time.Second, 100*time.Millisecond)
	document = c.do(200, "GET", path, nil)
	assert.Equal(t, "processed", document["status"], document["processingNote"])
	recorder = httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, httptest.NewRequest("GET", document["thumbnailUrl"].(string), nil))
	small, kind, err := image.Decode(recorder.Body)
	require.NoError(t, err)
	assert.Equal(t, "jpeg", kind)
	assert.Equal(t, image.Pt(320, 160), small.Bounds().Size())
	assert.Equal(t, "Front", c.do(200, "PATCH", path, object{"name": "Front"})["name"])
	c.do(200, "GET", path+"/ocr", nil)
	if _, err := exec.LookPath("tesseract"); err != nil {
		assert.Contains(t, document["processingNote"], "not installed")
	}
	c.do(200, "POST", path+"/reprocess", nil)
	require.Eventually(t, func() bool { return c.do(200, "GET", path, nil)["status"] == "processed" }, 30*time.Second, 100*time.Millisecond)
}

func TestSalesReport(t *testing.T) {
	c := newSystem(t).admin()
	client, saw, nails := c.client("Acme"), c.product("SAW", 10, 20), c.product("NAILS", 1, 1)
	c.product("GONE", 5, 0)
	c.do(201, "POST", "/products/categories", object{"name": "Tools", "slug": "tools"})
	c.do(200, "PATCH", "/products/"+saw, object{"category": "tools"})
	c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{
		{"productId": saw, "quantity": 2}, {"productId": nails, "quantity": 5}, {"productName": "Delivery by hand", "quantity": 1, "unitPrice": 7},
	}})
	cancelled := c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": saw, "quantity": 9}}})
	c.do(200, "PATCH", "/orders/"+cancelled["id"].(string), object{"status": "cancelled"})

	sales := c.do(200, "GET", "/analytics/sales?period=month", nil)
	orders := sales["orders"].([]interface{})
	require.Len(t, orders, 14)
	assert.EqualValues(t, 2, orders[13].(object)["created"])
	assert.EqualValues(t, 0, orders[13].(object)["delivered"])
	products := sales["products"].([]interface{})
	require.Len(t, products, 3)
	assert.Equal(t, nails, products[0].(object)["productId"])
	assert.EqualValues(t, 2, products[1].(object)["quantity"], "the cancelled order does not count")
	assert.EqualValues(t, 20, products[1].(object)["amount"])
	assert.Equal(t, "Tools", sales["categories"].([]interface{})[0].(object)["category"])
	assert.Equal(t, object{"available": 1.0, "low": 1.0, "out": 1.0}, sales["stock"])
	assert.Equal(t, 400, c.send("GET", "/analytics/sales?period=century", nil).Code)
}

func TestInvoiceDatesAndTerms(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Acme")
	items := []object{{"description": "Work", "quantity": 1, "unitPrice": 10, "taxRate": 20}}
	invoice := c.do(201, "POST", "/invoices", object{"clientId": client, "items": items, "issueDate": "2026-01-10", "dueDate": "2026-02-01", "terms": "Pay soon"})
	path := "/invoices/" + invoice["id"].(string)
	assert.Contains(t, invoice["issueDate"], "2026-01-10")
	assert.Equal(t, "Pay soon", invoice["terms"])
	moved := c.do(200, "PATCH", path, object{"issueDate": "2026-03-01", "terms": "Pay now"})
	assert.Contains(t, moved["issueDate"], "2026-03-01")
	assert.Equal(t, "Pay now", moved["terms"])
	assert.Greater(t, moved["dueDate"], moved["issueDate"], "an invoice is not due before it is issued")
	assert.Equal(t, 400, c.send("PATCH", path, object{"issueDate": "yesterday"}).Code)
	c.do(200, "PATCH", path, object{"status": "sent"})
	assert.Equal(t, 409, c.send("PATCH", path, object{"issueDate": "2026-01-01"}).Code)
}
