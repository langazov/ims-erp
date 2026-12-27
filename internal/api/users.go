package api

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

// StoredRole is a role that a tenant made.
type StoredRole struct {
	ID          uuid.UUID `json:"id" bson:"_id"`
	TenantID    uuid.UUID `json:"-" bson:"tenantId"`
	Name        string    `json:"name" bson:"name"`
	Description string    `json:"description" bson:"description"`
	Permissions []string  `json:"permissions" bson:"permissions"`
	CreatedAt   time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updatedAt"`

	PermissionsVersion int `json:"-" bson:"permissionsVersion"`
}

type roleView struct {
	ID          string   `json:"id"` // the name, for a built-in role
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	UserCount   int64    `json:"userCount"`
	IsSystem    bool     `json:"isSystem"`
}

type userView struct {
	ID        uuid.UUID         `json:"id"`
	TenantID  uuid.UUID         `json:"tenantId"`
	Email     string            `json:"email"`
	Name      string            `json:"name"`
	Phone     string            `json:"phone"`
	Role      string            `json:"role"`
	Status    domain.UserStatus `json:"status"`
	Avatar    *string           `json:"avatar"`
	LastLogin *time.Time        `json:"lastLogin"`
	Authy     *authyView        `json:"authy,omitempty"` // if they sign in with IMS Authy, or want to
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

type authyView struct {
	Linked  bool                 `json:"linked"`
	Groups  []string             `json:"groups"`
	URL     string               `json:"url,omitempty"`
	Request *domain.AuthyRequest `json:"request,omitempty"`
}

func (a *API) userView(u domain.User) userView {
	view := newUserView(u)
	if u.AuthySubject != "" || u.AuthyRequest != nil {
		view.Authy = &authyView{Linked: u.AuthySubject != "", Groups: append([]string{}, u.AuthyGroups...), URL: a.auth.AuthyURL(), Request: u.AuthyRequest}
	}
	return view
}

func newUserView(u domain.User) userView {
	return userView{ID: u.ID, TenantID: u.TenantID, Email: u.Email, Name: strings.TrimSpace(u.FullName()), Phone: u.Phone, Role: auth.EffectiveRole(&u),
		Status: u.Status, LastLogin: u.LastLoginAt, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt}
}

// UseAuth connects the sign-in service, which itself needs the roles stored here.
func (a *API) UseAuth(service *auth.AuthService) { a.auth = service }

// RegisterAuth adds the sign-in, user and role endpoints.
func (a *API) RegisterAuth(rt *httpapi.Router) {
	session, users, roles := base+"/auth", base+"/users", base+"/roles"
	rt.Handle("POST "+session+"/login", httpapi.Public, a.login)
	rt.Handle("GET "+session+"/options", httpapi.Public, a.signInOptions)
	rt.Handle("GET "+session+"/authy/login", httpapi.Public, a.authyLogin)
	rt.Handle("GET "+session+"/authy/callback", httpapi.Public, a.authyCallback)
	rt.Handle("POST "+session+"/authy/session", httpapi.Public, a.authySession)
	rt.Handle("POST "+session+"/refresh", httpapi.Public, a.refresh)
	rt.Handle("POST "+session+"/forgot-password", httpapi.Public, a.forgotPassword)
	rt.Handle("POST "+session+"/reset-password", httpapi.Public, a.resetPassword)
	rt.Handle("POST "+session+"/logout", httpapi.SignedIn, a.logout)
	rt.Handle("GET "+session+"/me", httpapi.SignedIn, a.me)
	rt.Handle("POST "+session+"/change-password", httpapi.SignedIn, a.changePassword)
	rt.Handle("POST "+session+"/register", "user:write", a.createUser)

	rt.Handle("GET "+users, "user:read", a.listUsers)
	rt.Handle("POST "+users, "user:write", a.createUser)
	rt.Handle("GET "+users+"/stats", "user:read", a.userStats)
	rt.Handle("GET "+users+"/authy-report", "user:read", a.authyReport)
	rt.Handle("GET "+users+"/{id}", "user:read", a.getUser)
	rt.Handle("POST "+users+"/{id}/authy", "user:write", a.linkAuthy)
	rt.Handle("DELETE "+users+"/{id}/authy", "user:write", a.unlinkAuthy)
	rt.Handle("PATCH "+users+"/{id}", "user:write", a.updateUser)
	rt.Handle("DELETE "+users+"/{id}", "user:delete", a.deleteUser)

	rt.Handle("GET "+roles, "user:read", a.listRoles)
	rt.Handle("GET "+roles+"/permissions", "user:read", a.listPermissions)
	rt.Handle("POST "+roles, "user:write", a.createRole)
	rt.Handle("PATCH "+roles+"/{id}", "user:write", a.updateRole)
	rt.Handle("DELETE "+roles+"/{id}", "user:delete", a.deleteRole)
}

func tenantOf(r *httpapi.Request) (string, error) {
	id, err := parseID("tenant ID", r.Query("tenantId"))
	return id.String(), err
}

func (a *API) login(r *httpapi.Request) (interface{}, error) {
	tenantID, err := tenantOf(r)
	if err != nil {
		return nil, err
	}
	var in auth.LoginRequest
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.Email == "" || in.Password == "" {
		return nil, apperr.InvalidArgument("enter your email and password")
	}
	in.IPAddress = address(r)
	in.UserAgent = r.UserAgent()
	return a.auth.Login(r.Context(), tenantID, &in)
}

func (a *API) refresh(r *httpapi.Request) (interface{}, error) {
	var in struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return a.auth.RefreshToken(r.Context(), in.RefreshToken)
}

// forgotPassword always gives the same answer, so it does not reveal who has an account.
func (a *API) forgotPassword(r *httpapi.Request) (interface{}, error) {
	tenantID, err := tenantOf(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	ctx := context.WithoutCancel(r.Context())
	go func() { // in the background, so that the time it takes reveals nothing either
		if err := a.auth.RequestPasswordReset(ctx, tenantID, in.Email); err != nil {
			a.log.New(ctx).Error("Failed to request password reset", "error", err)
		}
	}()
	return map[string]string{"message": "If the account exists, a link to choose a new password has been sent."}, nil
}

func (a *API) resetPassword(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return nil, a.auth.ResetPassword(r.Context(), in.Token, in.Password)
}

func (a *API) logout(r *httpapi.Request) (interface{}, error) {
	return nil, a.auth.Logout(r.Context(), r.User.String(), r.Identity.SessionID)
}

func (a *API) me(r *httpapi.Request) (interface{}, error) {
	user, err := a.auth.GetUser(r.Context(), r.TenantID(), r.User.String())
	if err != nil {
		return nil, err
	}
	user.Permissions = r.Identity.Permissions
	return struct {
		*domain.User
		Authy bool `json:"authy"` // no password to change here
	}{user, r.Identity.Authy}, nil
}

func (a *API) changePassword(r *httpapi.Request) (interface{}, error) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if r.Identity.Authy {
		return nil, apperr.Conflict("your password is managed in IMS Authy")
	}
	return nil, a.auth.ChangePassword(r.Context(), r.TenantID(), r.User.String(), in.CurrentPassword, in.NewPassword)
}

func (a *API) listUsers(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "email", "firstname", "lastname")
	for _, field := range []string{"role", "status"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	options := r.ListOptions(map[string]string{"name": "firstname", "email": "email", "role": "role", "status": "status", "lastLogin": "lastloginat", "createdAt": "createdat"})
	options.Page, options.PageSize = max(options.Page, 1), min(max(options.PageSize, 1), 200)
	users, total, err := a.users.List(r.Context(), r.TenantID(), filter, options)
	if err != nil {
		return nil, err
	}
	return &repository.Page[userView]{Data: mapSlice(users, a.userView), Total: total, Page: options.Page, PageSize: options.PageSize,
		TotalPages: int((total + int64(options.PageSize) - 1) / int64(options.PageSize))}, nil
}

func (a *API) userStats(r *httpapi.Request) (interface{}, error) {
	stats := map[string]int64{}
	for name, filter := range map[string]bson.M{"total": {}, "active": {"status": domain.UserStatusActive}, "inactive": {"status": bson.M{"$ne": domain.UserStatusActive}}, "admin": {"role": "admin"}} {
		count, err := a.users.Count(r.Context(), r.TenantID(), filter)
		if err != nil {
			return nil, err
		}
		stats[name] = count
	}
	return stats, nil
}

func (a *API) loadUser(r *httpapi.Request) (*domain.User, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.auth.GetUser(r.Context(), r.TenantID(), id)
}

func (a *API) getUser(r *httpapi.Request) (interface{}, error) {
	user, err := a.loadUser(r)
	if err != nil {
		return nil, err
	}
	return a.userView(*user), nil
}

// mayGrant refuses a role that has permissions the caller does not have. Otherwise
// someone who manages users could make themselves an administrator.
func (a *API) mayGrant(r *httpapi.Request, role string) error {
	permissions, err := a.RolePermissions(r.Context(), r.TenantID(), role)
	if err != nil {
		return err
	}
	if permissions == nil {
		return apperr.InvalidArgument("role %s does not exist", role)
	}
	return coversAll(r.Identity.Permissions, permissions)
}

func coversAll(own, wanted []string) error {
	for _, permission := range wanted {
		if permission == "*" {
			permission = "*:*"
		}
		if !httpapi.Allowed(own, permission) {
			return apperr.Forbidden("you can only manage roles whose permissions you have yourself")
		}
	}
	return nil
}

func (a *API) createUser(r *httpapi.Request) (interface{}, error) {
	var in struct {
		auth.RegisterRequest
		Name string `json:"name"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.FirstName == "" {
		in.FirstName, in.LastName = splitName(in.Name)
	}
	if err := checkText("name", in.FirstName+in.LastName, true); err != nil {
		return nil, err
	}
	in.Role = cmp.Or(in.Role, "user")
	if err := a.mayGrant(r, in.Role); err != nil {
		return nil, err
	}
	user, invite, err := a.auth.Register(r.Context(), r.TenantID(), &in.RegisterRequest)
	if err != nil {
		return nil, err
	}
	a.record(r, "user", "created", user.ID, auth.DisplayName(user))
	result := struct {
		userView
		InviteURL string `json:"inviteUrl,omitempty"` // for passing on if no mail server is set up
	}{userView: newUserView(*user)}
	if invite != "" {
		result.InviteURL = a.publicURL + "/reset-password?token=" + invite
	}
	return httpapi.Created(result), nil
}

func splitName(name string) (string, string) {
	first, last, _ := strings.Cut(strings.TrimSpace(name), " ")
	return first, strings.TrimSpace(last)
}

var errEmergencyUser = apperr.Conflict("this is the emergency administrator, who must be able to sign in while IMS Authy is down")

func (a *API) updateUser(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Name   *string            `json:"name"`
		Phone  *string            `json:"phone"`
		Role   *string            `json:"role"`
		Status *domain.UserStatus `json:"status"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	user, err := a.loadUser(r)
	if err != nil {
		return nil, err
	}
	current := auth.EffectiveRole(user)
	if err := a.mayManage(r, user); err != nil {
		return nil, err
	}
	if user.AuthySubject != "" && (in.Name != nil || in.Role != nil && *in.Role != current) {
		return nil, apperr.Conflict("the name and the groups of this user are managed in IMS Authy")
	}
	if a.auth.IsEmergency(user) && (in.Role != nil && *in.Role != current || in.Status != nil && *in.Status != domain.UserStatusActive) {
		return nil, errEmergencyUser
	}
	losesAdmin := false
	if in.Role != nil && *in.Role != current {
		if err := a.mayGrant(r, *in.Role); err != nil {
			return nil, err
		}
		user.Role, user.TenantRole = *in.Role, *in.Role
		losesAdmin = current == "admin"
	}
	if in.Status != nil && *in.Status != user.Status {
		switch *in.Status {
		case domain.UserStatusActive:
			if user.PasswordHash == "" && user.AuthySubject == "" {
				return nil, apperr.Conflict("this user must choose a password through their invitation first")
			}
			user.Unlock()
		case domain.UserStatusInactive, domain.UserStatusSuspended:
			if user.ID == r.User {
				return nil, apperr.Conflict("you cannot deactivate your own account")
			}
			losesAdmin = losesAdmin || current == "admin"
		default:
			return nil, apperr.InvalidArgument("status is not valid")
		}
		user.Status = *in.Status
	}
	if in.Name != nil {
		if err := checkText("name", strings.TrimSpace(*in.Name), true); err != nil {
			return nil, err
		}
		user.FirstName, user.LastName = splitName(*in.Name)
	}
	set(&user.Phone, in.Phone)
	if losesAdmin {
		if err := a.keepAdmin(r, user.ID); err != nil {
			return nil, err
		}
	}
	if err := a.auth.SaveUser(r.Context(), user); err != nil {
		return nil, err
	}
	a.record(r, "user", "updated", user.ID, auth.DisplayName(user))
	return a.userView(*user), nil
}

// mayManage refuses to change a user who has permissions the caller does not have, by
// their role or in IMS Authy. A role that no longer exists has no permissions.
func (a *API) mayManage(r *httpapi.Request, user *domain.User) error {
	permissions, err := a.RolePermissions(r.Context(), r.TenantID(), auth.EffectiveRole(user))
	if err != nil {
		return err
	}
	return coversAll(r.Identity.Permissions, append(permissions[:len(permissions):len(permissions)], user.AuthyPermissions...))
}

// keepAdmin makes sure that another active administrator remains.
func (a *API) keepAdmin(r *httpapi.Request, except uuid.UUID) error {
	others, err := a.users.Count(r.Context(), r.TenantID(), bson.M{"role": "admin", "status": domain.UserStatusActive, "id": bson.M{"$ne": except}})
	if err != nil {
		return err
	}
	if others == 0 {
		return apperr.Conflict("this is the only administrator, make someone else an administrator first")
	}
	return nil
}

func (a *API) deleteUser(r *httpapi.Request) (interface{}, error) {
	user, err := a.loadUser(r)
	if err != nil {
		return nil, err
	}
	if user.ID == r.User {
		return nil, apperr.Conflict("you cannot delete your own account")
	}
	role := auth.EffectiveRole(user)
	if err := a.mayManage(r, user); err != nil {
		return nil, err
	}
	if a.auth.IsEmergency(user) {
		return nil, errEmergencyUser
	}
	if role == "admin" {
		if err := a.keepAdmin(r, user.ID); err != nil {
			return nil, err
		}
	}
	if err := a.auth.DeleteUser(r.Context(), r.TenantID(), user.ID.String()); err != nil {
		return nil, err
	}
	a.record(r, "user", "deleted", user.ID, auth.DisplayName(user))
	return nil, nil
}

// RolePermissions implements auth.RoleResolver. It returns nil for an unknown role.
func (a *API) RolePermissions(ctx context.Context, tenantID, name string) ([]string, error) {
	if role, ok := auth.BuiltInRole(name); ok {
		return role.Permissions, nil
	}
	role, err := a.roles.FindOne(ctx, tenantID, bson.M{"name": name})
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return append([]string{}, role.Permissions...), nil
}

func (a *API) listRoles(r *httpapi.Request) (interface{}, error) {
	custom, err := a.roles.Find(r.Context(), r.TenantID(), nil)
	if err != nil {
		return nil, err
	}
	views := mapSlice(auth.BuiltInRoles, func(role auth.Role) roleView {
		return roleView{ID: role.Name, Name: role.Name, Description: role.Description, Permissions: role.Permissions, IsSystem: true}
	})
	for _, role := range custom {
		views = append(views, roleView{ID: role.ID.String(), Name: role.Name, Description: role.Description, Permissions: role.Permissions})
	}
	for i := range views {
		if views[i].UserCount, err = a.users.Count(r.Context(), r.TenantID(), bson.M{"role": views[i].Name}); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func (a *API) listPermissions(*httpapi.Request) (interface{}, error) {
	return map[string]interface{}{"modules": auth.Modules}, nil
}

// UpgradeRoles gives the roles that tenants made the permissions that were split off from
// the ones they have, so that nobody loses access.
func (a *API) UpgradeRoles(ctx context.Context) error {
	roles, err := a.roles.FindInAllTenants(ctx, bson.M{"permissionsVersion": bson.M{"$ne": auth.PermissionsVersion}}, 0)
	if err != nil {
		return err
	}
	for _, role := range roles {
		_, err := a.roles.UpdateWhere(ctx, role.TenantID.String(), bson.M{"_id": role.ID, "updatedAt": role.UpdatedAt, "permissionsVersion": bson.M{"$ne": auth.PermissionsVersion}},
			bson.M{"$set": bson.M{"permissions": auth.UpgradePermissions(role.Permissions), "permissionsVersion": auth.PermissionsVersion}})
		if err != nil && !apperr.Is(err, apperr.CodeConflict) { // another instance was faster
			return err
		}
		a.log.New(ctx).Info("Role upgraded", "role", role.Name, "tenant_id", role.TenantID.String())
	}
	return nil
}

type roleInput struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
}

func (in *roleInput) apply(r *httpapi.Request, role *StoredRole) error {
	set(&role.Name, in.Name)
	set(&role.Description, in.Description)
	role.Name = strings.TrimSpace(role.Name)
	if in.Permissions != nil {
		role.Permissions = []string{}
		for _, permission := range *in.Permissions {
			if !auth.ValidPermission(permission) {
				return apperr.InvalidArgument("permission %s does not exist", permission)
			}
			if !slices.Contains(role.Permissions, permission) {
				role.Permissions = append(role.Permissions, permission)
			}
		}
	}
	if _, taken := auth.BuiltInRole(strings.ToLower(role.Name)); taken {
		return apperr.AlreadyExists("role %s already exists", role.Name)
	}
	role.PermissionsVersion, role.UpdatedAt = auth.PermissionsVersion, now()
	return cmp.Or(checkText("name", role.Name, true), checkText("description", role.Description, false), coversAll(r.Identity.Permissions, role.Permissions))
}

func (a *API) createRole(r *httpapi.Request) (interface{}, error) {
	var in roleInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	role := &StoredRole{ID: uuid.New(), TenantID: r.Tenant, Permissions: []string{}, PermissionsVersion: auth.PermissionsVersion, CreatedAt: now()}
	if err := in.apply(r, role); err != nil {
		return nil, err
	}
	if err := a.roles.Insert(r.Context(), role); err != nil {
		return nil, err
	}
	a.record(r, "user", "role_created", role.ID, role.Name)
	return httpapi.Created(roleView{ID: role.ID.String(), Name: role.Name, Description: role.Description, Permissions: role.Permissions}), nil
}

func (a *API) loadRole(r *httpapi.Request) (*StoredRole, error) {
	if _, ok := auth.BuiltInRole(r.PathValue("id")); ok {
		return nil, apperr.Conflict("built-in roles cannot be changed")
	}
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	role, err := a.roles.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	return role, coversAll(r.Identity.Permissions, role.Permissions)
}

func (a *API) updateRole(r *httpapi.Request) (interface{}, error) {
	var in roleInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	role, err := a.loadRole(r)
	if err != nil {
		return nil, err
	}
	users, err := a.users.Count(r.Context(), r.TenantID(), bson.M{"role": role.Name})
	if err != nil {
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != role.Name && users > 0 {
		return nil, apperr.Conflict("%d users have this role, so it cannot be renamed", users)
	}
	read := role.UpdatedAt
	if err := in.apply(r, role); err != nil {
		return nil, err
	}
	if err := a.roles.Replace(r.Context(), r.TenantID(), role.ID.String(), bson.M{"updatedAt": read}, role); err != nil {
		return nil, err
	}
	a.record(r, "user", "role_updated", role.ID, role.Name)
	return roleView{ID: role.ID.String(), Name: role.Name, Description: role.Description, Permissions: role.Permissions, UserCount: users}, nil
}

func (a *API) deleteRole(r *httpapi.Request) (interface{}, error) {
	role, err := a.loadRole(r)
	if err != nil {
		return nil, err
	}
	users, err := a.users.Count(r.Context(), r.TenantID(), bson.M{"role": role.Name})
	if err != nil {
		return nil, err
	}
	if users > 0 {
		return nil, apperr.Conflict("%d users have this role, give them another role first", users)
	}
	if err := a.roles.Delete(r.Context(), r.TenantID(), role.ID.String(), nil); err != nil {
		return nil, err
	}
	a.record(r, "user", "role_deleted", role.ID, role.Name)
	return nil, nil
}
