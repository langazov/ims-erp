package auth

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGroups(t *testing.T) {
	assert.Len(t, Groups, 9)
	for _, group := range Groups {
		assert.NotEmpty(t, group.Description, group.Name)
		for _, scope := range group.Scopes {
			assert.Contains(t, Scopes(), scope, group.Name)
		}
		has := expand(PermissionsFromScopes(group.Scopes))
		if slices.Contains(has, PurchaseApprove) && slices.Contains(has, PurchasePay) {
			assert.Contains(t, []string{"ERP Administrators", "ERP Managers"}, group.Name, "nobody else approves and pays the same bill")
		}
		if slices.Contains(has, "user:write") || slices.Contains(has, "company:write") {
			assert.Equal(t, "ERP Administrators", group.Name)
		}
	}
}

func TestPermissionsFromScopes(t *testing.T) {
	assert.Equal(t, []string{"*"}, PermissionsFromScopes([]string{"erp:order:read", "erp:admin"}))
	assert.Equal(t, []string{"order:read"}, PermissionsFromScopes([]string{"openid", "erp:order:read", "order:write", "erp:*", "erp:*:*", "erp:order:*", "erp:order:fly", "admin"}))
	assert.Empty(t, PermissionsFromScopes(nil))
}

func TestSuggestGroup(t *testing.T) {
	for role, group := range map[string]string{"admin": "ERP Administrators", "manager": "ERP Managers", "viewer": "ERP Auditors"} {
		builtIn, _ := BuiltInRole(role)
		assert.Equal(t, group, SuggestGroup(builtIn.Permissions).Group, role)
	}
	suggestion := SuggestGroup([]string{"time:read", "time:write", "order:read"})
	assert.Equal(t, "ERP Employees", suggestion.Group)
	assert.Equal(t, []string{"order:read"}, suggestion.Missing)
	assert.Empty(t, suggestion.Extra)
}

func TestReadGroupsRefusesNonsense(t *testing.T) {
	assert.Panics(t, func() { readGroups([]byte("nonsense")) })
}
