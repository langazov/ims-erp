package api_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

// team is a company with two developers on projects for the same client.
type team struct {
	admin, ann, bob      *caller
	client               string
	developer, lead      string
	web, app             string
	yesterday, dayBefore string
}

func newTeam(t *testing.T) *team {
	t.Helper()
	s := newSystem(t)
	d := &team{admin: s.admin(), ann: s.as(s.tenant, "user", "*:read", "time:write"), bob: s.as(s.tenant, "user", "*:read", "time:write")}
	d.client = d.admin.client("Acme")
	d.developer = d.admin.do(201, "POST", "/time/positions", object{"name": "Developer", "rate": 50})["id"].(string)
	d.lead = d.admin.do(201, "POST", "/time/positions", object{"name": "Team Lead", "rate": 80})["id"].(string)
	d.web = d.project("Web", object{"purchaseOrder": "PO-7", "members": []object{d.member(d.ann, d.developer, 60), d.member(d.ann, d.lead, 90), d.member(d.bob, d.developer, 55.5)}})
	d.app = d.project("App", object{"purchaseOrder": "PO-7", "members": []object{d.member(d.ann, d.developer, 70)}})
	now := time.Now().UTC()
	d.yesterday, d.dayBefore = now.AddDate(0, 0, -1).Format(time.DateOnly), now.AddDate(0, 0, -2).Format(time.DateOnly)
	return d
}

func (d *team) member(c *caller, position string, rate float64) object {
	return object{"userId": c.id, "positionId": position, "rate": rate}
}

func (d *team) project(name string, extra object) string {
	body := object{"name": name, "clientId": d.client}
	for key, value := range extra {
		body[key] = value
	}
	return d.admin.do(201, "POST", "/time/projects", body)["id"].(string)
}

func (c *caller) logTime(project, position, date string, minutes int, extra ...object) string {
	c.t.Helper()
	body := object{"projectId": project, "positionId": position, "date": date, "minutes": minutes}
	for _, more := range extra {
		for key, value := range more {
			body[key] = value
		}
	}
	return c.do(201, "POST", "/time/entries", body)["id"].(string)
}

func (c *caller) step(status int, action string, ids ...string) object {
	c.t.Helper()
	return c.do(status, "POST", "/time/entries/status", object{"ids": ids, "action": action, "reason": "Wrong day"})
}

func (d *team) approved(ids ...string) {
	d.admin.step(200, "submit", ids...)
	d.admin.step(200, "approve", ids...)
}

func TestPositions(t *testing.T) {
	d := newTeam(t)
	assert.Equal(t, 409, d.admin.send("POST", "/time/positions", object{"name": " team  LEAD ", "rate": 1}).Code)
	assert.Equal(t, 400, d.admin.send("POST", "/time/positions", object{"name": "", "rate": 1}).Code)
	assert.Equal(t, 400, d.admin.send("POST", "/time/positions", object{"name": "Tester", "rate": -1}).Code)
	assert.Equal(t, 403, d.ann.send("POST", "/time/positions", object{"name": "Boss", "rate": 1}).Code)
	assert.EqualValues(t, 85, d.admin.do(200, "PATCH", "/time/positions/"+d.lead, object{"rate": 85})["rate"])
	assert.Equal(t, 409, d.admin.send("PATCH", "/time/positions/"+d.lead, object{"name": "developer"}).Code)
	assert.Equal(t, 409, d.admin.send("DELETE", "/time/positions/"+d.lead, nil).Code, "in use")
	unused := d.admin.do(201, "POST", "/time/positions", object{"name": "Tester"})["id"].(string)
	assert.Equal(t, 204, d.admin.send("DELETE", "/time/positions/"+unused, nil).Code)

	positions := d.ann.list("/time/positions")
	require.Len(t, positions, 2)
	assert.NotContains(t, positions[0], "rate", "rates are confidential")
}

