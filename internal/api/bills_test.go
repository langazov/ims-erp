package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/ims-erp/system/internal/api"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/pkg/webhook"
)

const (
	sellerAddress = "9926:BG123456789"
	buyerAddress  = "9930:DE123456789"
	firstIBAN     = "BG80BNBG96611020345678"
	otherIBAN     = "DE89370400440532013000"
)

func (c *caller) importXML(data []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "bill.xml")
	require.NoError(c.t, err)
	_, _ = part.Write(data)
	require.NoError(c.t, form.Close())
	request := httptest.NewRequest("POST", "/api/v1/bills/import", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+c.token)
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	return recorder
}

// german makes the tenant of a caller the buyer of the documents of eInvoice.
func (s *system) german() *caller {
	c := s.as(uuid.New(), "admin", "*")
	c.do(200, "PUT", "/invoices/company", object{"name": "Käufer GmbH", "vatNumber": "DE123456789", "electronicAddress": buyerAddress,
		"address": object{"street": "1 Weg", "city": "Bonn", "country": "DE"}})
	return c
}

// eInvoice issues an invoice to the German company and returns its path and XML.
func (c *caller) eInvoice() (string, []byte) {
	c.t.Helper()
	company := testCompany()
	company["electronicAddress"] = sellerAddress
	c.do(200, "PUT", "/invoices/company", company)
	client := c.do(201, "POST", "/clients", object{"name": "Käufer GmbH", "email": uuid.NewString() + "@example.com", "vatNumber": "DE123456789", "electronicAddress": buyerAddress,
		"billingAddress": object{"street": "1 Weg", "city": "Bonn", "country": "DE"}})["id"]
	invoice := "/invoices/" + c.do(201, "POST", "/invoices", object{"clientId": client, "buyerReference": "REF-1",
		"items": []object{{"description": "Work", "quantity": 2, "unitPrice": 50, "taxRate": 20}}})["id"].(string)
	c.do(200, "PATCH", invoice, object{"status": "sent"})
	return invoice, c.send("GET", invoice+"/xml", nil).Body.Bytes()
}

func TestImportedBill(t *testing.T) {
	s := newSystem(t)
	_, xml := s.admin().eInvoice()
	c := s.german()

	recorder := c.importXML(xml)
	require.Equal(t, 201, recorder.Code, recorder.Body)
	var bill object
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &bill))
	path := "/bills/" + bill["id"].(string)
	assert.EqualValues(t, 120, bill["total"])
	assert.Equal(t, "upload", bill["source"])
	require.Len(t, bill["warnings"], 1, "the bank account is not known yet")
	assert.Equal(t, 409, c.importXML(xml).Code, "twice")
	assert.Equal(t, 409, c.importXML(append(xml, '\n')).Code, "the same number in another file")
	assert.Equal(t, 400, c.importXML([]byte("%PDF-1.7")).Code)
	assert.Equal(t, xml, c.send("GET", path+"/xml", nil).Body.Bytes(), "the original is kept")
	assert.Equal(t, 409, c.send("PATCH", path, object{"notes": "x"}).Code, "an e-invoice cannot be edited")
	assert.Equal(t, 409, c.send("DELETE", path, nil).Code)

	suppliers := c.list("/suppliers")
	require.Len(t, suppliers, 1)
	assert.Equal(t, "", suppliers[0].(object)["iban"])
	period := time.Now().UTC().Format("2006-01")
	assert.Equal(t, 409, c.send("POST", path+"/pay", object{}).Code, "not approved")
	assert.Equal(t, 409, c.send("POST", path+"/approve", object{"vatPeriod": period}).Code, "warnings not confirmed")
	assert.Equal(t, 400, c.send("POST", path+"/approve", object{"vatPeriod": "2020-01", "confirm": true}).Code)
	approved := c.do(200, "POST", path+"/approve", object{"vatPeriod": period, "confirm": true})
	assert.Equal(t, "approved", approved["status"])
	assert.Equal(t, firstIBAN, c.list("/suppliers")[0].(object)["iban"], "it was confirmed")

	ledger := c.do(200, "GET", "/bills/vat-ledger?period="+period, nil)
	assert.EqualValues(t, 20, ledger["total"].(object)["fullVat"])
	assert.Len(t, ledger["entries"], 1)
	assert.Equal(t, 400, c.send("GET", "/bills/vat-ledger?period=x", nil).Code)
	stats := c.do(200, "GET", "/bills/stats", nil)
	assert.EqualValues(t, 120, stats["toPay"].(object)["EUR"])

	assert.Equal(t, 400, c.send("POST", path+"/pay", object{"paidAt": "2999-01-01"}).Code)
	assert.Equal(t, "paid", c.do(200, "POST", path+"/pay", object{"note": "bank"})["status"])
	assert.Equal(t, 409, c.send("POST", path+"/reject", object{"reason": "x"}).Code)
	c.do(200, "POST", path+"/reopen", nil)
	assert.Equal(t, 400, c.send("POST", path+"/reject", object{}).Code, "no reason")
	c.do(200, "POST", path+"/reject", object{"reason": "wrong"})
	assert.Empty(t, c.do(200, "GET", "/bills/vat-ledger?period="+period, nil)["entries"])
	assert.Len(t, c.list("/bills?status=rejected&search=INV"), 1)
	assert.Equal(t, 409, c.send("DELETE", "/suppliers/"+suppliers[0].(object)["id"].(string), nil).Code, "it has a bill")

	wrong := s.as(uuid.New(), "admin", "*")
	wrong.do(200, "PUT", "/invoices/company", testCompany())
	assert.Contains(t, wrong.importXML(xml).Body.String(), "not to your company")
	assert.Equal(t, 404, wrong.send("GET", path, nil).Code, "another tenant")
}

