package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/api"
	"github.com/ims-erp/system/internal/mail"
	"github.com/ims-erp/system/internal/payments"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

// fakeStripe behaves like the parts of Stripe that are used.
type fakeStripe struct {
	t  *testing.T
	mu sync.Mutex
	// objects holds everything by ID; order is the order of creation
	objects map[string]object
	order   []string
	keys    map[string]string // idempotency key to ID
	lines   []object
	fail    map[string]int  // path prefix to the status it answers with
	forget  map[string]bool // path that does its work but answers with an error
	forms   map[string]url.Values
	// meanwhile runs once, just before Stripe handles a request to a path that ends so
	meanwhile map[string]func()
}

type outbox struct{ sent chan mail.Message }

func (o outbox) Send(_ context.Context, m mail.Message) error { o.sent <- m; return nil }

// stripeSystem is a system that is connected to a fake Stripe.
func stripeSystem(t *testing.T, options ...func(*api.Options)) (*system, *fakeStripe, outbox) {
	t.Helper()
	fake := &fakeStripe{t: t, objects: map[string]object{}, keys: map[string]string{}, fail: map[string]int{}, forget: map[string]bool{}, forms: map[string]url.Values{}, meanwhile: map[string]func(){}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	box := outbox{make(chan mail.Message, 5)}
	s := newSystem(t, append(options, func(o *api.Options) {
		o.Stripe, o.Mailer = payments.NewStripe("rk_test_1", "old, whsec").WithBaseURL(server.URL), box
	})...)
	return s, fake, box
}

func (f *fakeStripe) add(id string, o object) object {
	o["id"], o["created"] = id, time.Now().Unix()
	f.objects[id] = o
	f.order = append(f.order, id)
	return o
}

func metadata(form url.Values, prefix string) object {
	result := object{}
	for key := range form {
		if name, ok := strings.CutPrefix(key, prefix+"["); ok {
			result[strings.TrimSuffix(name, "]")] = form.Get(key)
		}
	}
	return result
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	for path, act := range f.meanwhile {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, path) {
			delete(f.meanwhile, path)
			f.mu.Unlock()
			act()
			f.mu.Lock()
			break
		}
	}
	defer f.mu.Unlock()
	_ = r.ParseForm()
	assert.Equal(f.t, "Bearer rk_test_1", r.Header.Get("Authorization"))
	assert.NotEmpty(f.t, r.Header.Get("Stripe-Version"))
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	answer := func(status int, body interface{}) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	problem := func(status int, message string) {
		answer(status, object{"error": object{"message": message, "type": "api_error"}})
	}
	for prefix, status := range f.fail {
		if strings.HasPrefix(path, prefix) {
			problem(status, "told to fail")
			return
		}
	}
	key := r.Header.Get("Idempotency-Key")
	create := func(id string, o object) {
		if known, ok := f.keys[key]; ok {
			assert.Equal(f.t, f.forms[key], r.PostForm, "a repeated key needs the same values")
			answer(200, f.objects[known])
			return
		}
		f.keys[key], f.forms[key] = id, r.PostForm
		f.add(id, o)
		if f.forget[path] {
			problem(500, "the answer got lost")
			return
		}
		answer(200, o)
	}
	parts := strings.Split(path, "/")
	next := strconv.Itoa(len(f.order) + 1)
	switch {
	case r.Method == "POST" && path == "checkout/sessions":
		assert.Empty(f.t, r.Form.Get("payment_method_types[0]"), "Stripe chooses the methods")
		assert.Equal(f.t, "false", r.Form.Get("adaptive_pricing[enabled]"))
		create("cs_"+next, object{"object": "checkout.session", "url": "https://pay.test/cs_" + next, "status": "open", "payment_status": "unpaid",
			"metadata": metadata(r.Form, "metadata"), "amount": r.Form.Get("line_items[0][price_data][unit_amount]"), "currency": r.Form.Get("line_items[0][price_data][currency]"),
			"email": r.Form.Get("customer_email"), "success_url": r.Form.Get("success_url")})
	case r.Method == "POST" && len(parts) == 4 && parts[3] == "expire":
		session := f.objects[parts[2]]
		if session["status"] != "open" {
			problem(400, "Only Checkout Sessions with a status in [\"open\"] can be expired.")
			return
		}
		session["status"] = "expired"
		answer(200, session)
	case r.Method == "POST" && path == "refunds":
		amount, _ := strconv.Atoi(r.Form.Get("amount"))
		create("re_"+next, object{"object": "refund", "amount": amount, "currency": "eur", "status": "succeeded", "payment_intent": r.Form.Get("payment_intent"), "metadata": metadata(r.Form, "metadata")})
	case r.Method == "GET" && (path == "refunds" || path == "disputes" || path == "payouts" || path == "balance_transactions"):
		data := []object{}
		if path == "balance_transactions" {
			data = f.lines
		}
		for _, id := range f.order {
			o := f.objects[id]
			if since, err := strconv.ParseInt(r.Form.Get("created[gte]"), 10, 64); err == nil && o["created"].(int64) < since {
				continue
			}
			if o["object"] == strings.TrimSuffix(path, "s") && (r.Form.Get("payment_intent") == "" || o["payment_intent"] == r.Form.Get("payment_intent")) {
				data = append(data, f.expand(o))
			}
		}
		answer(200, object{"object": "list", "data": data, "has_more": false})
	case r.Method == "GET" && f.objects[parts[len(parts)-1]] != nil:
		answer(200, f.expand(f.objects[parts[len(parts)-1]]))
	default:
		problem(404, "No such object: "+path)
	}
}

