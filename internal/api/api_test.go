package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/ims-erp/system/internal/api"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/events"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/infrastructure/storage"
	"github.com/ims-erp/system/internal/payments"
	"github.com/ims-erp/system/internal/repository"
	"github.com/ims-erp/system/pkg/logger"
)

type object = map[string]interface{}

type noEvents struct{}

func (noEvents) PublishEvent(context.Context, *events.EventEnvelope) error { return nil }

// memory stands in for Redis.
type memory struct {
	mu     sync.Mutex
	values map[string]string
}

func (m *memory) Set(_ context.Context, key string, value interface{}, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch v := value.(type) {
	case string:
		m.values[key] = v
	case []byte:
		m.values[key] = string(v)
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		m.values[key] = string(data)
	}
	return nil
}

func (m *memory) Get(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.values[key], nil
}

func (m *memory) Del(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range keys {
		delete(m.values, key)
	}
	return nil
}

func (m *memory) Allow(_ context.Context, key string, limit int, _ time.Duration) (bool, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values["count:"+key] += "."
	used := len(m.values["count:"+key])
	return used <= limit, max(limit-used, 0), nil
}

type mailbox struct{ links chan string }

func (m mailbox) SendPasswordLink(_ context.Context, _, token string) error {
	m.links <- token
	return nil
}

// system is the whole API on an empty database.
type system struct {
	t       *testing.T
	api     *api.API
	handler http.Handler
	tokens  *auth.JWTService
	users   *auth.UserRepository
	mail    mailbox
	tenant  uuid.UUID
	db      *repository.MongoDB
}

// caller sends requests as one user.
type caller struct {
	*system
	token string
	id    string
}

const testPassword = "Correct-Horse1"

func newSystem(t *testing.T, options ...func(*api.Options)) *system {
	t.Helper()
	uri := os.Getenv("ERP_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("set ERP_TEST_MONGODB_URI to run this test")
	}
	t.Parallel() // every test has its own database
	log, err := logger.New(logger.Config{Level: "error", Format: "console", ServiceName: "test"})
	require.NoError(t, err)
	name := "erp_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	db, err := repository.NewMongoDB(config.MongoDBConfig{URI: uri, Database: name, ServerSelection: 5 * time.Second}, log)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Database().Drop(context.Background())
		_ = db.Close(context.Background())
	})
	cfg := &config.AuthConfig{JWT_SECRET: "test-secret", JWT_ISSUER: "erp-system", AccessTokenExpiry: time.Hour, RefreshTokenExpiry: time.Hour,
		PasswordMinLength: 8, MaxLoginAttempts: 5, LockoutDuration: time.Minute}
	settings := api.Options{Files: storage.NewGridFS(db.Database()), LinkKey: []byte("link-key"), PublicURL: "http://erp.test"}
	for _, option := range options {
		option(&settings)
	}
	s := &system{t: t, tokens: auth.NewJWTService(cfg, log), users: auth.NewUserRepository(db), mail: mailbox{make(chan string, 10)}, tenant: uuid.New(), db: db}
	s.api = api.New(db, noEvents{}, log, settings)
	redis := &memory{values: map[string]string{}}
	s.api.UseAuth(auth.NewAuthService(s.users, auth.NewTokenService(cfg, redis, log), auth.NewSessionService(redis, log, time.Hour), redis, s.api, s.mail, redis, cfg, log))
	require.NoError(t, s.api.EnsureIndexes(context.Background()))

	router := httpapi.NewRouter(s.tokens, log)
	for _, register := range []func(*httpapi.Router){s.api.RegisterAuth, s.api.RegisterClientQueries, s.api.RegisterClientCommands, s.api.RegisterProducts,
		s.api.RegisterInventory, s.api.RegisterWarehouses, s.api.RegisterOrders, s.api.RegisterInvoices, s.api.RegisterSuppliers, s.api.RegisterBills, s.api.RegisterTime, s.api.RegisterPayments, s.api.RegisterDocuments, s.api.RegisterAnalytics} {
		register(router)
	}
	s.handler = router
	return s
}