func TestManualBill(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	supplier := c.do(201, "POST", "/suppliers", object{"name": "Farm", "vatNumber": "BG 987654321", "iban": firstIBAN})["id"].(string)
	assert.Equal(t, 409, c.send("POST", "/suppliers", object{"name": "Farm again", "vatNumber": "BG987654321"}).Code)
	assert.Equal(t, 400, c.send("POST", "/suppliers", object{"name": ""}).Code)
	input := func(number string) object {
		return object{"supplierId": supplier, "number": number, "issueDate": "2026-03-10", "dueDate": "2026-04-10", "currency": "eur",
			"vatBreakdown": []object{{"rate": 20, "taxable": 100, "tax": 20}, {"rate": 0, "category": "E", "taxable": 5, "tax": 0}}}
	}
	bill := c.do(201, "POST", "/bills", input("77"))
	path := "/bills/" + bill["id"].(string)
	assert.EqualValues(t, 125, bill["total"])
	assert.Equal(t, firstIBAN, bill["iban"])
	assert.Empty(t, bill["warnings"])
	assert.Equal(t, true, bill["overdue"])
	assert.Equal(t, 409, c.send("POST", "/bills", input(" 77 ")).Code, "twice")
	second := "/bills/" + c.do(201, "POST", "/bills", input("78"))["id"].(string)
	assert.Equal(t, 409, c.send("PATCH", second, object{"number": "77"}).Code)
	for name, change := range map[string]object{
		"rate and category": {"vatBreakdown": []object{{"rate": 0, "category": "S", "taxable": 1}}},
		"no reason":         {"vatBreakdown": []object{{"rate": 0, "taxable": 1}}},
		"negative":          {"vatBreakdown": []object{{"rate": 20, "taxable": -1}}},
		"no amounts":        {"vatBreakdown": []object{}},
		"due date":          {"dueDate": "2026-01-01"},
		"date":              {"issueDate": "x"},
		"currency":          {"currency": "euro"},
		"number":            {"number": " "},
		"iban":              {"iban": "BG00"},
		"type":              {"type": "other"},
	} {
		assert.Equal(t, 400, c.send("PATCH", second, change).Code, name)
	}
	huge := httptest.NewRequest("POST", "/api/v1/bills", strings.NewReader(`{"supplierId":"`+supplier+`","number":"9","issueDate":"2026-03-10","currency":"EUR","vatBreakdown":[{"rate":20,"taxable":1e999999999,"tax":1}]}`))
	huge.Header.Set("Authorization", "Bearer "+c.token)
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, huge)
	assert.Equal(t, 400, recorder.Code)

	odd := c.do(200, "PATCH", second, object{"iban": otherIBAN, "vatBreakdown": []object{{"rate": 20, "taxable": 100, "tax": 10}}})
	assert.Len(t, odd["warnings"], 2, "wrong VAT and another account")
	c.do(200, "POST", path+"/approve", object{"vatPeriod": "2026-03", "vatCredit": "partial"})
	assert.Equal(t, 409, c.send("PATCH", path, object{"notes": "x"}).Code, "approved")
	assert.Equal(t, 409, c.send("DELETE", path, nil).Code)
	c.do(204, "DELETE", second, nil)
	assert.Equal(t, 404, c.send("GET", path+"/xml", nil).Code)

	foreign := input("80")
	foreign["currency"], foreign["type"] = "USD", "credit_note"
	third := "/bills/" + c.do(201, "POST", "/bills", foreign)["id"].(string)
	assert.Equal(t, 400, c.send("POST", third+"/approve", object{"vatPeriod": "2026-03"}).Code, "no exchange rate")
	c.do(200, "POST", third+"/approve", object{"vatPeriod": "2026-03", "exchangeRate": 0.5})
	total := c.do(200, "GET", "/bills/vat-ledger?period=2026-03", nil)["total"].(object)
	assert.EqualValues(t, 20, total["partialVat"])
	assert.EqualValues(t, -10, total["fullVat"])
}