// expand puts the payment intent into an object, as every request asks for that.
func (f *fakeStripe) expand(o object) object {
	id, _ := o["payment_intent"].(string)
	if id == "" {
		return o
	}
	o = maps.Clone(o)
	o["payment_intent"] = f.objects[id]
	return o
}

// change edits an object, as people and banks do at Stripe.
func (f *fakeStripe) change(id string, values object) {
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.Copy(f.objects[id], values)
}

func (f *fakeStripe) make(id string, values object) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.add(id, values)
}

func (f *fakeStripe) failing(path string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.fail, path)
	if status != 0 {
		f.fail[path] = status
	}
}

func (f *fakeStripe) sessions(status string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(f.order), func(id string) bool {
		return f.objects[id]["object"] != "checkout.session" || status != "" && f.objects[id]["status"] != status
	})
}

func (f *fakeStripe) count(kind string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(f.order), func(id string) bool { return f.objects[id]["object"] != kind }))
}

// pay does what a client with a card does, and returns the payment intent.
func (f *fakeStripe) pay(session string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	intent := strings.Replace(session, "cs_", "pi_", 1)
	require.Equal(f.t, "open", f.objects[session]["status"])
	maps.Copy(f.objects[session], object{"status": "complete", "payment_status": "paid", "payment_intent": intent})
	f.add(intent, object{"object": "payment_intent", "status": "succeeded", "metadata": f.objects[session]["metadata"],
		"latest_charge": object{"id": "ch_1", "balance_transaction": object{"id": "txn_1", "amount": 10000, "fee": 175, "net": 9825, "currency": "eur"}}})
	return intent
}

var eventNumber = struct {
	sync.Mutex
	last int
}{}

// tell sends a message of Stripe and returns it, so that it can be repeated.
func (s *system) tell(kind, id string) string {
	eventNumber.Lock()
	eventNumber.last++
	event := fmt.Sprintf(`{"id":"evt_%d","type":%q,"data":{"object":{"id":%q}}}`, eventNumber.last, kind, id)
	eventNumber.Unlock()
	require.Equal(s.t, 200, s.deliver(event, payments.Sign("whsec", []byte(event), time.Now())))
	s.work()
	return event
}

func (s *system) deliver(event, signature string) int {
	request := httptest.NewRequest("POST", "/api/v1/payments/webhooks/stripe", strings.NewReader(event))
	request.Header.Set("Stripe-Signature", signature)
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	return recorder.Code
}

func (s *system) work() { require.NoError(s.t, s.api.HandleStripeEvents(context.Background())) }

// visitor is a client without an account.
func (s *system) visitor() *caller { return &caller{s, "", ""} }

// expect checks the status of an invoice and what is paid.
func (c *caller) expect(invoice, status string, paid float64) {
	c.t.Helper()
	got := c.do(200, "GET", "/invoices/"+invoice, nil)
	assert.Equal(c.t, status, got["status"])
	assert.EqualValues(c.t, paid, got["amountPaid"])
}

// linkOf returns the path of the public payment page.
func (c *caller) linkOf(invoice string) string {
	c.t.Helper()
	address := c.do(200, "GET", "/invoices/"+invoice, nil)["payUrl"].(string)
	require.True(c.t, strings.HasPrefix(address, "http://erp.test/pay/"), address)
	return strings.TrimPrefix(address, "http://erp.test")
}

// paidOnline returns an invoice over 100 EUR that a client paid, its payment and payment intent.
func (c *caller) paidOnline(fake *fakeStripe) (invoice, payment, intent string) {
	c.t.Helper()
	invoice = c.sentInvoice(c.client("Acme "+uuid.NewString()[:4]), 100)
	c.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)
	session := fake.sessions("open")[0]
	intent = fake.pay(session)
	c.tell("checkout.session.completed", session)
	c.expect(invoice, "paid", 100)
	return invoice, c.list("/payments?invoiceId=" + invoice)[0].(object)["id"].(string), intent
}

