package api_test

import (
	"context"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

// line imports one transaction and returns its path.
func (c *caller) line(day, amount int, text string) string {
	c.t.Helper()
	c.imports(statement(firstIBAN, day, day, 0, entry{day, amount, text}), true)
	return "/bank/lines/" + c.list("/bank/lines?search=" + url.QueryEscape(text))[0].(object)["id"].(string)
}

func (c *caller) invoiceState(id string) [2]interface{} {
	c.t.Helper()
	i := c.do(200, "GET", "/invoices/"+id, nil)
	return [2]interface{}{i["status"], i["amountDue"]}
}

func (c *caller) number(id string) string {
	return c.do(200, "GET", "/invoices/"+id, nil)["invoiceNumber"].(string)
}

func matchOf(line object, i int) string {
	return "/bank/lines/" + line["id"].(string) + "/matches/" + line["matches"].([]interface{})[i].(object)["id"].(string)
}

func TestMatchInvoice(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	acme, other := c.client("Acme"), c.client("Other")
	first, second, foreign := c.sentInvoice(acme, 100), c.sentInvoice(acme, 50), c.sentInvoice(other, 70)
	line := c.line(2, 170, "about "+c.number(first))

	list := c.list(line + "/suggestions")
	require.Len(t, list, 1)
	best := list[0].(object)
	assert.Equal(t, []interface{}{first, true, false, false, 100.0}, []interface{}{best["targetId"], best["numberFound"], best["sameAmount"], best["certain"], best["amount"]})

	matches := line + "/matches"
	assert.Equal(t, 400, c.send("POST", matches, object{"kind": "invoice", "targetId": first, "amount": 101}).Code, "more than is due")
	assert.Equal(t, 400, c.send("POST", matches, object{"kind": "x"}).Code)
	assert.Equal(t, 404, c.send("POST", matches, object{"kind": "invoice", "targetId": uuid.NewString()}).Code)
	done := c.do(201, "POST", matches, object{"kind": "invoice", "targetId": first})
	assert.Equal(t, []interface{}{70.0, false}, []interface{}{done["open"], done["done"]})
	assert.Equal(t, [2]interface{}{"paid", 0.0}, c.invoiceState(first))
	payment := c.list("/payments")[0].(object)
	assert.Equal(t, []interface{}{"completed", "bank_transfer", 100.0, "FT1"}, []interface{}{payment["status"], payment["method"], payment["amount"], payment["gatewayReference"]})
	assert.Contains(t, payment["paidAt"], "2026-03-02", "the day of the bank")

	// The rest goes to a second invoice and a note
	list = c.list(line + "/suggestions")
	require.Len(t, list, 1, "the account of the client is known now")
	assert.Equal(t, []interface{}{second, true}, []interface{}{list[0].(object)["targetId"], list[0].(object)["knownIban"]})
	assert.Len(t, c.list(line+"/suggestions?search=other"), 1)
	c.do(201, "POST", matches, object{"kind": "invoice", "targetId": second, "amount": 20})
	assert.Equal(t, 30.0, c.invoiceState(second)[1])
	assert.Equal(t, 409, c.send("POST", matches, object{"kind": "invoice", "targetId": foreign, "amount": 70}).Code, "only 50 are left")
	assert.Len(t, c.list("/payments"), 2, "a refused match leaves no payment")
	assert.Equal(t, 400, c.send("POST", matches, object{"kind": "other", "category": "other"}).Code, "no note")
	assert.Equal(t, 400, c.send("POST", matches, object{"kind": "other", "category": "moon"}).Code)
	full := c.do(201, "POST", matches, object{"kind": "other", "category": "other", "note": "deposit"})
	assert.Equal(t, []interface{}{0.0, true}, []interface{}{full["open"], full["done"]})
	assert.Equal(t, 409, c.send("POST", matches, object{"kind": "other", "category": "fee"}).Code)
	assert.Empty(t, c.list(line+"/suggestions"))
	assert.Len(t, c.list("/bank/lines?state=done"), 1)
	assert.Empty(t, c.list("/bank/lines?state=open"))
	assert.EqualValues(t, 0, c.bankAccounts()[0]["openLines"])

	// Undo
	c.do(200, "DELETE", matchOf(full, 0), nil)
	assert.Equal(t, 404, c.send("DELETE", matchOf(full, 0), nil).Code, "twice")
	assert.Equal(t, [2]interface{}{"sent", 100.0}, c.invoiceState(first))
	assert.Equal(t, 30.0, c.invoiceState(second)[1])
	assert.Len(t, c.list("/payments?status=cancelled"), 1)
	assert.Len(t, c.list("/bank/lines?state=open"), 1)
	c.do(201, "POST", matches, object{"kind": "invoice", "targetId": first})
	assert.Equal(t, "paid", c.invoiceState(first)[0], "matched again")
	c.imports(statement(firstIBAN, 2, 2, 0, entry{2, 170, "about " + c.number(first)}), false)
	assert.True(t, c.list("/bank/lines")[0].(object)["done"].(bool), "another import keeps the matches")

	stranger := s.as(uuid.New(), "admin", "*")
	assert.Equal(t, 404, stranger.send("GET", line+"/suggestions", nil).Code)
	assert.Equal(t, 404, stranger.send("POST", matches, object{"kind": "other", "category": "fee"}).Code)
}

func TestRefundedPaymentKeepsItsMatch(t *testing.T) {
	c := newSystem(t).admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	line := c.do(201, "POST", c.line(2, 100, "x")+"/matches", object{"kind": "invoice", "targetId": invoice})
	c.do(200, "POST", "/payments/"+c.list("/payments")[0].(object)["id"].(string)+"/refund", object{"amount": 10, "reason": "returned"})
	response := c.send("DELETE", matchOf(line, 0), nil)
	assert.Equal(t, 409, response.Code)
	assert.Contains(t, response.Body.String(), "was refunded")
}

func TestLinkEnteredPayment(t *testing.T) {
	c := newSystem(t).admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	payment := c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "bank_transfer", "paidAt": "2026-03-01"})["id"]
	cash := c.do(201, "POST", "/payments", object{"invoiceId": c.sentInvoice(c.client("Cash"), 100), "amount": 100, "method": "cash", "paidAt": "2026-03-01"})["id"]
	one, two := c.line(2, 100, "one"), c.line(3, 100, "two")
	list := c.list(one + "/suggestions")
	require.Len(t, list, 1)
	assert.Equal(t, []interface{}{"payment", payment}, []interface{}{list[0].(object)["kind"], list[0].(object)["targetId"]})
	assert.Equal(t, 409, c.send("POST", one+"/matches", object{"kind": "payment", "targetId": cash}).Code)
	linked := c.do(201, "POST", one+"/matches", object{"kind": "payment", "targetId": payment})
	assert.Len(t, c.list("/payments"), 2, "nothing is booked a second time")
	assert.Equal(t, 409, c.send("POST", two+"/matches", object{"kind": "payment", "targetId": payment}).Code, "it is taken")
	assert.EqualValues(t, 100, c.list("/bank/lines?search=two")[0].(object)["open"])
	assert.Empty(t, c.list(two+"/suggestions"))
	c.do(200, "DELETE", matchOf(linked, 0), nil)
	assert.Equal(t, "paid", c.invoiceState(invoice)[0], "the payment itself stays")
	c.do(201, "POST", two+"/matches", object{"kind": "payment", "targetId": payment})
}