// as stores a user and returns a caller with their token.
func (s *system) as(tenant uuid.UUID, role string, permissions ...string) *caller {
	s.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	require.NoError(s.t, err)
	id := uuid.New()
	user := &domain.User{ID: id, TenantID: tenant, Email: role + "-" + id.String()[:8] + "@example.com", FirstName: "Test", LastName: role, Role: role, TenantRole: role,
		Status: domain.UserStatusActive, PasswordHash: string(hash), Permissions: permissions, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(s.t, s.users.Create(context.Background(), user))
	token, _, err := s.tokens.GenerateAccessToken(user)
	require.NoError(s.t, err)
	return &caller{s, token, id.String()}
}

// admin returns an administrator of a company that can issue invoices.
func (s *system) admin() *caller {
	s.t.Helper()
	c := s.as(s.tenant, "admin", "*")
	c.do(200, "PUT", "/invoices/company", testCompany())
	return c
}

func testCompany() object {
	return object{"name": "Продавач ООД", "vatNumber": "BG 123456789", "registrationNumber": "123456789", "email": "office@example.com", "iban": "BG80 BNBG 9661 1020 3456 78", "bic": "BNBGBGSD",
		"address": object{"street": "1 Vitosha Blvd", "city": "Sofia", "postalCode": "1000", "country": "Bulgaria"}}
}

func (c *caller) send(method, path string, body interface{}) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader io.Reader = http.NoBody
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(c.t, err)
		reader = bytes.NewReader(data)
	}
	request := httptest.NewRequest(method, "/api/v1"+path, reader)
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	return recorder
}

// do sends a request, checks the status and returns the JSON object.
func (c *caller) do(status int, method, path string, body interface{}) object {
	c.t.Helper()
	recorder := c.send(method, path, body)
	require.Equal(c.t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body)
	if recorder.Body.Len() == 0 || recorder.Body.Bytes()[0] != '{' {
		return nil
	}
	var result object
	require.NoError(c.t, json.Unmarshal(recorder.Body.Bytes(), &result))
	return result
}

func (c *caller) list(path string) []interface{} {
	c.t.Helper()
	recorder := c.send("GET", path, nil)
	require.Equal(c.t, 200, recorder.Code, "%s: %s", path, recorder.Body)
	var result interface{}
	require.NoError(c.t, json.Unmarshal(recorder.Body.Bytes(), &result))
	if page, ok := result.(object); ok {
		return page["data"].([]interface{})
	}
	return result.([]interface{})
}

func (c *caller) client(name string) string {
	c.t.Helper()
	return c.do(201, "POST", "/clients", object{"name": name, "email": strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com",
		"billingAddress": object{"street": "5 Main St", "city": "Plovdiv", "postalCode": "4000", "country": "BG"}})["id"].(string)
}

func (c *caller) product(sku string, price float64, stock int) string {
	c.t.Helper()
	return c.do(201, "POST", "/products", object{"sku": sku, "name": "Product " + sku, "price": price, "cost": price / 2, "stockQuantity": stock, "lowStockThreshold": 2, "status": "active", "trackStock": true})["id"].(string)
}

func (c *caller) sentInvoice(client string, price float64) string {
	c.t.Helper()
	id := c.do(201, "POST", "/invoices", object{"clientId": client, "items": []object{{"description": "Work", "quantity": 1, "unitPrice": price, "vatCategory": "Z"}}})["id"].(string)
	c.do(200, "PATCH", "/invoices/"+id, object{"status": "sent"})
	return id
}

func TestAccessRules(t *testing.T) {
	s := newSystem(t)
	admin := s.admin()
	client := admin.client("Acme")

	assert.Equal(t, 401, (&caller{system: s}).send("GET", "/clients", nil).Code, "no token")
	assert.Equal(t, 401, (&caller{system: s, token: "wrong"}).send("GET", "/clients", nil).Code, "bad token")
	viewer := s.as(s.tenant, "viewer", "*:read")
	assert.Equal(t, 200, viewer.send("GET", "/clients", nil).Code)
	assert.Equal(t, 403, viewer.send("POST", "/clients", object{"name": "X"}).Code)
	other := s.as(uuid.New(), "admin", "*")
	assert.Equal(t, 404, other.send("GET", "/clients/"+client, nil).Code, "another tenant")
	assert.Equal(t, 404, other.send("PATCH", "/clients/"+client, object{"name": "Taken"}).Code)
	assert.Equal(t, 404, other.send("DELETE", "/clients/"+client, nil).Code)
	assert.Empty(t, other.list("/clients"))
	assert.Equal(t, 400, admin.send("GET", "/clients/not-an-id", nil).Code)
}