func TestWhoMayApproveBills(t *testing.T) {
	s := newSystem(t)
	admin := s.admin()
	clerk, viewer := s.as(s.tenant, "user", "purchase:read", "purchase:write"), s.as(s.tenant, "viewer", "*:read")
	supplier := clerk.do(201, "POST", "/suppliers", object{"name": "Farm"})["id"].(string)
	assert.Equal(t, 403, clerk.send("PATCH", "/suppliers/"+supplier, object{"iban": otherIBAN}).Code)
	assert.Equal(t, 403, clerk.send("POST", "/suppliers", object{"name": "New", "iban": otherIBAN}).Code)
	bill := object{"supplierId": supplier, "number": "1", "issueDate": "2026-03-10", "currency": "EUR", "iban": otherIBAN, "vatBreakdown": []object{{"category": "O", "taxable": 5}}}
	path := "/bills/" + clerk.do(201, "POST", "/bills", bill)["id"].(string)
	for _, step := range []string{"approve", "reject", "pay", "reopen"} {
		assert.Equal(t, 403, clerk.send("POST", path+"/"+step, object{}).Code, step)
	}
	assert.Equal(t, 200, viewer.send("GET", path, nil).Code)
	assert.Equal(t, 403, viewer.send("POST", "/bills", bill).Code)
	admin.do(200, "PATCH", "/suppliers/"+supplier, object{"iban": otherIBAN})
	approver, payer := s.as(s.tenant, "approver", "purchase:read", "purchase:approve"), s.as(s.tenant, "payer", "purchase:read", "purchase:pay")
	assert.Equal(t, 403, payer.send("POST", path+"/approve", object{"vatPeriod": "2026-03"}).Code)
	approver.do(200, "POST", path+"/approve", object{"vatPeriod": "2026-03"})
	assert.Equal(t, 403, approver.send("POST", path+"/pay", object{}).Code)
	payer.do(200, "POST", path+"/pay", object{})
	assert.Equal(t, 403, approver.send("POST", path+"/reopen", object{}).Code, "it is paid")
	payer.do(200, "POST", path+"/reopen", object{})
	assert.Equal(t, 403, payer.send("POST", path+"/reopen", object{}).Code, "it is approved")
	approver.do(200, "POST", path+"/reopen", object{})
}

// provider is an e-invoice provider that answers with a given status.
type provider struct {
	status   atomic.Int64
	mu       sync.Mutex
	requests []*http.Request
	bodies   []string
}

func (p *provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	p.requests, p.bodies = append(p.requests, r), append(p.bodies, string(body))
	p.mu.Unlock()
	w.WriteHeader(int(p.status.Load()))
	_, _ = io.WriteString(w, `{"id":"msg-1","message":"receiver unknown"}`)
}

func withProvider(t *testing.T) (*provider, func(*api.Options)) {
	p := &provider{}
	p.status.Store(202)
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	client, err := einvoice.NewProvider(server.URL, "key", "hook")
	require.NoError(t, err)
	return p, func(o *api.Options) { o.Provider = client }
}