func TestStripeWebhook(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	payment := c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "stripe"})
	assert.Equal(t, "processing", payment["status"])
	session := fake.sessions("open")[0]
	assert.Equal(t, "https://pay.test/"+session, payment["checkoutUrl"])
	assert.Equal(t, "10000", fake.objects[session]["amount"])
	assert.True(t, strings.HasPrefix(fake.objects[session]["success_url"].(string), "http://erp.test/pay/"), "a page that needs no account")
	c.expect(invoice, "sent", 0)

	event := `{"id":"evt_x","type":"checkout.session.completed","data":{"object":{"id":"` + session + `"}}}`
	assert.Equal(t, 400, s.deliver(event, "t=1,v1=00"))
	assert.Equal(t, 400, s.deliver(event, payments.Sign("wrong", []byte(event), time.Now())))
	assert.Equal(t, 400, s.deliver(event, payments.Sign("whsec", []byte(event), time.Now().Add(-time.Hour))), "too old")
	live := strings.Replace(event, `"type"`, `"livemode":true,"type"`, 1)
	assert.Equal(t, 400, s.deliver(live, payments.Sign("whsec", []byte(live), time.Now())))
	other := strings.Replace(event, "checkout.session.completed", "customer.created", 1)
	assert.Equal(t, 200, s.deliver(other, payments.Sign("whsec", []byte(other), time.Now())), "not needed")

	// A message only makes the system ask, so one that comes too early changes nothing
	assert.Equal(t, 200, s.deliver(event, payments.Sign("old", []byte(event), time.Now())), "both secrets work while one is changed")
	s.work()
	c.expect(invoice, "sent", 0)
	fake.pay(session)
	completed := s.tell("checkout.session.completed", session)
	c.expect(invoice, "paid", 100)
	for range 2 {
		assert.Equal(t, 200, s.deliver(completed, payments.Sign("whsec", []byte(completed), time.Now())), "repeated")
		s.work()
	}
	s.tell("checkout.session.completed", session) // the same news under another ID
	s.tell("checkout.session.expired", session)   // out of order
	c.expect(invoice, "paid", 100)
	paid := c.do(200, "GET", "/payments/"+payment["id"].(string), nil)
	assert.EqualValues(t, 1.75, paid["fee"])
	assert.EqualValues(t, 98.25, paid["netAmount"])
	assert.Equal(t, "EUR", paid["settlementCurrency"])
	assert.Contains(t, paid["stripeUrl"], "/test/payments/pi_")
	status := c.do(200, "GET", "/payments/stripe/status", nil)
	assert.Equal(t, true, status["connected"])
	assert.Equal(t, false, status["live"])
	assert.EqualValues(t, 0, status["failedEvents"])
	assert.NotNil(t, status["lastEventAt"])
}

func TestStripeEventFailures(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	c.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)
	session := fake.sessions("open")[0]
	fake.pay(session)

	fake.failing("checkout", 500)
	s.tell("checkout.session.completed", session)
	status := c.do(200, "GET", "/payments/stripe/status", nil)
	assert.EqualValues(t, 1, status["waitingEvents"], "tried again later")
	fake.failing("checkout", 403)
	s.tell("checkout.session.async_payment_succeeded", session)
	failed := c.list("/payments/stripe/events?status=failed")
	require.Len(t, failed, 1, "trying again would not help")
	assert.Contains(t, failed[0].(object)["error"], "lacks a permission")
	assert.Contains(t, fmt.Sprint(c.list("/notifications")), "Messages from Stripe could not be handled")
	c.expect(invoice, "sent", 0)

	fake.failing("checkout", 0)
	id := failed[0].(object)["id"].(string)
	c.do(200, "POST", "/payments/stripe/events/"+id+"/retry", nil)
	assert.Equal(t, 409, c.send("POST", "/payments/stripe/events/"+id+"/retry", nil).Code)
	s.work()
	c.expect(invoice, "paid", 100)
	assert.Equal(t, 403, s.as(s.tenant, "clerk", "payment:read").send("POST", "/payments/stripe/sync", nil).Code)
}