func TestMatchBill(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	supplier := c.do(201, "POST", "/suppliers", object{"name": "Farm", "vatNumber": "BG987654321", "iban": otherIBAN})["id"]
	bill := func(number string) string {
		path := "/bills/" + c.do(201, "POST", "/bills", object{"supplierId": supplier, "number": number, "issueDate": "2026-03-01", "currency": "EUR",
			"vatBreakdown": []object{{"rate": 20, "taxable": 100, "tax": 20}}})["id"].(string)
		c.do(200, "POST", path+"/approve", object{"vatPeriod": "2026-03", "confirm": true})
		return path
	}
	first, second := bill("B-77"), bill("B-78")
	in, out := c.line(2, 120, "money in"), c.line(3, -120, "for B-77")
	id := first[len("/bills/"):]
	assert.Equal(t, 400, c.send("POST", in+"/matches", object{"kind": "bill", "targetId": id}).Code, "the other way")
	list := c.list(out + "/suggestions")
	require.Len(t, list, 2)
	assert.Equal(t, []interface{}{id, true, true, true, false, -120.0}, []interface{}{list[0].(object)["targetId"], list[0].(object)["numberFound"], list[0].(object)["knownIban"], list[0].(object)["sameAmount"], list[0].(object)["certain"], list[0].(object)["amount"]})

	clerk := s.as(s.tenant, "clerk", "bank:view", "bank:match")
	assert.Equal(t, 403, clerk.send("POST", out+"/matches", object{"kind": "bill", "targetId": id}).Code)
	matched := c.do(201, "POST", out+"/matches", object{"kind": "bill", "targetId": id})
	assert.Equal(t, 403, clerk.send("DELETE", matchOf(matched, 0), nil).Code)
	paid := c.do(200, "GET", first, nil)
	assert.Equal(t, "paid", paid["status"])
	assert.Contains(t, paid["paidDate"], "2026-03-03")
	assert.Equal(t, 409, c.send("POST", first+"/reopen", nil).Code)
	c.do(200, "DELETE", matchOf(matched, 0), nil)
	assert.Equal(t, "approved", c.do(200, "GET", first, nil)["status"])

	// A bill that someone had marked as paid stays paid
	c.do(200, "POST", second+"/pay", object{"paidAt": "2026-03-03"})
	linked := c.do(201, "POST", out+"/matches", object{"kind": "bill", "targetId": second[len("/bills/"):]})
	c.do(200, "DELETE", matchOf(linked, 0), nil)
	assert.Equal(t, "paid", c.do(200, "GET", second, nil)["status"])
}

