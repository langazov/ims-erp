package api_test

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

func (c *caller) buyer(name, country, vat string, extra ...object) string {
	c.t.Helper()
	body := object{"name": name, "email": "buyer@example.com", "vatNumber": vat, "billingAddress": object{"street": "7 High St", "city": "Town", "postalCode": "1234", "country": country}}
	for _, more := range extra {
		for key, value := range more {
			body[key] = value
		}
	}
	return c.do(201, "POST", "/clients", body)["id"].(string)
}

func (c *caller) draft(client string, item object, extra ...object) string {
	c.t.Helper()
	full := object{"description": "Work & <more>", "quantity": 3, "unitPrice": 33.335, "discount": 1.5}
	for key, value := range item {
		full[key] = value
	}
	body := object{"clientId": client, "items": []object{full}, "issueDate": "2026-03-10"}
	for _, more := range extra {
		for key, value := range more {
			body[key] = value
		}
	}
	return "/invoices/" + c.do(201, "POST", "/invoices", body)["id"].(string)
}

// saveXML checks that an e-invoice is well formed. With ERP_TEST_XML set it also writes
// it to that folder, so that the official EN 16931 rules can be run on it.
func (c *caller) saveXML(path, name string) string {
	c.t.Helper()
	response := c.send("GET", path+"/xml", nil)
	require.Equal(c.t, 200, response.Code, response.Body)
	var any struct {
		XMLName xml.Name
	}
	require.NoError(c.t, xml.Unmarshal(response.Body.Bytes(), &any))
	if folder := os.Getenv("ERP_TEST_XML"); folder != "" {
		require.NoError(c.t, os.WriteFile(filepath.Join(folder, name+".xml"), response.Body.Bytes(), 0o600))
	}
	return response.Body.String()
}

func TestInvoiceForEveryVATCategory(t *testing.T) {
	c := newSystem(t).admin()
	home, german := c.buyer("Home", "BG", ""), c.buyer("Käufer GmbH", "Germany", "DE 123.456.789", object{"electronicAddress": "9930:DE123456789", "registrationNumber": "HRB 1"})
	swiss := c.buyer("Swiss", "CH", "")
	for name, test := range map[string]struct {
		client string
		item   object
		reason string
	}{
		"standard": {home, object{"taxRate": 20}, ""},
		"zero":     {home, object{"vatCategory": "Z"}, ""},
		"exempt":   {home, object{"vatCategory": "E", "vatReason": "Medical care, Article 132(1)(c)"}, "Medical care"},
		"reverse":  {german, object{"vatCategory": "AE", "unitCode": "HUR"}, "Reverse charge"},
		"intra":    {german, object{"vatCategory": "K"}, "Article 138"},
		"export":   {swiss, object{"vatCategory": "G"}, "Article 146"},
		"outside":  {home, object{"vatCategory": "O"}, "Not subject to VAT"},
	} {
		path := c.draft(test.client, test.item)
		assert.Equal(t, 409, c.send("GET", path+"/xml", nil).Code, "a draft has no e-invoice")
		sent := c.do(200, "PATCH", path, object{"status": "sent"})
		assert.Equal(t, "Продавач ООД", sent["seller"].(object)["name"])
		assert.Contains(t, sent["vatBreakdown"].([]interface{})[0].(object)["reason"], test.reason, name)
		assert.Contains(t, c.saveXML(path, name), "Work &amp; &lt;more&gt;", name)
		assert.Equal(t, 200, c.send("GET", path+"/pdf", nil).Code)
		note := c.do(201, "POST", path+"/credit-note", object{"reason": "Returned"})
		credit := c.saveXML("/invoices/"+note["id"].(string), name+"-credit")
		assert.Contains(t, credit, sent["invoiceNumber"], "it refers to the invoice")
	}
}