func TestStripeLostMessages(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	c.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)
	fake.pay(fake.sessions("open")[0])
	status := c.do(200, "POST", "/payments/stripe/sync", nil)
	assert.Empty(t, status["lastSyncError"])
	c.expect(invoice, "paid", 100)
	payment := c.list("/payments")[0].(object)
	assert.EqualValues(t, 1.75, payment["fee"])

	fake.failing("payouts", 403)
	assert.Contains(t, c.do(200, "POST", "/payments/stripe/sync", nil)["lastSyncError"], "lacks a permission")
	fake.failing("payouts", 0)

	// A page that was open when the invoice was paid in another way
	second := c.sentInvoice(c.client("Beta"), 100)
	c.visitor().do(200, "POST", c.linkOf(second)+"/checkout", nil)
	fake.failing("checkout", 500)
	c.do(201, "POST", "/payments", object{"invoiceId": second, "amount": 100, "method": "bank_transfer"})
	fake.failing("checkout", 0)
	assert.Len(t, fake.sessions("open"), 1, "Stripe could not be reached")
	require.NoError(t, s.api.SyncStripe(context.Background()))
	assert.Empty(t, fake.sessions("open"))
	c.expect(second, "paid", 100)
}

func TestPayPage(t *testing.T) {
	s, fake, box := stripeSystem(t)
	c, visitor := s.admin(), s.visitor()
	client := c.client("Secret Client")
	invoice := c.sentInvoice(client, 100)
	link := c.linkOf(invoice)
	page := visitor.send("GET", link, nil)
	require.Equal(t, 200, page.Code)
	assert.NotContains(t, page.Body.String(), "Secret Client")
	view := visitor.do(200, "GET", link, nil)
	assert.Equal(t, "open", view["state"])
	assert.Equal(t, "Продавач ООД", view["seller"])
	assert.EqualValues(t, 100, view["amountDue"])
	assert.Equal(t, "application/pdf", visitor.send("GET", link+"/pdf", nil).Header().Get("Content-Type"))
	unknown := visitor.send("GET", "/pay/"+strings.Repeat("a", 43), nil)
	assert.Equal(t, 404, unknown.Code)

	// Both visits get the same page, whoever comes first
	address := visitor.do(200, "POST", link+"/checkout", nil)["url"]
	assert.Equal(t, address, visitor.do(200, "POST", link+"/checkout", nil)["url"])
	assert.Len(t, fake.sessions(""), 1)
	assert.Empty(t, fake.objects[fake.sessions("")[0]]["email"], "a visitor does not learn the address of the client")

	// The page was left open for days and has expired: a new one is made
	fake.change(fake.sessions("open")[0], object{"status": "expired"})
	assert.NotEqual(t, address, visitor.do(200, "POST", link+"/checkout", nil)["url"])
	assert.Len(t, fake.sessions("open"), 1)

	// A part is paid by bank: the open page asks for too much and is closed
	c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 40, "method": "bank_transfer"})
	assert.Empty(t, fake.sessions("open"))
	visitor.do(200, "POST", link+"/checkout", nil)
	session := fake.sessions("open")[0]
	assert.Equal(t, "6000", fake.objects[session]["amount"])

	// The client returns before the message of Stripe
	fake.pay(session)
	assert.Equal(t, "paid", visitor.do(200, "POST", link+"/refresh", nil)["state"])
	c.expect(invoice, "paid", 100)
	assert.Equal(t, 409, visitor.send("POST", link+"/checkout", nil).Code)

	// Revoked and unknown links look the same
	second := c.sentInvoice(client, 100)
	link = c.linkOf(second)
	visitor.do(200, "POST", link+"/checkout", nil)
	assert.Empty(t, c.do(200, "DELETE", "/invoices/"+second+"/pay-link", nil)["payUrl"])
	assert.Empty(t, fake.sessions("open"))
	assert.Equal(t, unknown.Body.String(), visitor.send("GET", link, nil).Body.String())
	assert.Equal(t, 404, visitor.send("POST", link+"/checkout", nil).Code)
	c.do(200, "POST", "/invoices/"+second+"/pay-link", nil)
	assert.NotEqual(t, link, c.linkOf(second))

	c.do(200, "POST", "/invoices/"+second+"/email", object{"to": "ann@example.com", "message": "Hello Ann"})
	message := <-box.sent
	assert.Equal(t, "ann@example.com", message.To)
	assert.Contains(t, message.Text, "Hello Ann")
	assert.Contains(t, message.Text, "http://erp.test"+c.linkOf(second))
	assert.Equal(t, "%PDF", string(message.Attachment.Data[:4]))
	assert.Equal(t, 400, c.send("POST", "/invoices/"+second+"/email", object{"to": "nobody"}).Code)

	// The company does not want links
	company := testCompany()
	company["paymentLinksOff"] = true
	assert.Equal(t, true, c.do(200, "PUT", "/invoices/company", company)["onlinePayments"])
	third := c.do(200, "GET", "/invoices/"+c.sentInvoice(client, 100), nil)
	assert.Empty(t, third["payUrl"])
	assert.Equal(t, true, third["canPayOnline"])
}

