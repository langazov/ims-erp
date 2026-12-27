package auth

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A scope in IMS Authy is a permission with this prefix, which keeps it apart from the
// scopes of other applications.
const scopePrefix = "erp:"

// adminScope means every permission, including those added later.
const adminScope = scopePrefix + "admin"

//go:embed groups.json
var groupsFile []byte

// Group is a proposed group in IMS Authy. It is a role that carries scopes. The ERP
// decides by scopes only, so groups can be renamed, changed and added in IMS Authy.
type Group struct {
	Name        string   `json:"-"`
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`
}

// Groups are the proposed groups, sorted by name.
var Groups = readGroups(groupsFile)

func readGroups(data []byte) []Group {
	byName := map[string]Group{}
	if err := json.Unmarshal(data, &byName); err != nil {
		panic(fmt.Sprintf("groups.json: %v", err))
	}
	groups := make([]Group, 0, len(byName))
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		group := byName[name]
		group.Name = name
		groups = append(groups, group)
	}
	return groups
}

// allPermissions lists every permission, without wildcards.
func allPermissions() []string {
	var all []string
	for _, module := range Modules {
		for _, action := range module.Actions {
			all = append(all, module.Name+":"+action)
		}
	}
	return all
}

// Scopes lists every scope of the ERP.
func Scopes() []string {
	scopes := []string{adminScope}
	for _, permission := range allPermissions() {
		scopes = append(scopes, scopePrefix+permission)
	}
	return scopes
}

// ScopeTitles gives every scope the name that people see in IMS Authy.
func ScopeTitles() map[string]string {
	titles := map[string]string{adminScope: "ERP: everything"}
	for _, permission := range allPermissions() {
		module, action, _ := strings.Cut(permission, ":")
		titles[scopePrefix+permission] = "ERP " + module + ": " + action
	}
	return titles
}

// PermissionsFromScopes translates scopes into permissions. Scopes that the ERP does not
// know are ignored, wildcards too.
func PermissionsFromScopes(scopes []string) []string {
	if slices.Contains(scopes, adminScope) {
		return []string{"*"}
	}
	permissions := []string{}
	for _, permission := range allPermissions() {
		if slices.Contains(scopes, scopePrefix+permission) {
			permissions = append(permissions, permission)
		}
	}
	return permissions
}

// Suggestion is the proposed group that is closest to a role.
type Suggestion struct {
	Group   string   `json:"group"`
	Missing []string `json:"missing"` // permissions of the role that the group does not give
	Extra   []string `json:"extra"`   // permissions of the group that the role does not give
}

// SuggestGroup finds the group that differs least from a list of permissions.
func SuggestGroup(granted []string) Suggestion {
	has := expand(granted)
	var best Suggestion
	for i, group := range Groups {
		gives := expand(PermissionsFromScopes(group.Scopes))
		option := Suggestion{Group: group.Name, Missing: without(has, gives), Extra: without(gives, has)}
		if i == 0 || len(option.Missing)+len(option.Extra) < len(best.Missing)+len(best.Extra) {
			best = option
		}
	}
	return best
}

// expand replaces wildcards by the permissions they stand for.
func expand(granted []string) []string {
	return slices.DeleteFunc(allPermissions(), func(permission string) bool {
		module, action, _ := strings.Cut(permission, ":")
		return !slices.ContainsFunc([]string{"*", permission, "*:" + action, module + ":*"}, func(p string) bool { return slices.Contains(granted, p) })
	})
}

func without(list, remove []string) []string {
	result := []string{}
	for _, item := range list {
		if !slices.Contains(remove, item) {
			result = append(result, item)
		}
	}
	return result
}