func TestAutomaticMatching(t *testing.T) {
	s := newSystem(t)
	c, ctx := s.admin(), context.Background()
	acme := c.client("Acme")
	before, sure, unsure := c.sentInvoice(acme, 10), c.sentInvoice(acme, 100), c.sentInvoice(acme, 30)
	c.imports(statement(firstIBAN, 1, 1, 0, entry{1, 10, c.number(before)}), true)
	require.NoError(t, s.api.MatchBankLines(ctx))
	assert.Equal(t, "sent", c.invoiceState(before)[0], "it is off at first")

	account := "/bank/accounts/" + c.bankAccounts()[0]["id"].(string)
	assert.Equal(t, 404, c.send("PATCH", "/bank/accounts/"+uuid.NewString(), object{"autoMatch": true}).Code)
	assert.Equal(t, true, c.do(200, "PATCH", account, object{"autoMatch": true})["autoMatch"])
	c.imports(statement(firstIBAN, 1, 2, 10, entry{2, 100, c.number(sure)}, entry{2, 29, c.number(unsure)}), false)
	var wait sync.WaitGroup
	for range 3 { // as many copies of the service
		wait.Go(func() { assert.NoError(t, s.api.MatchBankLines(ctx)) })
	}
	wait.Wait()
	assert.Equal(t, "paid", c.invoiceState(sure)[0])
	c.line(3, 100, "again "+c.number(sure))
	require.NoError(t, s.api.MatchBankLines(ctx))
	assert.Equal(t, 30.0, c.invoiceState(unsure)[1], "another amount")
	assert.Equal(t, "sent", c.invoiceState(before)[0], "the past is left alone")
	assert.Len(t, c.list("/payments?status=completed"), 1)
	done := c.list("/bank/lines?state=done")
	require.Len(t, done, 1, "the second transfer is not booked")
	assert.Equal(t, true, done[0].(object)["matches"].([]interface{})[0].(object)["automatic"])
}