func TestInvoiceForeignCurrencyAndPeppol(t *testing.T) {
	c := newSystem(t).admin()
	company := testCompany()
	company["electronicAddress"] = "9926:BG123456789"
	c.do(200, "PUT", "/invoices/company", company)
	buyer := c.buyer("Buyer", "BG", "BG1234567890", object{"electronicAddress": "9926:BG1234567890"})
	path := c.draft(buyer, object{"taxRate": 20}, object{"currency": "USD", "buyerReference": "Dept 7", "purchaseOrder": "PO-1", "supplyDate": "2026-03-08", "terms": "30 days"})
	refused := c.send("PATCH", path, object{"status": "sent"})
	assert.Equal(t, 409, refused.Code)
	assert.Contains(t, refused.Body.String(), "exchange rate")
	c.do(200, "PATCH", path, object{"exchangeRate": 0.5})
	sent := c.do(200, "PATCH", path, object{"status": "sent"})
	assert.EqualValues(t, 19.7, sent["tax"])
	assert.EqualValues(t, 9.85, sent["taxTotalLocal"])
	assert.Equal(t, "EUR", sent["taxCurrency"])
	document := c.saveXML(path, "peppol")
	assert.Contains(t, document, "urn:fdc:peppol.eu:2017:poacc:billing:3.0")
	assert.Contains(t, document, "<cbc:DueDate>2026-04-09<", "30 days after the issue date")
	assert.Contains(t, document, "<cbc:ActualDeliveryDate>2026-03-08<")
}

func TestVATIsRoundedPerRate(t *testing.T) {
	c := newSystem(t).admin()
	line := object{"description": "Pen", "quantity": 1, "unitPrice": 0.33, "taxRate": 20} // 0.066 each
	other := object{"description": "Book", "quantity": 1, "unitPrice": 10, "taxRate": 9}
	invoice := c.do(201, "POST", "/invoices", object{"clientId": c.client("Acme"), "items": []object{line, line, line, line, other}})
	assert.EqualValues(t, 1.16, invoice["tax"], "0.26 + 0.90, and not 4 × 0.07 + 0.90")
	assert.Len(t, invoice["vatBreakdown"], 2)
	assert.Equal(t, "EUR", invoice["currency"])
	path := "/invoices/" + invoice["id"].(string)
	c.do(200, "PATCH", path, object{"status": "sent"})
	c.saveXML(path, "rates")
}

func TestInvoiceIsRefusedUntilComplete(t *testing.T) {
	s := newSystem(t)
	c := s.as(s.tenant, "admin", "*")
	refused := func(client string, item object, message string) {
		t.Helper()
		response := c.send("PATCH", c.draft(client, item), object{"status": "sent"})
		assert.Equal(t, 409, response.Code)
		assert.Contains(t, response.Body.String(), message)
	}
	full := c.buyer("Full", "BG", "BG123456789")
	refused(full, object{"taxRate": 20}, "company details")
	company := testCompany()
	delete(company, "vatNumber")
	c.do(200, "PUT", "/invoices/company", company)
	refused(full, object{"taxRate": 20}, "VAT number of your company")
	c.do(200, "PUT", "/invoices/company", testCompany())
	bare := c.do(201, "POST", "/clients", object{"name": "Bare", "email": "bare@example.com"})["id"].(string)
	refused(bare, object{"taxRate": 20}, "billing address of the client; set the country")
	refused(full, object{}, "item 1 has no VAT")
	refused(full, object{"vatCategory": "E"}, "state the legal reason")
	refused(full, object{"vatCategory": "K"}, "another EU country")
	refused(full, object{"vatCategory": "G"}, "outside the EU")
	refused(c.client("No VAT"), object{"vatCategory": "AE"}, "reverse charge needs it")
	invalid := object{"clientId": full, "items": []object{{"description": "X", "quantity": 1, "unitPrice": 1, "taxRate": 20, "vatCategory": "AE"}}}
	assert.Equal(t, 400, c.send("POST", "/invoices", invalid).Code)

	for field, value := range map[string]interface{}{"vatNumber": "BG12", "iban": "BG80BNBG96611020345679", "bic": "X", "electronicAddress": "BG1", "numbering": "random", "name": " "} {
		company := testCompany()
		company[field] = value
		assert.Equal(t, 400, c.send("PUT", "/invoices/company", company).Code, field)
	}
	assert.Equal(t, 400, c.send("PATCH", "/clients/"+full, object{"vatNumber": "DE1"}).Code)
	clerk := s.as(s.tenant, "clerk", "invoice:read", "invoice:write")
	assert.Equal(t, "BG123456789", clerk.do(200, "GET", "/invoices/company", nil)["vatNumber"])
	assert.Equal(t, 403, clerk.send("PUT", "/invoices/company", testCompany()).Code, "it holds the bank account")
}