func TestClients(t *testing.T) {
	c := newSystem(t).admin()
	id := c.client("Acme")
	assert.Equal(t, 400, c.send("POST", "/clients", object{"name": ""}).Code)
	assert.Equal(t, "Acme Ltd", c.do(200, "PATCH", "/clients/"+id, object{"name": "Acme Ltd"})["name"])
	assert.Len(t, c.list("/clients?search=acme"), 1)
	assert.Empty(t, c.list("/clients?search=.*x"), "search text is not a pattern")

	c.do(200, "POST", "/clients/"+id+"/credit-limit", object{"limit": 100, "reason": "New contract"})
	c.sentInvoice(id, 60)
	credit := c.do(200, "GET", "/clients/"+id+"/credit-status", nil)
	assert.EqualValues(t, 100, credit["creditLimit"])
	order := object{"clientId": id, "items": []object{{"productName": "Service", "quantity": 1, "unitPrice": 50}}}
	assert.Equal(t, 409, c.send("POST", "/orders", order).Code, "over the credit limit")
	assert.NotEmpty(t, c.list("/clients/"+id+"/credit-history"))

	second := c.client("Second")
	c.do(200, "POST", "/clients/merge", object{"targetId": id, "sourceIds": []string{second}})
	assert.Len(t, c.list("/clients"), 1)
	imported := c.do(200, "POST", "/clients/import", object{"clients": []object{{"name": "New", "email": "new@example.com"}, {"name": "", "email": "bad"}}})
	assert.EqualValues(t, 1, imported["created"])
	assert.Len(t, imported["errors"], 1)
	assert.Equal(t, 409, c.send("DELETE", "/clients/"+id, nil).Code, "it has an invoice")
}

func TestOrderLifecycle(t *testing.T) {
	c := newSystem(t).admin()
	client, product := c.client("Acme"), c.product("A1", 10, 5)
	order := c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 3}}})
	path := "/orders/" + order["id"].(string)
	assert.EqualValues(t, 30, order["total"])
	assert.Equal(t, "pending", order["status"])
	assert.Equal(t, 409, c.send("PATCH", path, object{"status": "shipped"}).Code, "steps cannot be skipped")

	c.do(200, "PATCH", path, object{"status": "confirmed"})
	stock := c.do(200, "GET", "/products/"+product, nil)
	assert.EqualValues(t, 5, stock["stockQuantity"])
	assert.EqualValues(t, 2, stock["availableQuantity"])

	tooMany := c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 3}}})
	assert.Equal(t, 409, c.send("PATCH", "/orders/"+tooMany["id"].(string), object{"status": "confirmed"}).Code)

	c.do(200, "PATCH", path, object{"status": "processing"})
	shipped := c.do(200, "PATCH", path, object{"status": "shipped", "trackingNumber": "TRACK-1"})
	assert.Equal(t, "TRACK-1", shipped["trackingNumber"])
	c.do(200, "PATCH", path, object{"status": "shipped"}) // repeating it takes no more stock
	stock = c.do(200, "GET", "/products/"+product, nil)
	assert.EqualValues(t, 2, stock["stockQuantity"])
	assert.EqualValues(t, 2, stock["availableQuantity"])
	assert.Equal(t, 409, c.send("PATCH", path, object{"status": "cancelled"}).Code)
	c.do(200, "PATCH", path, object{"status": "delivered"})

	invoice := c.do(201, "POST", path+"/invoice", nil)
	assert.EqualValues(t, 30, invoice["total"])
	assert.Equal(t, 409, c.send("POST", path+"/invoice", nil).Code)
	summary := c.do(200, "GET", "/orders/report/summary", nil)
	assert.EqualValues(t, 1, summary["delivered"])
	assert.EqualValues(t, 2, summary["total"])
}

func TestCancelledOrderReleasesStock(t *testing.T) {
	c := newSystem(t).admin()
	client, product := c.client("Acme"), c.product("A1", 10, 5)
	order := c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 5}}})
	path := "/orders/" + order["id"].(string)
	c.do(200, "PATCH", path, object{"status": "confirmed"})
	assert.Equal(t, 409, c.send("DELETE", path, nil).Code)
	c.do(200, "PATCH", path, object{"status": "cancelled"})
	assert.EqualValues(t, 5, c.do(200, "GET", "/products/"+product, nil)["availableQuantity"])
	c.do(204, "DELETE", path, nil)
}