func TestEnteredPartStopsAutomaticMatching(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 200)
	c.do(201, "POST", "/payments", object{"invoiceId": invoice, "amount": 100, "method": "bank_transfer", "paidAt": "2026-03-01"})
	c.imports(statement(firstIBAN, 1, 1, 0), true)
	c.do(200, "PATCH", "/bank/accounts/"+c.bankAccounts()[0]["id"].(string), object{"autoMatch": true})
	// This is the money that was entered by hand, and not the second half
	line := c.line(2, 100, c.number(invoice))
	require.NoError(t, s.api.MatchBankLines(context.Background()))
	assert.Equal(t, 100.0, c.invoiceState(invoice)[1])
	assert.Len(t, c.list(line+"/suggestions"), 2, "a person decides")
}

func TestOneTransferCannotBeUsedTwice(t *testing.T) {
	c := newSystem(t).admin()
	acme := c.client("Acme")
	var invoices []string
	for range 6 {
		invoices = append(invoices, c.sentInvoice(acme, 100))
	}
	line := c.line(2, 200, "x")
	other := c.line(3, 100, "y")
	var wait sync.WaitGroup
	for _, id := range invoices {
		wait.Go(func() {
			assert.Contains(t, []int{201, 409}, c.send("POST", line+"/matches", object{"kind": "invoice", "targetId": id}).Code)
		})
	}
	wait.Wait()
	count := func() int { return len(c.list("/payments?status=completed")) }
	assert.LessOrEqual(t, count(), 2)
	paid := 0
	for _, id := range invoices {
		if c.invoiceState(id)[0] == "paid" {
			paid++
		}
	}
	assert.Equal(t, count(), paid)

	// Two transfers for one invoice
	last := c.sentInvoice(acme, 100)
	third := c.line(4, 100, "z")
	before := count()
	for _, path := range []string{other, third} {
		wait.Go(func() { c.send("POST", path+"/matches", object{"kind": "invoice", "targetId": last}) })
	}
	wait.Wait()
	assert.LessOrEqual(t, count(), before+1)
	matched := 0
	for _, text := range []string{"y", "z"} {
		matched += len(c.list("/bank/lines?search=" + text)[0].(object)["matches"].([]interface{}))
	}
	assert.Equal(t, count()-before, matched, "every match has its payment")
}

func TestUndoCleansUpAnUnfinishedMatch(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	invoice := c.sentInvoice(c.client("Acme"), 100)
	line := c.do(201, "POST", c.line(2, 100, "x")+"/matches", object{"kind": "invoice", "targetId": invoice})
	// As if the service had stopped before the payment was completed
	database := s.db.Database()
	_, err := database.Collection("payments").UpdateMany(context.Background(), bson.M{}, bson.M{"$set": bson.M{"status": "pending", "processedAt": nil}})
	require.NoError(t, err)
	c.do(200, "DELETE", matchOf(line, 0), nil)
	assert.Equal(t, [2]interface{}{"sent", 100.0}, c.invoiceState(invoice))
	assert.Len(t, c.list("/payments?status=cancelled"), 1)
}

func TestMatchPayout(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	id := uuid.New()
	_, err := s.db.Database().Collection("payouts").InsertOne(context.Background(), bson.M{"_id": id.String(), "tenantId": s.tenant.String(), "stripeId": "po_1", "amount": 95,
		"currency": "EUR", "status": "paid", "arrivesAt": time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)})
	require.NoError(t, err)
	line := c.line(2, 95, "STRIPE payout")
	list := c.list(line + "/suggestions")
	require.Len(t, list, 1)
	assert.Equal(t, []interface{}{"payout", id.String(), true}, []interface{}{list[0].(object)["kind"], list[0].(object)["targetId"], list[0].(object)["certain"]})
	matched := c.do(201, "POST", line+"/matches", object{"kind": "payout", "targetId": id})
	assert.Equal(t, true, matched["done"])
	c.do(200, "DELETE", matchOf(matched, 0), nil)
	assert.Len(t, c.list(line+"/suggestions"), 1)
}