func TestInvoiceNumbersHaveNoGaps(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Acme")
	paths := make([]string, 12)
	for i := range paths {
		paths[i] = c.draft(client, object{"taxRate": 20})
	}
	c.do(204, "DELETE", paths[0], nil)
	numbers := make(chan string, 2*len(paths))
	for _, path := range append(paths[1:], paths[1:]...) { // each is sent twice at once
		go func() {
			response := c.send("PATCH", path, object{"status": "sent"})
			numbers <- response.Result().Status
		}()
	}
	for range 2 * len(paths[1:]) {
		<-numbers
	}
	var got []string
	for _, one := range c.list("/invoices?pageSize=100") {
		got = append(got, one.(object)["invoiceNumber"].(string))
	}
	slices.Sort(got)
	require.Len(t, got, 11)
	assert.Equal(t, "INV-2026-00001", got[0])
	assert.Equal(t, "INV-2026-00011", got[10])

	company := testCompany()
	company["numbering"] = "continuous"
	c.do(200, "PUT", "/invoices/company", company)
	path := c.draft(client, object{"taxRate": 20})
	assert.Equal(t, "0000000001", c.do(200, "PATCH", path, object{"status": "sent"})["invoiceNumber"])
	assert.Equal(t, "0000000002", c.do(201, "POST", path+"/credit-note", object{"reason": "Mistake"})["invoiceNumber"], "one series")
}

func TestCreditNotes(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Acme")
	path := c.draft(client, object{"unitPrice": 10, "discount": 1, "taxRate": 20}) // 3 × 10 − 1 = 29, with VAT 34.80
	assert.Equal(t, 409, c.send("POST", path+"/credit-note", object{"reason": "Draft"}).Code)
	sent := c.do(200, "PATCH", path, object{"status": "sent"})
	line := sent["items"].([]interface{})[0].(object)["id"]
	credit := func(quantity float64) object {
		return object{"reason": "Damaged", "items": []object{{"lineId": line, "quantity": quantity}}}
	}
	assert.Equal(t, 400, c.send("POST", path+"/credit-note", object{}).Code, "a reason is required")
	assert.Equal(t, 409, c.send("POST", path+"/credit-note", credit(4)).Code)
	assert.Equal(t, 400, c.send("POST", path+"/credit-note", object{"reason": "X", "items": []object{{"lineId": uuid.NewString(), "quantity": 1}}}).Code)

	note := c.do(201, "POST", path+"/credit-note", credit(1)) // 10 − 0.33 = 9.67, with VAT 11.60
	assert.EqualValues(t, 11.6, note["total"])
	assert.Equal(t, "credit_note", note["type"])
	assert.True(t, strings.HasPrefix(note["invoiceNumber"].(string), "CN-"))
	assert.EqualValues(t, 23.2, c.do(200, "GET", path, nil)["amountDue"])
	id := strings.TrimPrefix(path, "/invoices/")
	assert.Equal(t, 400, c.send("POST", "/payments", object{"invoiceId": id, "amount": 24, "method": "cash"}).Code, "more than is left")
	assert.Equal(t, 409, c.send("POST", "/payments", object{"invoiceId": note["id"], "amount": 1, "method": "cash"}).Code)
	assert.Equal(t, 409, c.send("POST", "/invoices/"+note["id"].(string)+"/credit-note", object{"reason": "X"}).Code)
	assert.EqualValues(t, 23.2, c.do(200, "GET", "/clients/"+client, nil)["currentBalance"])
	stats := c.do(200, "GET", "/invoices/stats", nil)
	assert.EqualValues(t, 1, stats["total"])
	assert.EqualValues(t, 23.2, stats["totalAmount"])

	payment := c.do(201, "POST", "/payments", object{"invoiceId": id, "amount": 23.2, "method": "cash"})["id"].(string)
	assert.Equal(t, "paid", c.do(200, "GET", path, nil)["status"])
	c.do(201, "POST", path+"/credit-note", object{"reason": "The rest"})
	after := c.do(200, "GET", path, nil)
	assert.EqualValues(t, -23.2, after["amountDue"], "the client is owed a refund")
	c.do(200, "POST", "/payments/"+payment+"/refund", object{"amount": 23.2, "reason": "Credited"})
	after = c.do(200, "GET", path, nil)
	assert.Equal(t, "credited", after["status"])
	assert.EqualValues(t, 0, after["amountDue"])
	assert.Equal(t, 409, c.send("POST", path+"/credit-note", object{"reason": "Again"}).Code)
	assert.Len(t, c.list("/invoices?type=credit_note&correctsId="+id), 2)
	history := c.list("/clients/" + client + "/credit-history")
	assert.EqualValues(t, 0, history[0].(object)["balance"])
}

