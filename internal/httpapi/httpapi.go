// Package httpapi holds what every HTTP service shares: token checks, permission
// checks, JSON handling and error responses.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/lang"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/logger"
)

const maxBodySize = 1 << 20

// Public marks a route that needs no token. SignedIn marks one that needs a token
// but no particular permission.
const (
	Public   = "-"
	SignedIn = ""
)

// Request is an HTTP request with the verified identity of the caller.
type Request struct {
	*http.Request
	User     uuid.UUID
	Tenant   uuid.UUID
	Identity *auth.TokenClaims
}

// TenantID returns the caller's tenant as text, the form stored in MongoDB.
func (r *Request) TenantID() string { return r.Tenant.String() }

// May reports whether the caller has a permission.
func (r *Request) May(permission string) bool {
	return r.Identity != nil && Allowed(r.Identity.Permissions, permission)
}

// ID returns a path parameter that must be a UUID.
func (r *Request) ID(name string) (string, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return "", apperr.InvalidArgument("invalid %s", name)
	}
	return id.String(), nil
}

// Decode reads a JSON body into out.
func (r *Request) Decode(out interface{}) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodySize))
	if err := decoder.Decode(out); err != nil {
		return apperr.InvalidArgument("invalid request body: %s", err)
	}
	return nil
}

// Query returns a query parameter.
func (r *Request) Query(name string) string { return strings.TrimSpace(r.URL.Query().Get(name)) }

// QueryInt returns a numeric query parameter, or fallback if it is missing or invalid.
func (r *Request) QueryInt(name string, fallback int) int {
	value, err := strconv.Atoi(r.Query(name))
	if err != nil {
		return fallback
	}
	return value
}

// ListOptions reads paging and sorting. sortable maps the names callers may sort by
// to stored fields; any other name is ignored.
func (r *Request) ListOptions(sortable map[string]string) repository.ListOptions {
	return repository.ListOptions{
		Page:     r.QueryInt("page", 1),
		PageSize: r.QueryInt("pageSize", 20),
		SortBy:   sortable[r.Query("sortBy")],
		SortAsc:  r.Query("sortOrder") == "asc",
	}
}

// Response lets a handler choose the status code.
type Response struct {
	Status int
	Body   interface{}
}

// Created is a 201 response.
func Created(body interface{}) *Response { return &Response{Status: http.StatusCreated, Body: body} }

// Redirect sends the browser to another address.
type Redirect string

// File is a binary response.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// Handler handles a request and returns the value to send as JSON.
// Returning nil sends 204 No Content.
type Handler func(r *Request) (interface{}, error)

// Router registers handlers with their required permission.
type Router struct {
	mux    *http.ServeMux
	tokens *auth.JWTService
	log    *logger.Logger
	routes []Route
}

// Route is an endpoint with the permission it needs.
type Route struct{ Pattern, Permission string }

// NewRouter returns a router with a /live endpoint.
func NewRouter(tokens *auth.JWTService, log *logger.Logger) *Router {
	router := &Router{mux: http.NewServeMux(), tokens: tokens, log: log}
	router.mux.HandleFunc("GET /live", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "alive"})
	})
	return router
}

// Handle registers a handler. Permission is "module:action", Public or SignedIn.
func (rt *Router) Handle(pattern, permission string, handler Handler) {
	rt.routes = append(rt.routes, Route{pattern, permission})
	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		request := &Request{Request: r}
		if permission != Public {
			claims, err := Authenticate(rt.tokens, r)
			if err != nil {
				WriteError(w, err)
				return
			}
			if permission != SignedIn && !Allowed(claims.Permissions, permission) {
				WriteError(w, apperr.Forbidden("you do not have permission to do this"))
				return
			}
			request.Identity = claims
			request.User = uuid.MustParse(claims.UserID)
			request.Tenant = uuid.MustParse(claims.TenantID)
		}

		result, err := handler(request)
		if err != nil {
			status := WriteError(w, err)
			// If the client has gone away, its cancelled request is not a fault
			if status == http.StatusInternalServerError && r.Context().Err() == nil {
				rt.log.New(r.Context()).Error("Request failed", "method", r.Method, "path", loggedPath(r), "error", err)
			}
			return
		}
		writeResult(w, result)
	})
}

// HandleRaw registers a plain handler that does its own checks.
func (rt *Router) HandleRaw(pattern string, handler http.Handler) { rt.mux.Handle(pattern, handler) }

// Routes returns every route added with Handle.
func (rt *Router) Routes() []Route { return slices.Clone(rt.routes) }