func TestProjects(t *testing.T) {
	d := newTeam(t)
	web := "/time/projects/" + d.web
	assert.Len(t, d.admin.do(200, "GET", web, nil)["members"], 3)
	people := d.admin.list("/time/people")
	assert.Len(t, people, 3)
	assert.Equal(t, 403, d.ann.send("GET", "/time/people", nil).Code)

	// Members see their own positions, without rates
	mine := d.ann.do(200, "GET", web, nil)
	require.Len(t, mine["members"], 2)
	assert.NotContains(t, d.ann.send("GET", "/time/projects", nil).Body.String(), `"rate"`)
	assert.Len(t, d.bob.list("/time/projects"), 1)
	assert.Equal(t, 404, d.bob.send("GET", "/time/projects/"+d.app, nil).Code)
	assert.Equal(t, 403, d.ann.send("PATCH", web, object{"name": "Mine"}).Code)
	other := d.admin.as(uuid.New(), "admin", "*")
	assert.Equal(t, 404, other.send("GET", web, nil).Code)
	assert.Equal(t, 404, other.send("PATCH", web, object{"name": "Mine"}).Code)

	for name, change := range map[string]object{
		"twice in a position": {"members": []object{d.member(d.ann, d.developer, 1), d.member(d.ann, d.developer, 2)}},
		"unknown user":        {"members": []object{{"userId": uuid.New(), "positionId": d.developer, "rate": 1}}},
		"user of others":      {"members": []object{{"userId": other.id, "positionId": d.developer, "rate": 1}}},
		"no rate":             {"members": []object{{"userId": d.bob.id, "positionId": d.lead}}},
		"negative rate":       {"members": []object{d.member(d.bob, d.lead, -1)}},
		"status":              {"status": "gone"},
		"currency":            {"currency": "EURO"},
		"name":                {"name": " "},
	} {
		assert.Equal(t, 400, d.admin.send("PATCH", web, change).Code, name)
	}
	assert.Equal(t, 404, d.admin.send("PATCH", web, object{"members": []object{{"userId": d.bob.id, "positionId": uuid.New(), "rate": 1}}}).Code)
	assert.Equal(t, 400, d.admin.send("POST", "/time/projects", object{"name": "X"}).Code)

	entry := d.bob.logTime(d.web, d.developer, d.yesterday, 60)
	assert.Equal(t, 409, d.admin.send("PATCH", web, object{"members": []object{}}).Code, "time that is not approved")
	assert.Equal(t, 409, d.admin.send("DELETE", web, nil).Code)
	d.admin.do(200, "PATCH", web, object{"currency": "USD"})
	d.approved(entry)
	assert.Equal(t, 409, d.admin.send("PATCH", web, object{"currency": "EUR"}).Code)
	d.admin.do(200, "PATCH", web, object{"members": []object{}, "status": "archived"})
	assert.Equal(t, 204, d.admin.send("DELETE", "/time/projects/"+d.app, nil).Code)
	assert.Equal(t, 409, d.admin.send("DELETE", "/clients/"+d.client, nil).Code, "the client has a project")

	target := d.admin.client("Acme Group")
	d.admin.do(200, "POST", "/clients/merge", object{"targetId": target, "sourceIds": []string{d.client}})
	assert.Equal(t, target, d.admin.do(200, "GET", web, nil)["clientId"])
}