func TestIssuedInvoiceKeepsItsParties(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Old Name")
	path := c.draft(client, object{"taxRate": 20})
	c.do(200, "PATCH", path, object{"status": "sent"})
	c.do(200, "PATCH", "/clients/"+client, object{"name": "New Name"})
	assert.Equal(t, "Old Name", c.do(200, "GET", path, nil)["buyer"].(object)["name"])
	assert.Equal(t, 409, c.send("PATCH", path, object{"notes": "changed"}).Code)
}

// Drafts used to get their final number at once and had no VAT category.
func TestInvoicesFromBeforeVATCategories(t *testing.T) {
	c := newSystem(t).admin()
	client := c.client("Acme")
	ctx := context.Background()
	_, err := c.db.Collection("counters").InsertOne(ctx, bson.M{"_id": c.tenant.String() + ":invoice-2026", "sequence": 7})
	require.NoError(t, err)
	old := c.draft(client, object{"taxRate": 20})
	_, err = c.db.Collection("invoices").UpdateOne(ctx, bson.M{"_id": strings.TrimPrefix(old, "/invoices/")}, bson.M{
		"$set":   bson.M{"invoiceNumber": "INV-2026-00007"},
		"$unset": bson.M{"vatBreakdown": "", "lines.0.vatCategory": "", "lines.0.unitCode": "", "lines.0.creditedQuantity": "", "creditedTotal": "", "exchangeRate": ""}})
	require.NoError(t, err)
	assert.Equal(t, 200, c.send("GET", old+"/pdf", nil).Code)
	sent := c.do(200, "PATCH", old, object{"status": "sent"})
	assert.Equal(t, "INV-2026-00007", sent["invoiceNumber"], "it keeps its number")
	assert.Equal(t, "S", sent["vatBreakdown"].([]interface{})[0].(object)["category"])
	c.saveXML(old, "old-draft")
	next := c.draft(client, object{"taxRate": 20})
	assert.Equal(t, "INV-2026-00008", c.do(200, "PATCH", next, object{"status": "sent"})["invoiceNumber"])

	// One that was already sent has no copy of the parties
	_, err = c.db.Collection("invoices").UpdateOne(ctx, bson.M{"_id": strings.TrimPrefix(next, "/invoices/")}, bson.M{"$unset": bson.M{"seller": "", "buyer": "", "vatBreakdown": ""}})
	require.NoError(t, err)
	assert.Equal(t, 409, c.send("GET", next+"/xml", nil).Code)
	assert.Equal(t, 200, c.send("GET", next+"/pdf", nil).Code)
	c.do(201, "POST", next+"/credit-note", object{"reason": "Mistake"})
	assert.Equal(t, "credited", c.do(200, "GET", next, nil)["status"])
}
