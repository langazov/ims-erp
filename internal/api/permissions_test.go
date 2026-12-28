package api_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/httpapi"
)

const refusal = "you do not have permission to do this"

// limited names what each built-in role may not do. The rest it may.
var limited = map[string]func(permission string) bool{
	"admin":   func(string) bool { return false },
	"manager": func(p string) bool { return p == "user:write" || p == "user:delete" || p == "company:write" },
	"user": func(p string) bool {
		switch p {
		case "user:write", "company:write", "payment:refund", "payment:stripe", "purchase:approve", "purchase:pay", "bank:view", "bank:match", "time:approve", "time:manage":
			return true
		}
		return strings.HasSuffix(p, ":delete")
	},
	"viewer": func(p string) bool { return !strings.HasSuffix(p, ":read") && p != "product:cost" },
}

// alsoNeeds names a second permission that the handler of a route asks for.
var alsoNeeds = map[string]string{
	"GET /api/v1/time/people":    "time:approve",
	"POST /api/v1/time/invoices": "time:manage",
}

// Every role calls every route. Only the answer about permissions counts here.
func TestEveryRoleOnEveryRoute(t *testing.T) {
	s := newSystem(t)
	routes := s.handler.(*httpapi.Router).Routes()
	require.Greater(t, len(routes), 150)
	callers := map[string]*caller{"nobody": s.as(s.tenant, "nobody", "none:none")}
	for _, role := range auth.BuiltInRoles {
		callers[role.Name] = s.as(s.tenant, role.Name, role.Permissions...)
	}
	require.Len(t, callers, len(limited)+1)
	guest := &caller{system: s}
	for _, route := range routes {
		method, path, _ := strings.Cut(route.Pattern, " ")
		path = strings.TrimPrefix(path, "/api/v1")
		for strings.Contains(path, "{") {
			start, end := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:start] + uuid.NewString() + path[end+1:]
		}
		if route.Permission == httpapi.Public {
			continue
		}
		assert.Equal(t, 401, guest.send(method, path, nil).Code, route.Pattern)
		if route.Permission == httpapi.SignedIn {
			continue
		}
		assert.True(t, auth.ValidPermission(route.Permission), "%s needs %s, which no role can have", route.Pattern, route.Permission)
		assert.Equal(t, 403, callers["nobody"].send(method, path, nil).Code, route.Pattern)
		for role, may := range limited {
			response := callers[role].send(method, path, object{})
			refused := response.Code == 403 && strings.Contains(response.Body.String(), refusal)
			second, ok := alsoNeeds[route.Pattern]
			assert.Equal(t, may(route.Permission) || ok && may(second), refused, "%s: %s (%s)", role, route.Pattern, route.Permission)
			assert.Contains(t, []int{200, 201, 204, 400, 401, 403, 404, 409, 503}, response.Code, "%s: %s", role, route.Pattern) // 503: Stripe is not set up
		}
	}
}

func TestCostPricesAreHidden(t *testing.T) {
	s := newSystem(t)
	admin := s.admin()
	id := admin.product("A", 10, 5)
	clerk := s.as(s.tenant, "clerk", "product:read", "product:write", "inventory:read", "inventory:write", "analytics:read")
	path := "/products/" + id
	assert.Contains(t, admin.do(200, "GET", path, nil), "cost")
	for _, hidden := range []string{path, "/products", "/products?sortBy=cost", path + "/variants", "/inventory/items", "/inventory/stats", "/inventory/low-stock"} {
		response := clerk.send("GET", hidden, nil)
		if response.Code == 404 {
			continue
		}
		require.Equal(t, 200, response.Code, hidden)
		for _, field := range []string{`"cost"`, `"unitCost"`, `"totalValue"`} {
			assert.NotContains(t, response.Body.String(), field, hidden)
		}
	}
	assert.Equal(t, 403, clerk.send("PATCH", path, object{"cost": 1}).Code)
	assert.Equal(t, 403, clerk.send("POST", "/products", object{"name": "B", "sku": "B", "price": 1, "cost": 1}).Code)
	assert.NotContains(t, clerk.do(200, "PATCH", path, object{"name": "Renamed"}), "cost")
	admin.do(200, "PATCH", path, object{"cost": 3})
}

func TestIssuingNeedsItsOwnPermission(t *testing.T) {
	s := newSystem(t)
	admin := s.admin()
	path := admin.draft(admin.client("Acme"), object{"taxRate": 20})
	clerk := s.as(s.tenant, "clerk", "invoice:read", "invoice:write")
	clerk.do(200, "PATCH", path, object{"notes": "checked"})
	assert.Equal(t, 403, clerk.send("PATCH", path, object{"status": "sent"}).Code)
	issuer := s.as(s.tenant, "issuer", "invoice:read", "invoice:write", "invoice:issue")
	issuer.do(200, "PATCH", path, object{"status": "sent"})
	assert.Equal(t, 403, issuer.send("POST", path+"/credit-note", object{}).Code)
}