func TestTimeEntries(t *testing.T) {
	d := newTeam(t)
	id := d.ann.logTime(d.web, d.lead, d.yesterday, 90, object{"description": " Planning "})
	entry := d.ann.list("/time/entries")[0].(object)
	assert.Equal(t, "Planning", entry["description"])
	assert.Equal(t, "Team Lead", entry["positionName"])
	assert.Equal(t, d.yesterday, entry["date"])
	assert.Equal(t, "draft", entry["status"])

	send := func(c *caller, change object) int {
		body := object{"projectId": d.web, "positionId": d.developer, "date": d.yesterday, "minutes": 60}
		for key, value := range change {
			body[key] = value
		}
		return c.send("POST", "/time/entries", body).Code
	}
	assert.Equal(t, 409, send(d.bob, object{"positionId": d.lead}), "not in this position")
	assert.Equal(t, 409, send(d.bob, object{"projectId": d.app}), "not on this project")
	assert.Equal(t, 403, send(d.bob, object{"userId": d.ann.id}), "for someone else")
	assert.Equal(t, 201, send(d.admin, object{"userId": d.bob.id}))
	assert.Equal(t, 400, send(d.ann, object{"minutes": 0}))
	assert.Equal(t, 400, send(d.ann, object{"minutes": 1441}))
	assert.Equal(t, 409, send(d.ann, object{"minutes": 1351}), "25 hours in a day")
	assert.Equal(t, 400, send(d.ann, object{"date": time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)}))
	assert.Equal(t, 400, send(d.ann, object{"date": ""}))
	assert.Equal(t, 403, send(d.admin.as(d.admin.tenant, "viewer", "*:read"), nil))

	assert.Equal(t, 404, d.bob.send("PATCH", "/time/entries/"+id, object{"minutes": 1}).Code)
	assert.Equal(t, 404, d.bob.send("DELETE", "/time/entries/"+id, nil).Code)
	assert.Len(t, d.bob.list("/time/entries?userId="+d.ann.id), 1, "the filter cannot show the time of others")
	assert.Len(t, d.admin.list("/time/entries"), 2)
	assert.Equal(t, 409, d.bob.send("POST", "/time/entries/status", object{"ids": []string{id}, "action": "submit"}).Code)
	d.ann.do(200, "PATCH", "/time/entries/"+id, object{"minutes": 120})

	d.ann.step(200, "submit", id)
	assert.Equal(t, 409, d.ann.send("PATCH", "/time/entries/"+id, object{"minutes": 1}).Code)
	d.ann.step(200, "withdraw", id)
	d.ann.step(200, "submit", id)
	assert.Equal(t, 403, d.ann.send("POST", "/time/entries/status", object{"ids": []string{id}, "action": "approve"}).Code)
	assert.Equal(t, 400, d.admin.send("POST", "/time/entries/status", object{"ids": []string{id}, "action": "reject"}).Code, "no reason")
	d.admin.step(200, "reject", id)
	rejected := d.ann.list("/time/entries?status=rejected")[0].(object)
	assert.Equal(t, "Wrong day", rejected["rejectReason"])
	d.ann.do(200, "PATCH", "/time/entries/"+id, object{"date": d.dayBefore})
	d.approved(id)
	assert.Equal(t, 409, d.admin.send("DELETE", "/time/entries/"+id, nil).Code)

	// The rate is fixed on approval
	d.admin.do(200, "PATCH", "/time/projects/"+d.web, object{"members": []object{d.member(d.ann, d.lead, 100), d.member(d.bob, d.developer, 55.5)}})
	path := "/time/entries?dateTo=" + d.dayBefore
	assert.EqualValues(t, 90, d.admin.list(path)[0].(object)["rate"])
	assert.NotContains(t, d.ann.list(path)[0], "rate")
	d.admin.step(200, "reopen", id)
	d.admin.step(200, "approve", id)
	assert.EqualValues(t, 100, d.admin.list(path)[0].(object)["rate"])
	assert.Equal(t, 409, d.admin.send("POST", "/time/entries/status", object{"ids": []string{id}, "action": "approve"}).Code, "twice")
	assert.Equal(t, 400, d.admin.send("POST", "/time/entries/status", object{"ids": []string{id}, "action": "pay"}).Code)
	assert.Equal(t, 400, d.admin.send("POST", "/time/entries/status", object{"ids": []string{}, "action": "approve"}).Code)

	d.admin.do(200, "PATCH", "/time/projects/"+d.web, object{"status": "archived"})
	assert.Equal(t, 409, send(d.bob, nil), "archived")
}

func TestTimer(t *testing.T) {
	d := newTeam(t)
	day := object{"date": time.Now().UTC().Format(time.DateOnly)}
	assert.Equal(t, 204, d.ann.send("GET", "/time/timer", nil).Code)
	assert.Equal(t, 404, d.ann.send("POST", "/time/timer/stop", day).Code)
	start := object{"projectId": d.web, "positionId": d.developer, "description": "Login"}
	assert.Equal(t, 409, d.bob.send("POST", "/time/timer", object{"projectId": d.app, "positionId": d.developer}).Code)
	d.ann.do(201, "POST", "/time/timer", start)
	assert.Equal(t, 409, d.ann.send("POST", "/time/timer", start).Code)
	assert.Equal(t, d.web, d.ann.do(200, "GET", "/time/timer", nil)["projectId"])
	assert.Equal(t, 204, d.bob.send("GET", "/time/timer", nil).Code)

	ran := func(for_ time.Duration) {
		_, err := d.ann.db.Collection("timers").UpdateOne(context.Background(), bson.M{"userId": d.ann.id}, bson.M{"$set": bson.M{"startedAt": time.Now().Add(-for_)}})
		require.NoError(t, err)
	}
	ran(25 * time.Hour)
	assert.Equal(t, 409, d.ann.send("POST", "/time/timer/stop", day).Code)
	ran(95 * time.Minute)
	entry := d.ann.do(201, "POST", "/time/timer/stop", object{"date": day["date"], "description": "Login page"})
	assert.EqualValues(t, 95, entry["minutes"])
	assert.Equal(t, "Login page", entry["description"])
	assert.Equal(t, 204, d.ann.send("GET", "/time/timer", nil).Code)

	d.ann.do(201, "POST", "/time/timer", start)
	assert.Equal(t, 204, d.ann.send("DELETE", "/time/timer", nil).Code)
	assert.Len(t, d.ann.list("/time/entries"), 1)
}

