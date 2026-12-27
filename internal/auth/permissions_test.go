package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidPermission(t *testing.T) {
	for permission, want := range map[string]bool{"client:read": true, "purchase:pay": true, "payment:delete": false, "moon:read": false, "client": false, "*": false, "": false} {
		assert.Equal(t, want, ValidPermission(permission), permission)
	}
}

func TestBuiltInRolesHoldValidPermissions(t *testing.T) {
	for _, role := range BuiltInRoles {
		for _, permission := range role.Permissions {
			assert.True(t, permission == "*" || permission == "*:read" || ValidPermission(permission), "%s: %s", role.Name, permission)
		}
	}
	_, ok := BuiltInRole("nobody")
	assert.False(t, ok)
}

func TestUpgradePermissions(t *testing.T) {
	assert.Equal(t, []string{"product:read", ProductCost}, UpgradePermissions([]string{"product:read", "product:read", "inventory:delete"}))
	assert.Equal(t, []string{"purchase:delete", PurchaseApprove, PurchasePay}, UpgradePermissions([]string{"purchase:delete"}))
	assert.Equal(t, []string{TimeApprove, TimeManage}, UpgradePermissions([]string{"time:delete"}))
	assert.Empty(t, UpgradePermissions(nil))
}