func TestConcurrentOrdersDoNotOversell(t *testing.T) {
	c := newSystem(t).admin()
	client, product := c.client("Acme"), c.product("A1", 10, 5)
	paths := make([]string, 10)
	for i := range paths {
		paths[i] = "/orders/" + c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 1}}})["id"].(string)
	}
	codes := make(chan int, len(paths))
	for _, path := range paths {
		go func() { codes <- c.send("PATCH", path, object{"status": "confirmed"}).Code }()
	}
	confirmed := 0
	for range paths {
		if <-codes == 200 {
			confirmed++
		}
	}
	available := c.do(200, "GET", "/products/"+product, nil)["availableQuantity"].(float64)
	assert.LessOrEqual(t, confirmed, 5)
	assert.EqualValues(t, 5-confirmed, available)
}

func TestInvoicesAndPayments(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Акме")
	invoice := c.do(201, "POST", "/invoices", object{"clientId": client, "items": []object{{"description": "Работа", "quantity": 2, "unitPrice": 50, "discount": 10, "taxRate": 20}}})
	id := invoice["id"].(string)
	assert.EqualValues(t, 108, invoice["total"])
	assert.Equal(t, "DRAFT-00001", invoice["invoiceNumber"])
	payment := object{"invoiceId": id, "amount": 40, "method": "cash"}
	assert.Equal(t, 409, c.send("POST", "/payments", payment).Code, "a draft cannot be paid")
	assert.Regexp(t, `^INV-\d{4}-00001$`, c.do(200, "PATCH", "/invoices/"+id, object{"status": "sent"})["invoiceNumber"])
	assert.Equal(t, 409, c.send("PATCH", "/invoices/"+id, object{"items": []object{{"description": "X", "quantity": 1, "unitPrice": 1}}}).Code)
	assert.Equal(t, 409, c.send("DELETE", "/invoices/"+id, nil).Code)

	paid := c.do(201, "POST", "/payments", payment)
	assert.Equal(t, "completed", paid["status"])
	assert.EqualValues(t, 68, c.do(200, "GET", "/invoices/"+id, nil)["amountDue"])
	assert.Equal(t, 400, c.send("POST", "/payments", object{"invoiceId": id, "amount": 69, "method": "cash"}).Code, "more than is due")
	assert.Equal(t, 503, c.send("POST", "/payments", object{"invoiceId": id, "amount": 1, "method": "stripe"}).Code, "not set up")
	assert.Equal(t, 400, c.send("POST", "/payments", object{"invoiceId": id, "amount": 1, "method": "paypal"}).Code)
	assert.Equal(t, "paid", c.do(200, "POST", "/invoices/"+id+"/pay", object{})["status"])
	assert.Equal(t, 409, c.send("PATCH", "/invoices/"+id, object{"status": "cancelled"}).Code)

	refund := "/payments/" + paid["id"].(string) + "/refund"
	assert.Equal(t, 400, c.send("POST", refund, object{"amount": 41, "reason": "Too much"}).Code)
	c.do(200, "POST", refund, object{"amount": 15, "reason": "Damaged"})
	assert.Equal(t, 400, c.send("POST", refund, object{"amount": 26, "reason": "Too much"}).Code)
	after := c.do(200, "GET", "/invoices/"+id, nil)
	assert.Equal(t, "sent", after["status"])
	assert.EqualValues(t, 15, after["amountDue"])
	assert.Len(t, c.list("/payments/invoice/"+id), 2)
	assert.EqualValues(t, 93, c.do(200, "GET", "/payments/stats", nil)["totalAmountCollected"])
	assert.EqualValues(t, 1, c.do(200, "GET", "/invoices/stats", nil)["sent"])

	pdf := c.send("GET", "/invoices/"+id+"/pdf", nil)
	assert.Equal(t, 200, pdf.Code)
	assert.True(t, bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF-")))
	if out := os.Getenv("ERP_TEST_PDF"); out != "" {
		require.NoError(t, os.WriteFile(out, pdf.Body.Bytes(), 0o600))
	}
}

func TestConcurrentPaymentsDoNotOverpay(t *testing.T) {
	c := newSystem(t).admin()
	id := c.sentInvoice(c.client("Acme"), 100)
	codes := make(chan int, 6)
	for range 6 {
		go func() {
			codes <- c.send("POST", "/payments", object{"invoiceId": id, "amount": 60, "method": "cash"}).Code
		}()
	}
	accepted := 0
	for range 6 {
		if <-codes == 201 {
			accepted++
		}
	}
	paid := c.do(200, "GET", "/invoices/"+id, nil)["amountPaid"].(float64)
	assert.LessOrEqual(t, accepted, 1)
	assert.EqualValues(t, 60*accepted, paid)
}

func TestStripePayment(t *testing.T) {
	var refunds, sessions int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch r.URL.Path {
		case "/v1/checkout/sessions":
			sessions++
			assert.Equal(t, "10000", r.Form.Get("line_items[0][price_data][unit_amount]"))
			fmt.Fprint(w, `{"id":"cs_1","url":"https://pay.test/cs_1"}`)
		case "/v1/refunds":
			refunds++
			assert.Equal(t, "pi_1", r.Form.Get("payment_intent"))
			fmt.Fprint(w, `{"id":"re_1"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer provider.Close()
	s := newSystem(t, func(o *api.Options) { o.Stripe = payments.NewStripe("sk_test", "whsec").WithBaseURL(provider.URL) })
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	payment := c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "stripe"})
	assert.Equal(t, "processing", payment["status"])
	assert.Equal(t, "https://pay.test/cs_1", payment["checkoutUrl"])
	assert.Equal(t, "sent", c.do(200, "GET", "/invoices/"+invoice, nil)["status"], "not paid before Stripe says so")

	event := fmt.Sprintf(`{"type":"checkout.session.completed","data":{"object":{"id":"cs_1","payment_status":"paid","payment_intent":"pi_1","metadata":{"payment_id":%q,"tenant_id":%q}}}}`, payment["id"], s.tenant)
	webhook := func(signature string) int {
		request := httptest.NewRequest("POST", "/api/v1/payments/webhooks/stripe", strings.NewReader(event))
		request.Header.Set("Stripe-Signature", signature)
		recorder := httptest.NewRecorder()
		s.handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	assert.Equal(t, 400, webhook("t=1,v1=00"))
	assert.Equal(t, 400, webhook(payments.Sign("wrong", []byte(event), time.Now())))
	assert.Equal(t, 400, webhook(payments.Sign("whsec", []byte(event), time.Now().Add(-time.Hour))), "too old")
	assert.Equal(t, 200, webhook(payments.Sign("whsec", []byte(event), time.Now())))
	assert.Equal(t, 200, webhook(payments.Sign("whsec", []byte(event), time.Now())), "repeated")
	paid := c.do(200, "GET", "/invoices/"+invoice, nil)
	assert.Equal(t, "paid", paid["status"])
	assert.EqualValues(t, 100, paid["amountPaid"])
	c.do(200, "POST", "/payments/"+payment["id"].(string)+"/refund", object{"amount": 100, "reason": "Returned"})
	assert.Equal(t, 1, refunds)
	assert.Equal(t, 1, sessions)
	assert.Equal(t, "refunded", c.do(200, "GET", "/invoices/"+invoice, nil)["status"])
}

func TestWarehouseStock(t *testing.T) {
	c := newSystem(t).admin()
	product := c.product("A1", 10, 0)
	warehouse := func(code string) string {
		return c.do(201, "POST", "/warehouses", object{"name": "Warehouse " + code, "code": code, "type": "main", "capacity": 1000})["id"].(string)
	}
	first, second := warehouse("W1"), warehouse("W2")
	assert.Equal(t, 409, c.send("POST", "/warehouses", object{"name": "Copy", "code": "W1", "type": "main"}).Code)
	location := c.do(201, "POST", "/warehouses/"+first+"/locations", object{"code": "A-1", "name": "Shelf", "type": "bin", "zone": "A", "capacity": 500})["id"].(string)
	operate := func(kind string, quantity int, extra object) object {
		body := object{"type": kind, "items": []object{{"productId": product, "expectedQty": quantity}}}
		if kind == "receipt" {
			body["items"].([]object)[0]["locationId"] = location
		}
		for key, value := range extra {
			body[key] = value
		}
		operation := c.do(201, "POST", "/warehouses/"+first+"/operations", body)
		path := "/warehouses/" + first + "/operations/" + operation["id"].(string)
		c.do(200, "POST", path+"/start", nil)
		return c.do(200, "POST", path+"/complete", object{})
	}
	operate("receipt", 20, nil)
	operate("transfer", 5, object{"toWarehouseId": second})
	items := c.list("/inventory/items/product/" + product)
	quantities := map[string]float64{}
	var item string
	for _, one := range items {
		o := one.(object)
		quantities[o["warehouseId"].(string)] += o["quantity"].(float64)
		if o["warehouseId"] == first {
			item = o["id"].(string)
		}
	}
	assert.Equal(t, map[string]float64{first: 15, second: 5}, quantities)
	assert.EqualValues(t, 20, c.do(200, "GET", "/products/"+product, nil)["stockQuantity"])

	assert.Len(t, c.list("/inventory/items?status=available"), 2)
	assert.Empty(t, c.list("/inventory/items?status=out_of_stock"))
	assert.Equal(t, 400, c.send("GET", "/inventory/items?status=lost", nil).Code)

	reservation := c.do(201, "POST", "/inventory/reservations", object{"itemId": item, "quantity": 4, "reservedFor": "Trade fair"})
	assert.EqualValues(t, 11, c.do(200, "GET", "/inventory/items/"+item, nil)["availableQuantity"])
	c.do(200, "POST", "/inventory/reservations/"+reservation["id"].(string)+"/release", nil)
	assert.Equal(t, 409, c.send("POST", "/inventory/reservations/"+reservation["id"].(string)+"/release", nil).Code)
	assert.Equal(t, 409, c.send("POST", "/inventory/reservations", object{"itemId": item, "quantity": 16, "reservedFor": "Too much"}).Code)

	adjustment := c.do(201, "POST", "/inventory/adjustments", object{"itemId": item, "adjustedQuantity": 12, "reason": "Damaged"})
	assert.EqualValues(t, 15, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"], "not before approval")
	c.do(200, "POST", "/inventory/adjustments/"+adjustment["id"].(string)+"/approve", nil)
	assert.EqualValues(t, 12, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"])

	count := c.do(201, "POST", "/inventory/cycle-counts", object{"name": "Year end", "warehouseId": first, "varianceThreshold": 5})
	path := "/inventory/cycle-counts/" + count["id"].(string)
	started := c.do(200, "POST", path+"/start", nil)
	line := started["items"].([]interface{})[0].(object)["id"]
	c.do(200, "POST", path+"/record", object{"itemId": line, "quantity": 10})
	c.do(200, "POST", path+"/complete", nil)
	assert.EqualValues(t, 10, c.do(200, "GET", "/inventory/items/"+item, nil)["quantity"])
	assert.NotEmpty(t, c.list("/inventory/transactions"))
	c.do(200, "GET", "/inventory/stats", nil)
	assert.Equal(t, 409, c.send("DELETE", "/warehouses/"+first, nil).Code, "it holds stock")
}

func TestProducts(t *testing.T) {
	c := newSystem(t).admin()
	id := c.product("A1", 100, 1)
	assert.Equal(t, 409, c.send("POST", "/products", object{"sku": "A1", "name": "Copy", "price": 1}).Code)
	assert.Equal(t, 400, c.send("POST", "/products", object{"sku": "A2", "name": "Bad", "price": -1}).Code)
	assert.Len(t, c.list("/inventory/items/low-stock"), 1)
	variant := c.do(201, "POST", "/products/"+id+"/variants", object{"sku": "A1-RED", "name": "Red", "price": 110, "attributes": object{"color": "red"}})
	assert.Equal(t, id, variant["variantOf"])
	assert.Len(t, c.list("/products/"+id+"/variants"), 1)
	c.do(200, "POST", "/products/"+id+"/pricing/tiers", object{"name": "Bulk", "minQuantity": 10, "price": 80})
	order := c.do(201, "POST", "/orders", object{"clientId": c.client("Acme"), "items": []object{{"productId": id, "quantity": 10}}})
	assert.EqualValues(t, 800, order["total"], "the tier price is used")
	category := c.do(201, "POST", "/products/categories", object{"name": "Tools"})
	assert.Equal(t, "tools", category["slug"])
	assert.EqualValues(t, 2, c.do(200, "GET", "/products/stats", nil)["total"])
}

func TestDocuments(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	upload := func(name string, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", name)
		require.NoError(t, err)
		_, _ = part.Write(data)
		require.NoError(t, form.WriteField("tags", "a, b"))
		require.NoError(t, form.Close())
		request := httptest.NewRequest("POST", "/api/v1/documents", &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		request.Header.Set("Authorization", "Bearer "+c.token)
		recorder := httptest.NewRecorder()
		s.handler.ServeHTTP(recorder, request)
		return recorder
	}
	assert.Equal(t, 400, upload("page.txt", []byte("<html><script>alert(1)</script></html>")).Code, "HTML is refused whatever its name")
	response := upload("notes.txt", []byte("delivery terms for spring"))
	require.Equal(t, 201, response.Code, response.Body)
	var document object
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &document))
	id := document["id"].(string)
	require.Eventually(t, func() bool { return c.do(200, "GET", "/documents/"+id, nil)["status"] == "processed" }, 10*time.Second, 50*time.Millisecond)
	assert.Len(t, c.list("/documents/search?q=terms"), 1)

	link := c.do(200, "GET", "/documents/"+id+"/url", nil)["url"].(string)
	open := func(link string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		s.handler.ServeHTTP(recorder, httptest.NewRequest("GET", link, nil))
		return recorder
	}
	content := open(link)
	assert.Equal(t, "delivery terms for spring", content.Body.String())
	assert.Contains(t, content.Header().Get("Content-Disposition"), "attachment")
	assert.Equal(t, 403, open(strings.Replace(link, id, uuid.NewString(), 1)).Code)
	assert.Equal(t, 403, open(strings.Replace(link, "expires=1", "expires=2", 1)).Code)
	c.do(204, "DELETE", "/documents/"+id, nil)
	assert.Equal(t, 404, open(link).Code)
}

func TestSignInAndUsers(t *testing.T) {
	s := newSystem(t)
	admin := s.admin()
	guest := &caller{system: s}
	login := "/auth/login?tenantId=" + s.tenant.String()

	created := admin.do(201, "POST", "/users", object{"name": "Ana Bell", "email": "ana@example.com", "role": "manager", "password": testPassword})
	session := guest.do(200, "POST", login, object{"email": "ANA@example.com", "password": testPassword})
	tokens := session["tokens"].(object)
	ana := &caller{s, tokens["accessToken"].(string), created["id"].(string)}
	assert.Equal(t, "ana@example.com", ana.do(200, "GET", "/auth/me", nil)["email"])
	assert.NotContains(t, admin.send("GET", "/users/"+ana.id, nil).Body.String(), "$2a$", "no password hash")
	assert.Equal(t, 401, guest.send("POST", login, object{"email": "ana@example.com", "password": "wrong"}).Code)
	assert.Equal(t, 401, (&caller{system: s, token: tokens["refreshToken"].(string)}).send("GET", "/auth/me", nil).Code, "a refresh token is not an access token")
	guest.do(200, "POST", "/auth/refresh", object{"refreshToken": tokens["refreshToken"]})

	invited := admin.do(201, "POST", "/users", object{"name": "Bo", "email": "bo@example.com", "role": "viewer"})
	token := strings.TrimPrefix(invited["inviteUrl"].(string), "http://erp.test/reset-password?token=")
	assert.Equal(t, 401, guest.send("POST", login, object{"email": "bo@example.com", "password": "" + testPassword}).Code)
	guest.do(204, "POST", "/auth/reset-password", object{"token": token, "password": testPassword})
	assert.NotEqual(t, 204, guest.send("POST", "/auth/reset-password", object{"token": token, "password": testPassword}).Code, "a link works once")
	guest.do(200, "POST", login, object{"email": "bo@example.com", "password": testPassword})

	assert.Equal(t, 409, admin.send("PATCH", "/users/"+admin.id, object{"role": "viewer"}).Code, "the last administrator stays")
	assert.Equal(t, 409, admin.send("DELETE", "/users/"+admin.id, nil).Code)
	clerk := s.as(s.tenant, "clerk", "user:read", "user:write", "client:read")
	assert.Equal(t, 403, clerk.send("POST", "/users", object{"name": "Eve", "email": "eve@example.com", "role": "admin", "password": testPassword}).Code)
	assert.Equal(t, 403, clerk.send("PATCH", "/users/"+clerk.id, object{"role": "admin"}).Code)
	assert.Equal(t, 403, clerk.send("PATCH", "/users/"+admin.id, object{"status": "inactive"}).Code)
	assert.Equal(t, 403, clerk.send("POST", "/roles", object{"name": "Boss", "permissions": []string{"payment:delete"}}).Code)

	role := admin.do(201, "POST", "/roles", object{"name": "Counter", "permissions": []string{"inventory:read", "inventory:write"}})
	assert.Equal(t, 400, admin.send("POST", "/roles", object{"name": "Odd", "permissions": []string{"moon:read"}}).Code)
	admin.do(200, "PATCH", "/users/"+ana.id, object{"role": "Counter"})
	assert.Equal(t, 409, admin.send("DELETE", "/roles/"+role["id"].(string), nil).Code, "still in use")
	assert.Equal(t, 409, admin.send("DELETE", "/roles/admin", nil).Code)
}

func TestForgottenPassword(t *testing.T) {
	s := newSystem(t)
	admin, guest := s.admin(), &caller{system: s}
	admin.do(201, "POST", "/users", object{"name": "Ana", "email": "ana@example.com", "role": "viewer", "password": testPassword})
	path := "/auth/forgot-password?tenantId=" + s.tenant.String()
	known := guest.send("POST", path, object{"email": "ana@example.com"})
	unknown := guest.send("POST", path, object{"email": "nobody@example.com"})
	assert.Equal(t, known.Body.String(), unknown.Body.String())
	select {
	case token := <-s.mail.links:
		guest.do(204, "POST", "/auth/reset-password", object{"token": token, "password": "Another-Horse2"})
	case <-time.After(5 * time.Second):
		t.Fatal("no mail was sent")
	}
	guest.do(200, "POST", "/auth/login?tenantId="+s.tenant.String(), object{"email": "ana@example.com", "password": "Another-Horse2"})
}

func TestReports(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	client := c.client("Acme")
	product := c.product("LOW", 10, 1)
	invoice := c.sentInvoice(client, 200)
	c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 150, "method": "cash"})
	c.do(201, "POST", "/orders", object{"clientId": client, "items": []object{{"productId": product, "quantity": 1}}})

	dashboard := c.do(200, "GET", "/analytics/dashboard", nil)
	assert.EqualValues(t, 150, dashboard["revenueToday"])
	assert.EqualValues(t, 150, dashboard["revenueThisMonth"])
	assert.EqualValues(t, 1, dashboard["pendingOrders"])
	assert.EqualValues(t, 1, dashboard["lowStockItems"])
	assert.EqualValues(t, 1, dashboard["totalClients"])
	for period, points := range map[string]int{"daily": 30, "weekly": 12, "monthly": 12} {
		series := c.do(200, "GET", "/analytics/revenue?period="+period, nil)
		current := series["current"].([]interface{})
		require.Len(t, current, points, period)
		assert.Len(t, series["previous"], points, period)
		assert.EqualValues(t, 150, current[points-1].(object)["value"], period)
	}
	assert.EqualValues(t, 50, c.do(200, "GET", "/analytics/invoice-aging", nil)["current"])
	assert.Equal(t, "Acme", c.list("/analytics/top-clients")[0].(object)["clientName"])
	assert.EqualValues(t, 100, c.list("/analytics/payment-methods")[0].(object)["percentage"])
	c.do(200, "GET", "/analytics/order-fulfillment", nil)
	c.do(200, "GET", "/analytics/inventory-turnover", nil)
	assert.NotEmpty(t, c.list("/activity"))
	assert.Len(t, c.list("/search?q=acme"), 3, "the client, the invoice and the order")

	unread := func() (count int) {
		for _, one := range c.list("/notifications") {
			if one.(object)["read"] == false {
				count++
			}
		}
		return count
	}
	assert.Equal(t, 2, unread())
	c.do(204, "POST", "/notifications/read", object{})
	assert.Zero(t, unread())
	nobody := s.as(s.tenant, "nobody")
	assert.Empty(t, nobody.list("/search?q=acme"), "search respects permissions")
	assert.Empty(t, nobody.list("/notifications"))
}