func TestTimeInvoice(t *testing.T) {
	d := newTeam(t)
	first := d.ann.logTime(d.web, d.developer, d.dayBefore, 100)
	lead := d.ann.logTime(d.web, d.lead, d.yesterday, 30)
	bobs := d.bob.logTime(d.web, d.developer, d.yesterday, 120)
	app := d.ann.logTime(d.app, d.developer, d.yesterday, 60)
	internal := d.ann.logTime(d.web, d.developer, d.yesterday, 45, object{"billable": false})
	d.approved(first, lead, bobs, app, internal)
	d.bob.logTime(d.web, d.developer, d.yesterday, 15) // not approved

	unbilled := d.admin.do(200, "GET", "/time/unbilled", nil)["projects"].([]interface{})
	require.Len(t, unbilled, 2)
	web := unbilled[1].(object)
	assert.EqualValues(t, 250, web["minutes"])
	assert.EqualValues(t, 15, web["pendingMinutes"])
	assert.EqualValues(t, 256, web["value"], "100 + 45 + 111")

	input := object{"projectIds": []string{d.web, d.app}, "taxRate": 20, "groupBy": "position"}
	preview := d.admin.do(200, "POST", "/time/invoices/preview", input)
	assert.Len(t, preview["lines"], 4)
	assert.EqualValues(t, 15, preview["pendingMinutes"])
	assert.EqualValues(t, 326.2, preview["subtotal"], "70 + 1.67 x 60 + 111 + 45")
	assert.Equal(t, 403, d.ann.send("POST", "/time/invoices/preview", input).Code)
	assert.Equal(t, 403, d.admin.as(d.admin.tenant, "clerk", "invoice:write", "time:write").send("POST", "/time/invoices", input).Code)

	for name, change := range map[string]object{"grouping": {"groupBy": "week"}, "tax": {"taxRate": 101}, "no projects": {"projectIds": []string{}}, "date": {"dateFrom": "x"}} {
		body := object{"projectIds": []string{d.web}}
		for key, value := range change {
			body[key] = value
		}
		assert.Equal(t, 400, d.admin.send("POST", "/time/invoices", body).Code, name)
	}
	assert.Equal(t, 409, d.admin.send("POST", "/time/invoices", object{"projectIds": []string{d.web}, "dateTo": "2020-01-01"}).Code, "nothing to invoice")
	dollars := d.project("US", object{"currency": "USD"})
	assert.Equal(t, 400, d.admin.send("POST", "/time/invoices", object{"projectIds": []string{d.web, dollars}}).Code)
	assert.Equal(t, 404, d.admin.send("POST", "/time/invoices", object{"projectIds": []string{uuid.NewString()}}).Code)

	invoice := d.admin.do(201, "POST", "/time/invoices", input)
	path := "/invoices/" + invoice["id"].(string)
	assert.Equal(t, preview["total"], invoice["total"])
	assert.Equal(t, "PO-7", invoice["purchaseOrder"])
	assert.True(t, strings.HasPrefix(invoice["supplyDate"].(string), d.yesterday))
	line := invoice["items"].([]interface{})[0].(object)
	assert.Equal(t, "HUR", line["unitCode"])
	assert.Equal(t, "App: Developer, "+d.yesterday, line["description"])
	assert.Equal(t, 409, d.admin.send("POST", "/time/invoices", input).Code, "already invoiced")
	assert.Equal(t, 409, d.admin.send("POST", "/time/entries/status", object{"ids": []string{first}, "action": "reopen"}).Code)

	// A deleted or cancelled draft gives the time back
	assert.Equal(t, 204, d.admin.send("DELETE", path, nil).Code)
	path = "/invoices/" + d.admin.do(201, "POST", "/time/invoices", input)["id"].(string)
	d.admin.do(200, "PATCH", path, object{"status": "cancelled"})

	// A sent invoice has to be credited before its time can be billed again
	id := d.admin.do(201, "POST", "/time/invoices", input)["id"].(string)
	d.admin.do(200, "PATCH", "/invoices/"+id, object{"status": "sent"})
	assert.Equal(t, 409, d.admin.send("POST", "/time/invoices/"+id+"/release", nil).Code)
	d.admin.do(201, "POST", "/invoices/"+id+"/credit-note", object{"reason": "Wrong rate"})
	releasable := d.admin.do(200, "GET", "/time/unbilled", nil)["releasable"].([]interface{})
	require.Len(t, releasable, 1)
	assert.EqualValues(t, 310, releasable[0].(object)["minutes"])
	assert.Equal(t, 204, d.admin.send("POST", "/time/invoices/"+id+"/release", nil).Code)
	assert.EqualValues(t, 250, d.admin.do(200, "GET", "/time/unbilled", nil)["projects"].([]interface{})[1].(object)["minutes"])
}