func TestTwoClientsPayAtOnce(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	link := c.linkOf(c.sentInvoice(c.client("Acme"), 100))
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			code := s.visitor().send("POST", link+"/checkout", nil).Code
			assert.Contains(t, []int{200, 409}, code)
		})
	}
	wait.Wait()
	assert.Len(t, fake.sessions(""), 1)
	assert.Equal(t, 200, s.visitor().send("POST", link+"/checkout", nil).Code, "the lock is gone")
}

func TestStripeSlowPayment(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c, visitor := s.admin(), s.visitor()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	link := c.linkOf(invoice)
	submit := func(status string) string {
		visitor.do(200, "POST", link+"/checkout", nil)
		session := fake.sessions("open")[0]
		intent := strings.Replace(session, "cs_", "pi_", 1)
		fake.make(intent, object{"object": "payment_intent", "status": status, "metadata": object{}, "last_payment_error": object{"message": "The bank refused."}})
		fake.change(session, object{"status": "complete", "payment_intent": intent})
		return session
	}
	session := submit("processing")
	s.tell("checkout.session.completed", session)
	c.expect(invoice, "sent", 0)
	assert.Equal(t, "processing", visitor.do(200, "GET", link, nil)["state"])
	assert.Equal(t, 409, visitor.send("POST", link+"/checkout", nil).Code, "do not pay twice")
	id := c.list("/payments")[0].(object)["id"].(string)
	assert.Equal(t, 409, c.send("POST", "/payments/"+id+"/cancel", nil).Code)
	assert.Equal(t, 409, c.send("POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"}).Code)

	fake.change(strings.Replace(session, "cs_", "pi_", 1), object{"status": "requires_payment_method"})
	s.tell("checkout.session.async_payment_failed", session)
	failed := c.do(200, "GET", "/payments/"+id, nil)
	assert.Equal(t, "failed", failed["status"])
	assert.Equal(t, "The bank refused.", failed["processorResponse"])
	assert.Equal(t, "open", visitor.do(200, "GET", link, nil)["state"])

	session = submit("processing")
	fake.change(session, object{"payment_status": "paid"})
	s.tell("checkout.session.async_payment_succeeded", session)
	c.expect(invoice, "paid", 100)
}

func TestStripeProblems(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	fake.failing("checkout", 500)
	assert.Equal(t, 503, c.send("POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "stripe"}).Code)
	path := "/payments/" + c.list("/payments?status=pending")[0].(object)["id"].(string)
	fake.failing("checkout", 0)
	assert.Equal(t, "processing", c.do(200, "POST", path+"/process", nil)["status"])
	assert.Equal(t, 409, c.send("PATCH", "/invoices/"+invoice, object{"status": "cancelled"}).Code, "it was sent")
	assert.Equal(t, 409, c.send("POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"}).Code, "a payment is open")
	assert.Equal(t, "cancelled", c.do(200, "POST", path+"/cancel", nil)["status"])

	// A page that a client left open is closed on its own
	c.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)
	c.do(201, "POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"})
	assert.Equal(t, "credited", c.do(200, "GET", "/invoices/"+invoice, nil)["status"])
	assert.Empty(t, fake.sessions("open"))

	// The Stripe account belongs to one company
	other := s.as(uuid.New(), "admin", "*")
	other.do(200, "PUT", "/invoices/company", testCompany())
	foreign := other.sentInvoice(other.client("Acme"), 100)
	assert.Empty(t, other.do(200, "GET", "/invoices/"+foreign, nil)["payUrl"])
	assert.Equal(t, 503, other.send("POST", "/payments", object{"invoiceId": foreign, "amount": 100, "method": "stripe"}).Code)
	assert.Equal(t, 503, other.send("POST", "/invoices/"+foreign+"/pay-link", nil).Code)
	assert.Equal(t, false, other.do(200, "GET", "/payments/stripe/status", nil)["connected"])
}

