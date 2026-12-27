package api_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (d *team) summary(project string) object {
	return d.admin.do(200, "GET", "/time/projects/"+project+"/summary", nil)
}

func (d *team) order(extra object) string {
	body := object{"clientId": d.client, "taxRate": 20, "items": []object{{"productName": "Licence", "quantity": 2, "unitPrice": 100}}}
	for key, value := range extra {
		body[key] = value
	}
	return "/orders/" + d.admin.do(201, "POST", "/orders", body)["id"].(string)
}

func TestProjectOrders(t *testing.T) {
	d := newTeam(t)
	order := d.order(object{"projectId": d.web})
	loose := d.order(nil)
	assert.Equal(t, "Web", d.admin.do(200, "GET", order, nil)["projectName"])
	assert.Len(t, d.admin.list("/orders?projectId="+d.web), 1)
	assert.Equal(t, "", d.admin.do(200, "GET", loose, nil)["projectName"])

	foreign := d.admin.do(201, "POST", "/time/projects", object{"name": "Other", "clientId": d.admin.client("Other")})["id"].(string)
	assert.Equal(t, 400, d.admin.send("PUT", loose+"/project", object{"projectId": foreign}).Code, "another client")
	assert.Equal(t, 400, d.admin.send("POST", "/orders", object{"clientId": d.client, "projectId": foreign, "items": []object{{"productName": "X", "quantity": 1, "unitPrice": 1}}}).Code)
	assert.Equal(t, 404, d.admin.send("PUT", loose+"/project", object{"projectId": uuid.New()}).Code)
	seller := d.admin.as(d.admin.tenant, "seller", "order:write", "invoice:write", "purchase:write")
	assert.Equal(t, 404, seller.send("PUT", loose+"/project", object{"projectId": d.web}).Code, "not a member")
	assert.Equal(t, 403, d.ann.send("PUT", loose+"/project", object{"projectId": d.web}).Code)
	other := d.admin.as(uuid.New(), "admin", "*")
	assert.Equal(t, 404, other.send("PUT", loose+"/project", object{"projectId": nil}).Code)

	// The invoice of an order is for its project, and moves with the order
	d.admin.do(200, "PATCH", order, object{"status": "confirmed"})
	invoice := "/invoices/" + d.admin.do(201, "POST", order+"/invoice", nil)["id"].(string)
	projects := func() []interface{} { return d.admin.do(200, "GET", invoice, nil)["projects"].([]interface{}) }
	require.Len(t, projects(), 1)
	assert.Equal(t, "Web", projects()[0].(object)["name"])
	assert.Equal(t, "App", d.admin.do(200, "PUT", order+"/project", object{"projectId": d.app})["projectName"])
	assert.Equal(t, "App", projects()[0].(object)["name"])
	assert.Nil(t, d.admin.do(200, "PUT", order+"/project", object{"projectId": nil})["projectId"])
	assert.Empty(t, projects())

	d.admin.do(200, "PUT", order+"/project", object{"projectId": d.app})
	assert.Equal(t, 409, d.admin.send("DELETE", "/time/projects/"+d.app, nil).Code, "it has an order")
	assert.Equal(t, 409, d.admin.send("PATCH", "/time/projects/"+d.app, object{"clientId": d.admin.client("New")}).Code)
	found := d.admin.list("/search?q=App")
	assert.Contains(t, found[len(found)-1].(object)["url"], "/time/projects/")
	assert.Empty(t, d.bob.as(d.admin.tenant, "user", "time:read").list("/search?q=App"), "not a member")
}