// ServeHTTP implements http.Handler.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if cause := recover(); cause != nil {
			rt.log.New(r.Context()).Error("Panic recovered", "path", loggedPath(r), "error", fmt.Sprint(cause))
			WriteError(w, apperr.InternalError("internal error"))
		}
	}()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	rt.mux.ServeHTTP(w, r.WithContext(lang.With(r.Context(), lang.Parse(r.Header.Get("Accept-Language")))))
}

// Authenticate verifies the bearer token of a request.
func Authenticate(tokens *auth.JWTService, r *http.Request) (*auth.TokenClaims, error) {
	raw, err := auth.ExtractTokenFromHeader(r.Header.Get("Authorization"))
	if err != nil {
		return nil, apperr.Unauthorized("sign in to continue")
	}
	claims, err := tokens.ValidateAccessToken(raw)
	if err != nil {
		return nil, apperr.Unauthorized("your session has expired, sign in again")
	}
	return claims, nil
}

// Allowed reports whether a list of permissions grants one. Both parts of a granted
// permission can be a wildcard: "*", "*:read" or "client:*".
func Allowed(granted []string, permission string) bool {
	module, action, _ := strings.Cut(permission, ":")
	return slices.ContainsFunc(granted, func(p string) bool {
		if p == "*" {
			return true
		}
		m, a, _ := strings.Cut(p, ":")
		return (m == "*" || m == module) && (a == "*" || a == action)
	})
}

func writeResult(w http.ResponseWriter, result interface{}) {
	switch value := result.(type) {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case *Response:
		WriteJSON(w, value.Status, value.Body)
	case Redirect:
		w.Header().Set("Location", string(value))
		w.WriteHeader(http.StatusSeeOther)
	case *File:
		w.Header().Set("Content-Type", value.ContentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", value.Name))
		_, _ = w.Write(value.Data)
	default:
		WriteJSON(w, http.StatusOK, value)
	}
}

// WriteJSON sends a JSON response.
func WriteJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// WriteError sends an error response and returns its status. The text of unexpected
// errors is not sent, because it can reveal internals.
func WriteError(w http.ResponseWriter, err error) int {
	var app *apperr.Error
	if !errors.As(err, &app) {
		app = domainError(err)
	}
	status := app.StatusCode()
	message := app.Message
	if status >= http.StatusInternalServerError && status != http.StatusServiceUnavailable {
		message = "something went wrong, try again"
	}
	WriteJSON(w, status, map[string]interface{}{"code": app.Code, "message": message, "details": app.Details})
	return status
}

func domainError(err error) *apperr.Error {
	var (
		inventory *domain.InventoryError
		warehouse *domain.WarehouseError
		product   *domain.ProductError
		order     *domain.OrderError
		payment   *domain.PaymentError
		document  *domain.DocumentError
	)
	switch {
	case errors.As(err, &inventory), errors.As(err, &product), errors.As(err, &order):
		return apperr.Conflict("%s", err)
	case errors.As(err, &warehouse), errors.As(err, &payment), errors.As(err, &document):
		return apperr.InvalidArgument("%s", err)
	case errors.Is(err, context.DeadlineExceeded):
		return apperr.New(apperr.CodeDeadlineExceeded, "the request took too long")
	}
	return apperr.Wrapf(err, apperr.CodeInternalError, "internal error")
}

// CORS allows the listed browser origins.
func CORS(origins []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" && slices.Contains(origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, X-Request-ID")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Max-Age", "86400")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequestID gives each request an ID, reusing one that is already set, and logs the result.
func RequestID(log *logger.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 64 {
			raw := make([]byte, 16)
			_, _ = rand.Read(raw)
			id = hex.EncodeToString(raw)
			r.Header.Set("X-Request-ID", id)
		}
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		recorder.Header().Set("X-Request-ID", id)
		ctx := logger.WithRequestID(r.Context(), id)
		next.ServeHTTP(recorder, r.WithContext(ctx))
		log.New(ctx).Info("HTTP request", "method", r.Method, "path", loggedPath(r),
			"status", recorder.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

// loggedPath leaves out the token of a payment page, which is as good as a password.
func loggedPath(r *http.Request) string {
	if before, after, found := strings.Cut(r.URL.Path, "/pay/"); found {
		_, action, _ := strings.Cut(after, "/")
		return before + "/pay/***/" + action
	}
	return r.URL.Path
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the original writer, e.g. for WebSockets.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