func TestStripeRefunds(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice, payment, intent := c.paidOnline(fake)
	refund := func(status int, amount float64) object {
		return c.do(status, "POST", "/payments/"+payment+"/refund", object{"amount": amount, "reason": "Returned"})
	}
	refunds := func() []interface{} { return c.do(200, "GET", "/payments/"+payment, nil)["refunds"].([]interface{}) }

	first := refund(200, 30)
	assert.EqualValues(t, 30, first["refundedAmount"])
	assert.Equal(t, "succeeded", first["refunds"].([]interface{})[0].(object)["status"])
	c.expect(invoice, "sent", 70)

	// Days later the bank of the client sends the money back
	id := fake.order[len(fake.order)-1]
	s.tell("refund.updated", id)
	c.expect(invoice, "sent", 70)
	fake.change(id, object{"status": "failed", "failure_reason": "expired_or_canceled_card"})
	s.tell("refund.failed", id)
	s.tell("refund.updated", id)
	c.expect(invoice, "paid", 100)
	assert.Equal(t, "expired or canceled card", refunds()[0].(object)["problem"])
	assert.Contains(t, fmt.Sprint(c.list("/notifications")), "did not reach the client")

	// Made in the Dashboard
	fake.make("re_dashboard", object{"object": "refund", "amount": 2500, "currency": "eur", "status": "pending", "payment_intent": intent})
	s.tell("refund.created", "re_dashboard")
	s.tell("charge.refund.updated", "re_dashboard")
	require.NoError(t, s.api.SyncStripe(context.Background()))
	c.expect(invoice, "sent", 75)
	refund(400, 80)

	// Stripe does it, but the answer is lost
	fake.forget["refunds"] = true
	assert.Equal(t, "pending", refund(200, 75)["refunds"].([]interface{})[2].(object)["status"])
	c.expect(invoice, "refunded", 0)
	fake.forget["refunds"] = false
	made := fake.count("refund")
	require.NoError(t, s.api.SyncStripe(context.Background()))
	assert.Equal(t, made, fake.count("refund"), "not refunded twice")
	assert.Equal(t, "succeeded", refunds()[2].(object)["status"])
	refund(409, 1)
	c.expect(invoice, "refunded", 0)
	assert.Len(t, refunds(), 3)
}

func TestStripeRefundRefused(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice, payment, _ := c.paidOnline(fake)
	fake.failing("refunds", 400)
	c.do(422, "POST", "/payments/"+payment+"/refund", object{"amount": 100, "reason": "Returned"})
	c.expect(invoice, "paid", 100)
	fake.failing("refunds", 503)
	c.do(200, "POST", "/payments/"+payment+"/refund", object{"amount": 100, "reason": "Returned"})
	c.expect(invoice, "refunded", 0) // reserved until it is known
	assert.Equal(t, 0, fake.count("refund"))
	fake.failing("refunds", 0)

	// Not in Stripe's list, so it was never made and is asked for again
	_, err := s.db.Collection("payments").UpdateMany(context.Background(), bson.M{}, bson.M{"$set": bson.M{"refunds.1.createdAt": time.Now().Add(-time.Hour)}})
	require.NoError(t, err)
	require.NoError(t, s.api.SyncStripe(context.Background()))
	require.NoError(t, s.api.SyncStripe(context.Background()))
	assert.Equal(t, 1, fake.count("refund"))
	got := c.do(200, "GET", "/payments/"+payment, nil)
	assert.Equal(t, "refunded", got["status"])
	assert.Equal(t, "succeeded", got["refunds"].([]interface{})[1].(object)["status"])

	// Of another program that uses the same Stripe account
	fake.make("pi_other", object{"object": "payment_intent", "status": "succeeded"})
	fake.make("re_other", object{"object": "refund", "amount": 100, "currency": "eur", "status": "succeeded", "payment_intent": "pi_other"})
	s.tell("refund.created", "re_other")
	assert.EqualValues(t, 0, c.do(200, "GET", "/payments/stripe/status", nil)["failedEvents"])
}

func TestStripeDisputes(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	dispute := func(id, intent string) {
		fake.make(id, object{"object": "dispute", "amount": 10000, "currency": "eur", "status": "needs_response", "reason": "fraudulent", "payment_intent": intent,
			"evidence_details":     object{"due_by": time.Now().Add(7 * 24 * time.Hour).Unix()},
			"balance_transactions": []object{{"id": "txn_d", "amount": -10000, "fee": 2000, "net": -12000, "currency": "eur"}}})
	}
	won, wonPayment, intent := c.paidOnline(fake)
	dispute("dp_won", intent)
	s.tell("charge.dispute.created", "dp_won")
	c.expect(won, "paid", 100)
	assert.Contains(t, fmt.Sprint(c.list("/notifications")), "Reply in Stripe by")
	open := c.list("/payments/stripe/disputes?open=true")
	require.Len(t, open, 1)
	assert.Equal(t, true, open[0].(object)["needsReply"])
	assert.EqualValues(t, 20, open[0].(object)["fee"])
	fake.change("dp_won", object{"status": "won"})
	s.tell("charge.dispute.closed", "dp_won")
	c.expect(won, "paid", 100)
	assert.Equal(t, "won", c.do(200, "GET", "/payments/"+wonPayment, nil)["disputeStatus"])
	assert.Empty(t, c.list("/payments/stripe/disputes?open=true"))

	lost, lostPayment, intent := c.paidOnline(fake)
	dispute("dp_lost", intent)
	require.NoError(t, s.api.SyncStripe(context.Background()), "also without a message")
	fake.change("dp_lost", object{"status": "lost"})
	s.tell("charge.dispute.closed", "dp_lost")
	s.tell("charge.dispute.updated", "dp_lost")
	c.expect(lost, "sent", 0)
	assert.EqualValues(t, 100, c.do(200, "GET", "/invoices/"+lost, nil)["amountDue"], "due again")
	assert.EqualValues(t, 100, c.do(200, "GET", "/payments/"+lostPayment, nil)["lostAmount"])
	assert.Equal(t, 400, c.send("POST", "/payments/"+lostPayment+"/refund", object{"amount": 1, "reason": "No"}).Code, "the money is gone")
	assert.EqualValues(t, 100, c.do(200, "GET", "/payments/stats", nil)["totalAmountCollected"])
}