func TestProjectSummary(t *testing.T) {
	d := newTeam(t)
	d.admin.do(200, "PUT", "/invoices/company", testCompany())
	d.order(object{"projectId": d.web})
	d.admin.do(200, "PATCH", d.order(object{"projectId": d.web}), object{"status": "cancelled"})

	// One invoice for the time of two projects counts for each with its own lines
	d.approved(d.ann.logTime(d.web, d.lead, d.yesterday, 60), d.ann.logTime(d.app, d.developer, d.yesterday, 60))
	d.approved(d.ann.logTime(d.web, d.developer, d.yesterday, 30))
	timed := d.admin.do(201, "POST", "/time/invoices", object{"projectIds": []string{d.web, d.app}, "taxRate": 20})
	path := "/invoices/" + timed["id"].(string)
	assert.Len(t, timed["projects"], 2)
	assert.EqualValues(t, 120, d.summary(d.web)["drafts"].(object)["EUR"], "90 + 30")
	assert.EqualValues(t, 70, d.summary(d.app)["drafts"].(object)["EUR"])
	assert.Equal(t, 409, d.admin.send("PUT", path+"/project", object{"projectId": d.app}).Code, "charges time")
	d.admin.do(200, "PATCH", path, object{"status": "sent"})
	d.approved(d.ann.logTime(d.web, d.developer, d.yesterday, 120))

	// Another invoice, linked after it was sent, and partly credited
	sent := d.admin.do(201, "POST", "/invoices", object{"clientId": d.client, "items": []object{{"description": "Hosting", "quantity": 4, "unitPrice": 25, "taxRate": 20}}})
	other := "/invoices/" + sent["id"].(string)
	line := sent["items"].([]interface{})[0].(object)["id"].(string)
	d.admin.do(200, "PATCH", other, object{"status": "sent"})
	note := d.admin.do(201, "POST", other+"/credit-note", object{"reason": "One less", "items": []object{{"lineId": line, "quantity": 1}}})
	d.admin.do(200, "PUT", other+"/project", object{"projectId": d.web})
	require.Len(t, d.admin.do(200, "GET", "/invoices/"+note["id"].(string), nil)["projects"], 1, "the credit note goes along")

	// Bills count as cost when they are approved
	supplier := d.admin.do(201, "POST", "/suppliers", object{"name": "Cloud Ltd"})["id"]
	bill := d.admin.do(201, "POST", "/bills", object{"supplierId": supplier, "number": "C-1", "issueDate": d.yesterday, "currency": "EUR", "projectId": d.web,
		"vatBreakdown": []object{{"rate": 20, "taxable": 40, "tax": 8}}})
	assert.Equal(t, "Web", bill["projectName"])
	assert.Empty(t, d.summary(d.web)["costs"])
	d.admin.do(200, "POST", "/bills/"+bill["id"].(string)+"/approve", object{"confirm": true})
	assert.Len(t, d.admin.list("/bills?projectId="+d.web), 1)

	summary := d.summary(d.web)
	assert.Len(t, summary["orders"], 2)
	assert.Len(t, summary["invoices"], 3)
	assert.EqualValues(t, 200, summary["ordered"].(object)["USD"], "without VAT and the cancelled order")
	assert.EqualValues(t, 195, summary["invoiced"].(object)["EUR"], "120 + 100 - 25")
	assert.EqualValues(t, 120, summary["unbilled"].(object)["EUR"])
	assert.EqualValues(t, 40, summary["costs"].(object)["EUR"])
	assert.EqualValues(t, 155, summary["balance"].(object)["EUR"])
	assert.EqualValues(t, 210, summary["time"].(object)["minutes"])

	// The project of a bill can change after approval
	d.admin.do(200, "PUT", "/bills/"+bill["id"].(string)+"/project", object{"projectId": d.app})
	assert.EqualValues(t, 40, d.summary(d.app)["costs"].(object)["EUR"])

	assert.Equal(t, 403, d.ann.send("GET", "/time/projects/"+d.web+"/summary", nil).Code)
	assert.Equal(t, 404, d.admin.as(uuid.New(), "admin", "*").send("GET", "/time/projects/"+d.web+"/summary", nil).Code)
	planner := d.admin.as(d.admin.tenant, "planner", "time:delete").do(200, "GET", "/time/projects/"+d.web+"/summary", nil)
	assert.Nil(t, planner["invoices"], "no permission for invoices")
	assert.Nil(t, planner["balance"])
}

func TestInvoiceItemProjects(t *testing.T) {
	d := newTeam(t)
	item := object{"description": "Work", "quantity": 1, "unitPrice": 10, "taxRate": 20, "projectId": d.web}
	invoice := d.admin.do(201, "POST", "/invoices", object{"clientId": d.client, "items": []object{item}})
	path := "/invoices/" + invoice["id"].(string)
	assert.Len(t, d.admin.list("/invoices?projectId="+d.web), 1)
	assert.Empty(t, d.admin.list("/invoices?projectId="+d.app))
	other := d.admin.client("Other")
	assert.Equal(t, 400, d.admin.send("PATCH", path, object{"clientId": other}).Code, "the project is for the old client")
	assert.Equal(t, 400, d.admin.send("POST", "/invoices", object{"clientId": other, "items": []object{item}}).Code)
	item["projectId"] = nil
	assert.Empty(t, d.admin.do(200, "PATCH", path, object{"clientId": other, "items": []object{item}})["projects"])
	assert.Equal(t, 204, d.admin.send("DELETE", "/time/projects/"+d.web, nil).Code, "nothing uses it any more")
}

func TestFixedPriceProject(t *testing.T) {
	d := newTeam(t)
	d.approved(d.ann.logTime(d.web, d.developer, d.yesterday, 60))
	assert.Equal(t, 400, d.admin.send("PATCH", "/time/projects/"+d.web, object{"billing": "free"}).Code)
	assert.Equal(t, "fixed", d.admin.do(200, "PATCH", "/time/projects/"+d.web, object{"billing": "fixed"})["billing"])
	assert.Empty(t, d.admin.do(200, "GET", "/time/unbilled", nil)["projects"])
	assert.Equal(t, 409, d.admin.send("POST", "/time/invoices", object{"projectIds": []string{d.web}}).Code)
	summary := d.summary(d.web)
	assert.Empty(t, summary["unbilled"])
	assert.EqualValues(t, 60, summary["time"].(object)["value"].(object)["EUR"], "what the time would be worth")
}

func TestTimeNotification(t *testing.T) {
	d := newTeam(t)
	pending := func(c *caller) (found []string) {
		for _, one := range c.list("/notifications") {
			if one.(object)["url"] == "/time/approvals" {
				found = append(found, one.(object)["id"].(string))
			}
		}
		return found
	}
	entry := d.ann.logTime(d.web, d.developer, d.yesterday, 60)
	assert.Empty(t, pending(d.admin))
	d.ann.step(200, "submit", entry)
	assert.Len(t, pending(d.admin), 1)
	assert.Empty(t, pending(d.ann), "only for those who approve")
	d.admin.step(200, "approve", entry)
	assert.Empty(t, pending(d.admin))
}
