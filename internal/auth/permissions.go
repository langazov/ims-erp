package auth

import (
	"slices"
	"strings"
)

// Role is a named set of permissions.
type Role struct {
	Name        string   `json:"name" bson:"name"`
	Description string   `json:"description" bson:"description"`
	Permissions []string `json:"permissions" bson:"permissions"`
	BuiltIn     bool     `json:"builtIn" bson:"-"`
}

// Permissions that code outside of the routes asks for too.
const (
	ClientCredit     = "client:credit"     // change credit limits
	ProductCost      = "product:cost"      // see and change cost prices
	InventoryApprove = "inventory:approve" // correct stock, or approve corrections
	InvoiceIssue     = "invoice:issue"     // issue and send invoices
	InvoiceCredit    = "invoice:credit"    // create credit notes
	PaymentRefund    = "payment:refund"
	PaymentStripe    = "payment:stripe"   // look into and repeat the exchange with Stripe
	PurchaseApprove  = "purchase:approve" // approve bills, change bank accounts of suppliers
	PurchasePay      = "purchase:pay"
	BankView         = "bank:view"    // not "read", or everyone with "*:read" would see the balances
	BankMatch        = "bank:match"   // import statements and match transactions
	TimeApprove      = "time:approve" // see and approve everyone's time
	TimeManage       = "time:manage"  // projects, positions, rates and billing
)

// Module is a part of the system with the actions that can be allowed in it.
type Module struct {
	Name    string   `json:"name"`
	Actions []string `json:"actions"`
}

// Modules make up the permissions, e.g. "client:read". A new permission here also needs
// a text in the frontend (plugins/users/permissions.ts).
var Modules = []Module{
	{"client", []string{"read", "write", "delete", "credit"}},
	{"product", []string{"read", "write", "delete", "cost"}},
	{"inventory", []string{"read", "write", "approve"}},
	{"warehouse", []string{"read", "write", "delete"}},
	{"order", []string{"read", "write", "delete"}},
	{"invoice", []string{"read", "write", "delete", "issue", "credit"}},
	{"payment", []string{"read", "write", "refund", "stripe"}},
	{"purchase", []string{"read", "write", "delete", "approve", "pay"}},
	{"bank", []string{"view", "match"}},
	{"time", []string{"read", "write", "approve", "manage"}},
	{"document", []string{"read", "write", "delete"}},
	{"analytics", []string{"read"}},
	{"user", []string{"read", "write", "delete"}},
	{"company", []string{"write"}},
}

// BuiltInRoles exist in every tenant and cannot be changed.
var BuiltInRoles = []Role{
	{Name: "admin", Description: "Full access", Permissions: []string{"*"}, BuiltIn: true},
	{Name: "manager", Description: "Full access except managing users", BuiltIn: true, Permissions: append([]string{"*:read"}, businessPermissions()...)},
	{Name: "user", Description: "Can view and edit, but not delete or refund", BuiltIn: true,
		Permissions: append([]string{"*:read"}, businessPermissions("write", "credit", "cost", "issue", InventoryApprove)...)},
	{Name: "viewer", Description: "Read-only access", Permissions: []string{"*:read", ProductCost}, BuiltIn: true},
}

// businessPermissions lists what can be done in the modules for daily work, limited to
// some actions or permissions if any are given.
func businessPermissions(only ...string) []string {
	var permissions []string
	for _, module := range Modules {
		if module.Name == "user" || module.Name == "company" {
			continue
		}
		for _, action := range module.Actions {
			permission := module.Name + ":" + action
			if action != "read" && (len(only) == 0 || slices.Contains(only, action) || slices.Contains(only, permission)) {
				permissions = append(permissions, permission)
			}
		}
	}
	return permissions
}

// BuiltInRole returns a built-in role by name.
func BuiltInRole(name string) (Role, bool) {
	i := slices.IndexFunc(BuiltInRoles, func(r Role) bool { return r.Name == name })
	if i < 0 {
		return Role{}, false
	}
	return BuiltInRoles[i], true
}

// ValidPermission reports whether a custom role may contain a permission.
func ValidPermission(permission string) bool {
	name, action, _ := strings.Cut(permission, ":")
	return slices.ContainsFunc(Modules, func(m Module) bool { return m.Name == name && slices.Contains(m.Actions, action) })
}

// PermissionsVersion counts how often permissions were split. Roles stored with an
// older version are changed by UpgradePermissions.
const PermissionsVersion = 2

// split names the permissions that were part of another one before version 2.
var split = map[string][]string{
	"client:write":    {ClientCredit},
	"product:read":    {ProductCost},
	"inventory:write": {InventoryApprove},
	"invoice:write":   {InvoiceIssue, InvoiceCredit},
	"payment:delete":  {PaymentRefund, PaymentStripe},
	"purchase:delete": {PurchaseApprove, PurchasePay},
	"time:delete":     {TimeApprove, TimeManage},
}

// UpgradePermissions translates the permissions of a role from before version 2, so that
// it still allows what it did. Permissions that never had an effect are left out.
func UpgradePermissions(old []string) []string {
	result := []string{}
	for _, permission := range old {
		for _, p := range append([]string{permission}, split[permission]...) {
			if ValidPermission(p) && !slices.Contains(result, p) {
				result = append(result, p)
			}
		}
	}
	return result
}