func TestStripeDisputeBeforePayment(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	c.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)
	intent := fake.pay(fake.sessions("open")[0])
	fake.make("re_early", object{"object": "refund", "amount": 4000, "currency": "eur", "status": "succeeded", "payment_intent": intent})
	s.tell("refund.created", "re_early") // the message about the payment comes later
	c.expect(invoice, "sent", 60)
}

func TestStripePayouts(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	_, payment, intent := c.paidOnline(fake)
	line := func(id, category string, amount, fee int, source interface{}) object {
		return object{"id": id, "object": "balance_transaction", "type": category, "reporting_category": category, "amount": amount, "fee": fee, "net": amount - fee,
			"currency": "eur", "created": time.Now().Unix(), "description": category, "source": source}
	}
	fake.lines = []object{
		line("txn_p", "charge", 10000, 175, object{"id": "ch_1", "object": "charge", "payment_intent": intent}),
		line("txn_r", "refund", -3000, 0, object{"id": "re_1", "object": "refund", "payment_intent": intent}),
		line("txn_d", "dispute", -1000, 2000, object{"id": "dp_1", "object": "dispute", "payment_intent": "pi_other"}),
		line("txn_f", "fee", -100, 0, nil),
		line("txn_o", "payout", -3725, 0, "po_1"),
	}
	fake.make("po_1", object{"object": "payout", "amount": 3725, "currency": "eur", "status": "in_transit", "automatic": true, "reconciliation_status": "in_progress", "arrival_date": time.Now().Unix()})
	s.tell("payout.created", "po_1")
	path := "/payments/stripe/payouts"
	assert.Equal(t, false, c.list(path)[0].(object)["itemized"])
	fake.change("po_1", object{"status": "paid", "reconciliation_status": "completed"})
	s.tell("payout.reconciliation_completed", "po_1")
	s.tell("payout.paid", "po_1")
	payout := c.list(path)[0].(object)
	for field, want := range map[string]float64{"amount": 37.25, "payments": 100, "refunds": -30, "disputes": -10, "fees": 22.75, "other": 0, "difference": 0} {
		assert.EqualValues(t, want, payout[field], field)
	}
	detail := c.do(200, "GET", path+"/"+payout["id"].(string), nil)
	lines := detail["lines"].([]interface{})
	require.Len(t, lines, 4, "without the payout itself")
	for _, one := range lines {
		if line := one.(object); line["kind"] == "payment" {
			assert.Equal(t, payment, line["paymentId"])
			assert.Contains(t, line["paymentNumber"], "PAY-")
		}
	}
	assert.Equal(t, payout["id"], c.do(200, "GET", "/payments/"+payment, nil)["payoutId"])
	fees := c.list("/payments/stripe/fees")
	require.Len(t, fees, 1)
	assert.EqualValues(t, 22.75, fees[0].(object)["total"])

	// Stripe cannot itemize a manual payout
	fake.make("po_2", object{"object": "payout", "amount": 100, "currency": "eur", "status": "paid", "automatic": false, "reconciliation_status": "not_applicable", "arrival_date": time.Now().Unix()})
	require.NoError(t, s.api.SyncStripe(context.Background()))
	assert.Len(t, c.list(path), 2)
}

// during lets something happen while a request to Stripe is on its way.
func (f *fakeStripe) during(path string, act func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meanwhile[path] = act
}

func (s *system) set(collection string, values bson.M) {
	s.t.Helper()
	_, err := s.db.Collection(collection).UpdateMany(context.Background(), bson.M{}, bson.M{"$set": values})
	require.NoError(s.t, err)
}

func TestPayPage_HidesTheClientsAddress(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "stripe"})
	staff := fake.sessions("open")[0]
	assert.NotEmpty(t, fake.objects[staff]["email"])
	address := s.visitor().do(200, "POST", c.linkOf(invoice)+"/checkout", nil)["url"]
	open := fake.sessions("open")
	require.Len(t, open, 1, "the page of the staff is closed")
	assert.Equal(t, "https://pay.test/"+open[0], address)
	assert.Empty(t, fake.objects[open[0]]["email"])
}