func TestCreditLimitNeedsItsOwnPermission(t *testing.T) {
	s := newSystem(t)
	path := "/clients/" + s.admin().client("Acme")
	clerk := s.as(s.tenant, "clerk", "client:read", "client:write")
	limit := clerk.do(200, "GET", path, nil)["creditLimit"]
	clerk.do(200, "PATCH", path, object{"name": "Acme 2", "creditLimit": limit})
	for _, code := range []int{
		clerk.send("PATCH", path, object{"creditLimit": 999}).Code,
		clerk.send("POST", "/clients", object{"name": "X", "email": "x@example.com", "creditLimit": 999}).Code,
		clerk.send("POST", "/clients/import", object{"clients": []object{{"name": "X", "email": "x@example.com", "creditLimit": 999}}}).Code,
	} {
		assert.Equal(t, 403, code)
	}
}

func TestApprovingTimeShowsNoRates(t *testing.T) {
	d := newTeam(t)
	lead := d.admin.as(d.admin.tenant, "lead", "time:read", "time:approve")
	assert.NotEmpty(t, lead.list("/time/projects"))
	assert.NotContains(t, lead.send("GET", "/time/projects/"+d.web, nil).Body.String(), `"rate":"`)
	assert.Equal(t, 200, lead.send("GET", "/time/people", nil).Code)
	assert.Equal(t, 403, lead.send("GET", "/time/projects/"+d.web+"/summary", nil).Code)
	assert.Equal(t, 403, d.ann.send("GET", "/time/people", nil).Code)
}

func TestRolesAreUpgradedOnce(t *testing.T) {
	s := newSystem(t)
	admin, ctx := s.admin(), context.Background()
	id := admin.do(201, "POST", "/roles", object{"name": "Old", "permissions": []string{"client:read"}})["id"].(string)
	stored := s.db.Database().Collection("roles")
	_, err := stored.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$unset": bson.M{"permissionsVersion": 1}, "$set": bson.M{"permissions": []string{"payment:delete", "invoice:write"}}})
	require.NoError(t, err)
	permissions := func() []string {
		var role struct{ Permissions []string }
		require.NoError(t, stored.FindOne(ctx, bson.M{"_id": id}).Decode(&role))
		return role.Permissions
	}
	require.NoError(t, s.api.UpgradeRoles(ctx))
	assert.ElementsMatch(t, []string{"payment:refund", "payment:stripe", "invoice:write", "invoice:issue", "invoice:credit"}, permissions())
	admin.do(200, "PATCH", "/roles/"+id, object{"permissions": []string{"invoice:write"}})
	require.NoError(t, s.api.UpgradeRoles(ctx))
	assert.Equal(t, []string{"invoice:write"}, permissions(), "a right taken away does not come back")
}

func TestSessionsAreSeparate(t *testing.T) {
	s := newSystem(t)
	admin, guest := s.admin(), &caller{system: s}
	created := admin.do(201, "POST", "/users", object{"name": "Ana", "email": "ana@example.com", "role": "viewer", "password": testPassword})
	signIn := func() object {
		return guest.do(200, "POST", "/auth/login?tenantId="+s.tenant.String(), object{"email": "ana@example.com", "password": testPassword})["tokens"].(object)
	}
	refresh := func(status int, tokens object) object {
		return guest.do(status, "POST", "/auth/refresh", object{"refreshToken": tokens["refreshToken"]})
	}
	laptop, phone := signIn(), signIn()
	laptop, phone = refresh(200, laptop), refresh(200, phone)
	(&caller{system: s, token: laptop["accessToken"].(string)}).do(204, "POST", "/auth/logout", nil)
	refresh(401, laptop)
	phone = refresh(200, phone)
	admin.do(200, "PATCH", "/users/"+created["id"].(string), object{"role": "manager"})
	refresh(401, phone)
	time.Sleep(time.Millisecond)
	refresh(200, signIn())
}

// The browser tests answer like the server would, with the help of this list.
// scripts/authy-setup.sh creates these scopes.
func TestScopeListIsCurrent(t *testing.T) {
	checkList(t, "../../api/scopes.json", auth.ScopeTitles())
}

func TestRouteListIsCurrent(t *testing.T) {
	s := newSystem(t)
	list := []string{}
	for _, route := range s.handler.(*httpapi.Router).Routes() {
		list = append(list, strings.Replace(route.Pattern, "/api/v1", "", 1)+" "+route.Permission)
	}
	slices.Sort(list)
	checkList(t, "../../api/routes.json", list)
}

// checkList compares a file that is made from the code, or writes it.
func checkList(t *testing.T, file string, list interface{}) {
	t.Helper()
	want, err := json.MarshalIndent(list, "", "  ")
	require.NoError(t, err)
	if os.Getenv("UPDATE_ROUTES") != "" {
		require.NoError(t, os.WriteFile(file, append(want, '\n'), 0o644))
	}
	have, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(have), "run this test with UPDATE_ROUTES=1")
}