func TestSendingThroughProvider(t *testing.T) {
	provider, option := withProvider(t)
	s := newSystem(t, option)
	c := s.admin()
	ctx := context.Background()
	status := func(path string) object { return c.do(200, "GET", path, nil)["delivery"].(object) }

	path, xml := c.eInvoice()
	assert.Equal(t, "queued", status(path)["status"])
	require.NoError(t, s.api.SendInvoices(ctx))
	require.NoError(t, s.api.SendInvoices(ctx))
	require.Len(t, provider.requests, 1, "sent once")
	header := provider.requests[0].Header
	assert.Equal(t, []string{sellerAddress, buyerAddress, "Bearer key", strings.TrimPrefix(path, "/invoices/")},
		[]string{header.Get("X-Sender"), header.Get("X-Receiver"), header.Get("Authorization"), header.Get("Idempotency-Key")})
	assert.Equal(t, string(xml), provider.bodies[0])
	assert.Equal(t, "sent", status(path)["status"])
	assert.Equal(t, "msg-1", status(path)["providerId"])
	assert.Equal(t, 409, c.send("POST", path+"/deliver", nil).Code, "already sent")
	note := "/invoices/" + c.do(201, "POST", path+"/credit-note", object{"reason": "x"})["id"].(string)
	assert.Equal(t, "queued", status(note)["status"], "credit notes too")

	provider.status.Store(503)
	require.NoError(t, s.api.SendInvoices(ctx))
	assert.Equal(t, "queued", status(note)["status"], "it is tried again later")
	require.NoError(t, s.api.SendInvoices(ctx))
	require.Len(t, provider.requests, 2, "but not at once")
	again := func(set bson.M) {
		_, err := s.db.Collection("invoices").UpdateOne(ctx, bson.M{"_id": strings.TrimPrefix(note, "/invoices/")}, bson.M{"$set": set})
		require.NoError(t, err)
		require.NoError(t, s.api.SendInvoices(ctx))
	}
	again(bson.M{"delivery.nextAttempt": time.Now().Add(-time.Second), "delivery.attempts": 9})
	assert.Equal(t, "failed", status(note)["status"], "the last attempt")
	provider.status.Store(422)
	c.do(200, "POST", note+"/deliver", nil)
	require.NoError(t, s.api.SendInvoices(ctx))
	assert.Equal(t, "receiver unknown", status(note)["error"], "a refusal is final")
	provider.status.Store(200)
	c.do(200, "POST", note+"/deliver", nil)
	require.NoError(t, s.api.SendInvoices(ctx))
	assert.Equal(t, "sent", status(note)["status"])

	client := c.do(200, "GET", path, nil)["clientId"]
	noReference := "/invoices/" + c.do(201, "POST", "/invoices", object{"clientId": client, "items": []object{{"description": "Work", "quantity": 1, "unitPrice": 1, "taxRate": 20}}})["id"].(string)
	assert.Contains(t, c.send("PATCH", noReference, object{"status": "sent"}).Body.String(), "buyer reference")
	plain := "/invoices/" + c.sentInvoice(c.client("Acme"), 5)
	assert.Nil(t, c.do(200, "GET", plain, nil)["delivery"], "no electronic address")
	assert.Equal(t, 409, c.send("POST", plain+"/deliver", nil).Code)
}

func TestReceivingFromProvider(t *testing.T) {
	_, option := withProvider(t)
	s := newSystem(t, option)
	_, xml := s.admin().eInvoice()
	incoming := func(data []byte, signature string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "/api/v1/bills/incoming", bytes.NewReader(data))
		request.Header.Set("X-Signature", signature)
		recorder := httptest.NewRecorder()
		s.handler.ServeHTTP(recorder, request)
		return recorder
	}
	signed := func(data []byte) *httptest.ResponseRecorder {
		return incoming(data, webhook.Sign("hook", data, time.Now()))
	}
	assert.Equal(t, 401, incoming(xml, "").Code)
	assert.Equal(t, 401, incoming(xml, webhook.Sign("wrong", xml, time.Now())).Code)
	assert.Equal(t, 404, signed(xml).Code, "nobody has this address")
	buyer := s.german()
	assert.Equal(t, 400, signed([]byte("<a/>")).Code)

	var group sync.WaitGroup
	for range 5 { // the same message at the same time
		group.Go(func() { assert.Equal(t, 200, signed(xml).Code) })
	}
	group.Wait()
	assert.Equal(t, 409, signed(append(bytes.Clone(xml), '\n')).Code, "other content under the same number")
	bills := buyer.list("/bills")
	require.Len(t, bills, 1)
	assert.Equal(t, "network", bills[0].(object)["source"])
	assert.Len(t, buyer.list("/suppliers"), 1)

	thief := s.as(uuid.New(), "admin", "*")
	company := testCompany()
	company["electronicAddress"] = strings.ToLower(buyerAddress)
	assert.Equal(t, 409, thief.send("PUT", "/invoices/company", company).Code, "the address of another company")
}

func TestNoProvider(t *testing.T) {
	c := newSystem(t).admin()
	assert.Equal(t, 503, c.send("POST", "/bills/incoming", nil).Code)
	path, _ := c.eInvoice()
	assert.Nil(t, c.do(200, "GET", path, nil)["delivery"])
	assert.Equal(t, 409, c.send("POST", path+"/deliver", nil).Code)
}