func TestTimeIsInvoicedOnce(t *testing.T) {
	d := newTeam(t)
	for range 20 {
		d.approved(d.ann.logTime(d.web, d.developer, d.yesterday, 30))
	}
	var created atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if d.admin.send("POST", "/time/invoices", object{"projectIds": []string{d.web}, "taxRate": 20}).Code == 201 {
				created.Add(1)
			}
		})
	}
	wg.Wait()
	total := 0.0
	for _, invoice := range d.admin.list("/invoices") {
		total += invoice.(object)["subtotal"].(float64)
	}
	assert.EqualValues(t, 600, total, "%d invoices", created.Load())
}

func TestAbandonedInvoiceTime(t *testing.T) {
	d := newTeam(t)
	id := d.ann.logTime(d.web, d.developer, d.yesterday, 30)
	d.approved(id)
	lost := uuid.NewString()
	set := func(at time.Time) {
		_, err := d.admin.db.Collection("time_entries").UpdateOne(context.Background(), bson.M{"_id": id}, bson.M{"$set": bson.M{"invoiceId": lost, "invoicedAt": at}})
		require.NoError(t, err)
	}
	set(time.Now())
	assert.Equal(t, 409, d.admin.send("POST", "/time/invoices/"+lost+"/release", nil).Code, "it may be on its way")
	set(time.Now().Add(-time.Hour))
	assert.Equal(t, 204, d.admin.send("POST", "/time/invoices/"+lost+"/release", nil).Code)
}

func TestTimeReport(t *testing.T) {
	d := newTeam(t)
	d.approved(d.ann.logTime(d.web, d.developer, d.dayBefore, 60), d.ann.logTime(d.web, d.lead, d.yesterday, 120), d.bob.logTime(d.web, d.developer, d.yesterday, 60))
	d.admin.do(201, "POST", "/time/invoices", object{"projectIds": []string{d.web}, "dateTo": d.dayBefore, "taxRate": 20})
	d.ann.logTime(d.app, d.developer, d.yesterday, 30, object{"billable": false})

	report := d.admin.do(200, "GET", "/time/report", nil)
	total := report["total"].(object)
	assert.EqualValues(t, 270, total["minutes"])
	assert.EqualValues(t, 240, total["billableMinutes"])
	assert.EqualValues(t, 240, total["approvedMinutes"])
	assert.EqualValues(t, 60, total["invoicedMinutes"])
	assert.EqualValues(t, 295.5, total["value"].(object)["EUR"], "60 + 180 + 55.5")
	assert.EqualValues(t, 60, total["invoiced"].(object)["EUR"])
	developers := report["developers"].([]interface{})
	require.Len(t, developers, 2)
	ann := developers[0].(object)
	assert.EqualValues(t, 210, ann["minutes"])
	assert.EqualValues(t, 2, ann["days"])
	assert.Len(t, ann["projects"], 2)
	positions := ann["positions"].([]interface{})
	require.Len(t, positions, 2)
	assert.Equal(t, "Team Lead", positions[0].(object)["name"])
	assert.EqualValues(t, 180, positions[0].(object)["value"].(object)["EUR"])
	days := report["days"].([]interface{})
	require.Len(t, days, 2)
	assert.EqualValues(t, 210, days[1].(object)["minutes"])
	assert.EqualValues(t, 180, days[1].(object)["billableMinutes"])

	assert.EqualValues(t, 60, d.admin.do(200, "GET", "/time/report?dateTo="+d.dayBefore, nil)["total"].(object)["minutes"])
	assert.EqualValues(t, 30, d.admin.do(200, "GET", "/time/report?projectId="+d.app, nil)["total"].(object)["minutes"])
	raw := d.bob.send("GET", "/time/report?userId="+d.ann.id, nil).Body.Bytes()
	var own object
	require.NoError(t, json.Unmarshal(raw, &own))
	assert.Len(t, own["developers"], 1)
	assert.EqualValues(t, 60, own["total"].(object)["minutes"])
	assert.NotContains(t, string(raw), "EUR", "no amounts")
}