func TestStripe_ClientPaysWhilePageIsClosed(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	submit := func(session string) func() {
		return func() {
			intent := strings.Replace(session, "cs_", "pi_", 1)
			fake.make(intent, object{"object": "payment_intent", "status": "processing"})
			fake.change(session, object{"status": "complete", "payment_intent": intent})
		}
	}
	invoice := c.sentInvoice(c.client("Acme"), 100)
	c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 50, "method": "stripe"})
	fake.during("/expire", submit(fake.sessions("open")[0]))
	assert.Equal(t, 409, s.visitor().send("POST", c.linkOf(invoice)+"/checkout", nil).Code)
	assert.Empty(t, fake.sessions("open"), "no second page while money is on its way")

	second := c.sentInvoice(c.client("Beta"), 100)
	id := c.do(201, "POST", "/payments", object{"invoiceId": second, "amount": 100, "method": "stripe"})["id"].(string)
	fake.during("/expire", submit(fake.sessions("open")[0]))
	assert.Equal(t, 409, c.send("POST", "/payments/"+id+"/cancel", nil).Code)
	assert.Equal(t, "processing", c.do(200, "GET", "/payments/"+id, nil)["status"])
}

func TestStripe_InvoiceChangesWhilePageOpens(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	for name, change := range map[string]func(invoice string){
		"credited": func(invoice string) {
			c.do(201, "POST", "/invoices/"+invoice+"/credit-note", object{"reason": "Mistake"})
		},
		"paid by bank": func(invoice string) {
			c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "bank_transfer"})
		},
	} {
		invoice := c.sentInvoice(c.client(name), 100)
		link := c.linkOf(invoice)
		fake.during("/checkout/sessions", func() { change(invoice) })
		assert.Equal(t, 409, s.visitor().send("POST", link+"/checkout", nil).Code, name)
		assert.Empty(t, fake.sessions("open"), name)
	}
}

func TestStripeSync_RepairsHalfDoneWork(t *testing.T) {
	s, fake, _ := stripeSystem(t)
	c := s.admin()
	sync := func() { t.Helper(); require.NoError(t, s.api.SyncStripe(context.Background())) }
	invoice, payment, intent := c.paidOnline(fake)

	// The payment was noted, but the service stopped before the invoice was updated
	s.set("invoices", bson.M{"status": "sent", "amountPaid": decimal.Zero, "amountDue": decimal.NewFromInt(100)})
	sync()
	c.expect(invoice, "paid", 100)
	s.set("invoices", bson.M{"status": "sent", "amountPaid": decimal.Zero, "amountDue": decimal.NewFromInt(100)})
	assert.Equal(t, 409, s.visitor().send("POST", c.linkOf(invoice)+"/checkout", nil).Code, "do not ask for it again")
	c.expect(invoice, "paid", 100)

	// A refund that succeeded weeks ago fails, and no message arrives
	c.do(200, "POST", "/payments/"+payment+"/refund", object{"amount": 40, "reason": "Returned"})
	refund := fake.order[len(fake.order)-1]
	sync()
	weeksAgo := time.Now().Add(-20 * 24 * time.Hour)
	fake.change(refund, object{"created": weeksAgo.Unix(), "status": "failed", "failure_reason": "declined"})
	sync()
	c.expect(invoice, "paid", 100)

	// The dispute was noted as lost, but not on the payment
	fake.make("dp_1", object{"object": "dispute", "amount": 10000, "currency": "eur", "status": "lost", "payment_intent": intent})
	s.tell("charge.dispute.closed", "dp_1")
	c.expect(invoice, "sent", 0)
	s.set("payments", bson.M{"lostAmount": decimal.Zero})
	s.set("disputes", bson.M{"applied": false})
	fake.change("dp_1", object{"created": weeksAgo.Unix()})
	sync()
	c.expect(invoice, "sent", 0)
}

func TestRefund_AfterOneKnownOnlyInTotal(t *testing.T) {
	s, _, _ := stripeSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	id := c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "cash"})["id"].(string)
	s.set("payments", bson.M{"refundedAmount": decimal.NewFromInt(30)})
	got := c.do(200, "POST", "/payments/"+id+"/refund", object{"amount": 20, "reason": "Returned"})
	assert.EqualValues(t, 50, got["refundedAmount"])
	c.expect(invoice, "sent", 50)
	assert.Equal(t, 400, c.send("POST", "/payments/"+id+"/refund", object{"amount": 60, "reason": "Returned"}).Code)
}
