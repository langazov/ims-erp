package api

import (
	"context"
	"net"
	"net/url"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

// address returns where a request came from. The gateway sets the header; the address is
// only recorded.
func address(r *httpapi.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		return forwarded
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (a *API) signInOptions(*httpapi.Request) (interface{}, error) {
	return a.auth.SignInOptions(), nil
}

// signInPage leads back to the sign-in page. What follows the # is not sent to any server.
func (a *API) signInPage(key, value string) httpapi.Redirect {
	return httpapi.Redirect(a.publicURL + "/login#" + url.Values{key: {value}}.Encode())
}

// signInFailed names the kind of error for the sign-in page, since the browser came here
// directly. The page has the text, so that nobody can put their own there with a link.
func (a *API) signInFailed(err error) (interface{}, error) {
	switch {
	case apperr.Is(err, apperr.CodeServiceUnavailable):
		return a.signInPage("error", "unavailable"), nil
	case apperr.Is(err, apperr.CodeInvalidArgument):
		return a.signInPage("error", "expired"), nil
	case apperr.Is(err, apperr.CodeNotFound):
		return a.signInPage("error", "off"), nil
	}
	return nil, err
}

func (a *API) authyLogin(r *httpapi.Request) (interface{}, error) {
	to, err := a.auth.StartAuthy(r.Context(), r.Query("challenge"))
	if err != nil {
		return a.signInFailed(err)
	}
	return httpapi.Redirect(to), nil
}

func (a *API) authyCallback(r *httpapi.Request) (interface{}, error) {
	if r.Query("error") != "" {
		return a.signInPage("error", "cancelled"), nil
	}
	code, err := a.auth.AuthyCallback(r.Context(), r.Query("state"), r.Query("code"))
	if err != nil {
		return a.signInFailed(err)
	}
	return a.signInPage("code", code), nil
}

func (a *API) authySession(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Code     string `json:"code"`
		Verifier string `json:"verifier"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	response, err := a.auth.LoginAuthy(r.Context(), in.Code, in.Verifier, address(r), r.UserAgent())
	if err != nil {
		return nil, err
	}
	return struct {
		*auth.LoginResponse
		User interface{} `json:"user"`
	}{response, struct {
		*domain.User
		Authy bool `json:"authy"`
	}{response.User, true}}, nil
}

// RecordUser implements auth.ActivityLog.
func (a *API) RecordUser(ctx context.Context, user *domain.User, action, detail string) {
	a.recordAs(ctx, user.TenantID, user.ID, user.Email, "user", action, user.ID, auth.DisplayName(user), detail)
}

func (a *API) linkAuthy(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Subject string `json:"subject"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return a.changeLink(r, "linked", func(user *domain.User) error { return a.auth.LinkAuthy(r.Context(), user, in.Subject) })
}

func (a *API) unlinkAuthy(r *httpapi.Request) (interface{}, error) {
	return a.changeLink(r, "unlinked", func(user *domain.User) error { return a.auth.UnlinkAuthy(r.Context(), user) })
}

func (a *API) changeLink(r *httpapi.Request, action string, change func(*domain.User) error) (interface{}, error) {
	user, err := a.loadUser(r)
	if err != nil {
		return nil, err
	}
	if err := a.mayManage(r, user); err != nil {
		return nil, err
	}
	if err := change(user); err != nil {
		return nil, err
	}
	a.record(r, "user", action, user.ID, auth.DisplayName(user))
	return a.userView(*user), nil
}

type authyReportLine struct {
	userView
	auth.Suggestion
}

// authyReport lists the active users who have not signed in with IMS Authy yet, with the
// group that is closest to their role.
func (a *API) authyReport(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{"authysubject": bson.M{"$in": []interface{}{nil, ""}}, "status": bson.M{"$nin": []domain.UserStatus{domain.UserStatusInactive, domain.UserStatusSuspended}}}
	users, _, err := a.users.List(r.Context(), r.TenantID(), filter, repository.ListOptions{Page: 1, PageSize: 10000, SortBy: "email", SortAsc: true})
	if err != nil {
		return nil, err
	}
	byRole := map[string]auth.Suggestion{}
	lines := make([]authyReportLine, 0, len(users))
	for _, user := range users {
		if a.auth.IsEmergency(&user) { // keeps the ERP password
			continue
		}
		role := auth.EffectiveRole(&user)
		suggestion, known := byRole[role]
		if !known {
			permissions, err := a.RolePermissions(r.Context(), r.TenantID(), role)
			if err != nil {
				return nil, err
			}
			suggestion = auth.SuggestGroup(permissions)
			byRole[role] = suggestion
		}
		lines = append(lines, authyReportLine{a.userView(user), suggestion})
	}
	return map[string]interface{}{"users": lines}, nil
}
