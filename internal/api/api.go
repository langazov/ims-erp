// Package api implements the HTTP endpoints of the ERP services. Each Register
// method adds the endpoints of one module, so a service serves only its own.
package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/internal/events"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/mail"
	"github.com/ims-erp/system/internal/payments"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/logger"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	base        = "/api/v1"
	maxRetries  = 5
	maxTextSize = 10_000
)

// API holds the stores that the endpoints work with.
type API struct {
	log       *logger.Logger
	publisher events.Publisher
	eventLog  *repository.TenantStore[Event]
	counter   *repository.Counter

	clients      *repository.TenantStore[domain.Client]
	products     *repository.TenantStore[domain.Product]
	categories   *repository.TenantStore[Category]
	prices       *repository.TenantStore[PriceChange]
	items        *repository.TenantStore[domain.InventoryItem]
	reservations *repository.TenantStore[domain.StockReservation]
	movements    *repository.TenantStore[domain.InventoryTransaction]
	counts       *repository.TenantStore[CycleCount]
	adjustments  *repository.TenantStore[StockAdjustment]
	warehouses   *repository.TenantStore[domain.Warehouse]
	locations    *repository.TenantStore[domain.WarehouseLocation]
	operations   *repository.TenantStore[domain.WarehouseOperation]
	orders       *repository.TenantStore[domain.Order]
	invoices     *repository.TenantStore[domain.Invoice]
	companies    *repository.TenantStore[domain.Company]
	suppliers    *repository.TenantStore[domain.Supplier]
	bills        *repository.TenantStore[domain.Bill]
	positions    *repository.TenantStore[domain.Position]
	projects     *repository.TenantStore[domain.Project]
	timeEntries  *repository.TenantStore[domain.TimeEntry]
	timers       *repository.TenantStore[domain.Timer]
	payments     *repository.TenantStore[domain.Payment]
	disputes     *repository.TenantStore[domain.Dispute]
	payouts      *repository.TenantStore[domain.Payout]
	payoutLines  *repository.TenantStore[domain.PayoutLine]
	stripeEvents *repository.TenantStore[StripeEvent]
	stripeSyncs  *repository.TenantStore[StripeSync]
	documents    *repository.TenantStore[Document]
	bankAccounts *repository.TenantStore[domain.BankAccount]
	statements   *repository.TenantStore[domain.BankStatement]
	bankLines    *repository.TenantStore[domain.BankLine]
	roles        *repository.TenantStore[StoredRole]
	dismissed    *repository.TenantStore[Dismissal]

	users    *auth.UserRepository
	auth     *auth.AuthService
	stripe   *payments.Stripe
	provider *einvoice.Provider
	mailer   Mailer
	// stripeTenant is the company that the Stripe account belongs to
	stripeTenant string
	files        FileStore
	linkKey      []byte
	publicURL    string
	jobs         chan struct{}
}

// Mailer sends email.
type Mailer interface {
	Send(ctx context.Context, message mail.Message) error
}

// Options holds what only some services need.
type Options struct {
	Stripe *payments.Stripe // nil if Stripe is not set up
	// StripeTenant is the company that the Stripe account belongs to. Others cannot use it.
	StripeTenant string
	Mailer       Mailer             // nil if no mail server is set up
	Provider     *einvoice.Provider // nil if no e-invoice provider is set up
	Files        FileStore          // stores uploaded documents
	LinkKey      []byte             // signs download links
	PublicURL    string             // where users open the frontend
}

func init() { decimal.MarshalJSONWithoutQuotes = true } // amounts are numbers in JSON

// New returns an API that uses the given database. Publisher may be nil.
func New(db *repository.MongoDB, publisher events.Publisher, log *logger.Logger, options Options) *API {
	return &API{
		log:          log,
		publisher:    publisher,
		eventLog:     repository.NewTenantStore[Event](db, "activity", "activity"),
		counter:      repository.NewCounter(db),
		clients:      repository.NewTenantStore[domain.Client](db, "clients", "client"),
		products:     repository.NewTenantStore[domain.Product](db, "products", "product"),
		categories:   repository.NewTenantStore[Category](db, "product_categories", "category"),
		prices:       repository.NewTenantStore[PriceChange](db, "product_prices", "price"),
		items:        repository.NewTenantStore[domain.InventoryItem](db, "inventory_items", "inventory item"),
		reservations: repository.NewTenantStore[domain.StockReservation](db, "stock_reservations", "reservation"),
		movements:    repository.NewTenantStore[domain.InventoryTransaction](db, "inventory_transactions", "transaction"),
		adjustments:  repository.NewTenantStore[StockAdjustment](db, "stock_adjustments", "adjustment"),
		counts:       repository.NewTenantStore[CycleCount](db, "cycle_counts", "cycle count"),
		warehouses:   repository.NewTenantStore[domain.Warehouse](db, "warehouses", "warehouse"),
		locations:    repository.NewTenantStore[domain.WarehouseLocation](db, "warehouse_locations", "location"),
		operations:   repository.NewTenantStore[domain.WarehouseOperation](db, "warehouse_operations", "operation"),
		orders:       repository.NewTenantStore[domain.Order](db, "orders", "order"),
		invoices:     repository.NewTenantStore[domain.Invoice](db, "invoices", "invoice"),
		companies:    repository.NewTenantStore[domain.Company](db, "companies", "company"),
		suppliers:    repository.NewTenantStore[domain.Supplier](db, "suppliers", "supplier"),
		bills:        repository.NewTenantStore[domain.Bill](db, "bills", "bill"),
		positions:    repository.NewTenantStore[domain.Position](db, "positions", "position"),
		projects:     repository.NewTenantStore[domain.Project](db, "projects", "project"),
		timeEntries:  repository.NewTenantStore[domain.TimeEntry](db, "time_entries", "time entry"),
		timers:       repository.NewTenantStore[domain.Timer](db, "timers", "timer"),
		payments:     repository.NewTenantStore[domain.Payment](db, "payments", "payment"),
		disputes:     repository.NewTenantStore[domain.Dispute](db, "disputes", "dispute"),
		payouts:      repository.NewTenantStore[domain.Payout](db, "payouts", "payout"),
		payoutLines:  repository.NewTenantStore[domain.PayoutLine](db, "payout_lines", "payout line"),
		stripeEvents: repository.NewTenantStore[StripeEvent](db, "stripe_events", "event"),
		stripeSyncs:  repository.NewTenantStore[StripeSync](db, "stripe_syncs", "comparison"),
		documents:    repository.NewTenantStore[Document](db, "documents", "document"),
		bankAccounts: repository.NewTenantStore[domain.BankAccount](db, "bank_accounts", "bank account"),
		statements:   repository.NewTenantStore[domain.BankStatement](db, "bank_statements", "bank statement"),
		bankLines:    repository.NewTenantStore[domain.BankLine](db, "bank_lines", "transaction"),
		roles:        repository.NewTenantStore[StoredRole](db, "roles", "role"),
		dismissed:    repository.NewTenantStore[Dismissal](db, "dismissed_notifications", "notification"),
		users:        auth.NewUserRepository(db),
		stripe:       options.Stripe,
		stripeTenant: options.StripeTenant,
		mailer:       options.Mailer,
		provider:     options.Provider,
		files:        options.Files,
		linkKey:      options.LinkKey,
		publicURL:    strings.TrimSuffix(options.PublicURL, "/"),
		jobs:         make(chan struct{}, 2),
	}
}

// EnsureIndexes creates the indexes the endpoints rely on.
func (a *API) EnsureIndexes(ctx context.Context) error {
	return errors.Join(
		a.users.EnsureIndexes(ctx),
		a.eventLog.EnsureIndex(ctx, false, "createdAt"),
		a.clients.EnsureIndex(ctx, true, "code"),
		a.products.EnsureIndex(ctx, true, "sku"),
		a.categories.EnsureIndex(ctx, true, "name"),
		a.prices.EnsureIndex(ctx, false, "productId"),
		a.items.EnsureIndex(ctx, true, "productId", "warehouseId", "locationId"),
		a.reservations.EnsureIndex(ctx, false, "referenceId", "status"),
		a.movements.EnsureIndex(ctx, false, "createdAt"),
		a.warehouses.EnsureIndex(ctx, true, "code"),
		a.locations.EnsureIndex(ctx, true, "warehouseId", "code"),
		a.operations.EnsureIndex(ctx, false, "warehouseId"),
		a.orders.EnsureIndex(ctx, true, "orderNumber"),
		a.invoices.EnsureIndex(ctx, true, "invoiceNumber"),
		a.invoices.EnsureIndex(ctx, false, "clientId"),
		a.invoices.EnsureIndex(ctx, false, "numberSeries", "sequence"),
		a.invoices.EnsureIndex(ctx, false, "correctsId"),
		a.invoices.EnsureIndex(ctx, false, "lines.projectId"),
		a.orders.EnsureIndex(ctx, false, "projectId"),
		a.bills.EnsureIndex(ctx, false, "projectId"),
		a.documents.EnsureIndex(ctx, false, "entityId"),
		a.suppliers.EnsureIndex(ctx, true, "key"),
		a.bills.EnsureIndex(ctx, true, "supplierId", "numberKey"),
		a.bills.EnsureIndex(ctx, false, "vatPeriod"),
		a.positions.EnsureIndex(ctx, true, "key"),
		a.projects.EnsureIndex(ctx, false, "clientId"),
		a.timeEntries.EnsureIndex(ctx, false, "userId", "date"),
		a.timeEntries.EnsureIndex(ctx, false, "projectId", "date"),
		a.timeEntries.EnsureIndex(ctx, false, "date"),
		a.timeEntries.EnsureIndex(ctx, false, "invoiceId"),
		a.timers.EnsureIndex(ctx, true, "userId"),
		a.payments.EnsureIndex(ctx, false, "invoiceId"),
		a.payments.EnsureIndex(ctx, false, "transactionId"),
		a.payments.EnsureIndex(ctx, false, "status"),
		a.invoices.EnsureLookup(ctx, "payToken"),
		a.disputes.EnsureIndex(ctx, true, "stripeId"),
		a.payouts.EnsureIndex(ctx, true, "stripeId"),
		a.payoutLines.EnsureIndex(ctx, false, "payoutId"),
		a.stripeEvents.EnsureIndex(ctx, false, "status", "nextAttempt"),
		a.stripeEvents.EnsureExpiry(ctx, "createdAt", stripeEventAge),
		a.documents.EnsureIndex(ctx, false, "createdAt"),
		a.bankAccounts.EnsureIndex(ctx, true, "iban", "currency"),
		a.statements.EnsureIndex(ctx, false, "accountId"),
		a.bankLines.EnsureIndex(ctx, true, "accountId", "key"),
		a.bankLines.EnsureIndex(ctx, false, "bookedOn"),
		a.bankLines.EnsureIndex(ctx, false, "iban"),
		a.bankLines.EnsureLookup(ctx, "autoMatch"),
		a.roles.EnsureIndex(ctx, true, "name"),
		a.dismissed.EnsureIndex(ctx, true, "userId", "notificationId"),
	)
}

// Event is an entry in the activity log.
type Event struct {
	ID         uuid.UUID `json:"id" bson:"_id"`
	TenantID   uuid.UUID `json:"-" bson:"tenantId"`
	Module     string    `json:"module" bson:"module"`
	Action     string    `json:"action" bson:"action"`
	EntityID   uuid.UUID `json:"entityId" bson:"entityId"`
	EntityName string    `json:"entityName" bson:"entityName"`
	Detail     string    `json:"detail" bson:"detail"`
	UserID     uuid.UUID `json:"userId" bson:"userId"`
	UserEmail  string    `json:"userEmail" bson:"userEmail"`
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`
}

// record notes a change in the activity log and announces it to other services.
// The change is already saved, so a failure here is logged and not returned.
func (a *API) record(r *httpapi.Request, module, action string, id uuid.UUID, name string, detail ...string) {
	email := ""
	if r.Identity != nil {
		email = r.Identity.Email
	}
	a.recordAs(r.Context(), r.Tenant, r.User, email, module, action, id, name, detail...)
}

func (a *API) recordAs(ctx context.Context, tenant, user uuid.UUID, email, module, action string, id uuid.UUID, name string, detail ...string) {
	event := &Event{
		ID: uuid.New(), TenantID: tenant, Module: module, Action: action,
		EntityID: id, EntityName: name, Detail: strings.Join(detail, " "), UserID: user, UserEmail: email, CreatedAt: now(),
	}
	if err := a.eventLog.Insert(ctx, event); err != nil {
		a.log.New(ctx).Error("Failed to record activity", "error", err)
	}
	if a.publisher == nil {
		return
	}
	envelope := events.NewEvent(id.String(), module, module+"."+action, tenant.String(), user.String(),
		map[string]interface{}{"name": name})
	if err := a.publisher.PublishEvent(ctx, envelope); err != nil {
		a.log.New(ctx).Error("Failed to publish event", "type", envelope.Type, "error", err)
	}
}

// mutate loads a document, changes it and saves it. If someone else saved it in the
// meantime it starts again, so concurrent changes are never lost.
func mutate[T any](ctx context.Context, store *repository.TenantStore[T], tenantID, id string, version func(*T) *int64, change func(*T) error) (*T, error) {
	var err error
	for range maxRetries {
		var doc *T
		if doc, err = store.Get(ctx, tenantID, id); err != nil {
			return nil, err
		}
		if err = change(doc); err != nil {
			return nil, err
		}
		current := version(doc)
		guard := bson.M{"version": *current}
		*current++
		err = store.Replace(ctx, tenantID, id, guard, doc)
		if err == nil {
			return doc, nil
		}
		if !apperr.Is(err, apperr.CodeConflict) {
			return nil, err
		}
	}
	return nil, err
}

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// convertPage changes the items of a page and keeps its totals.
func convertPage[T, V any](page *repository.Page[T], convert func(T) V) *repository.Page[V] {
	return &repository.Page[V]{
		Data: mapSlice(page.Data, convert), Total: page.Total,
		Page: page.Page, PageSize: page.PageSize, TotalPages: page.TotalPages,
	}
}

func mapSlice[T, V any](items []T, convert func(T) V) []V {
	result := make([]V, len(items))
	for i, item := range items {
		result[i] = convert(item)
	}
	return result
}

// names returns the name of each document with one of the IDs.
func names[T any](ctx context.Context, store *repository.TenantStore[T], tenantID string, ids []uuid.UUID, get func(T) (uuid.UUID, string)) (map[uuid.UUID]string, error) {
	result := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return result, nil
	}
	docs, err := store.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	for _, doc := range docs {
		id, name := get(doc)
		result[id] = name
	}
	return result, nil
}

func (a *API) clientNames(ctx context.Context, tenantID string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return names(ctx, a.clients, tenantID, ids, func(c domain.Client) (uuid.UUID, string) { return c.ID, c.Name })
}

func (a *API) userNames(ctx context.Context, tenantID string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return a.users.Names(ctx, tenantID, ids)
}

// clientSearch matches documents by their own fields or by the name of their client.
func (a *API) clientSearch(ctx context.Context, tenantID, text string, fields ...string) (bson.M, error) {
	filter := repository.SearchFilter(text, fields...)
	if len(filter) == 0 {
		return filter, nil
	}
	matches, err := a.clients.List(ctx, tenantID, repository.SearchFilter(text, "name"), repository.ListOptions{PageSize: 200})
	if err != nil {
		return nil, err
	}
	ids := mapSlice(matches.Data, func(c domain.Client) uuid.UUID { return c.ID })
	filter["$or"] = append(filter["$or"].([]bson.M), bson.M{"clientId": bson.M{"$in": ids}})
	return filter, nil
}

func checkText(field, value string, required bool) error {
	if required && value == "" {
		return apperr.InvalidArgument("%s is required", field)
	}
	if len(value) > maxTextSize {
		return apperr.InvalidArgument("%s is too long", field)
	}
	return nil
}

func checkAmount(field string, value decimal.Decimal) error {
	if e := value.Exponent(); e > 20 || e < -40 { // 1e999999999 would take all memory
		return apperr.InvalidArgument("%s is not a valid amount", field)
	}
	if value.IsNegative() {
		return apperr.InvalidArgument("%s cannot be negative", field)
	}
	if value.GreaterThan(decimal.New(1, 15)) {
		return apperr.InvalidArgument("%s is too large", field)
	}
	return nil
}

func parseID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, apperr.InvalidArgument("%s is not valid", field)
	}
	return id, nil
}

// parseDate accepts a date ("2026-01-31") or a full timestamp.
func parseDate(field, value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			parsed = parsed.UTC()
			return &parsed, nil
		}
	}
	return nil, apperr.InvalidArgument("%s is not a valid date", field)
}

func merge(filters ...bson.M) bson.M {
	result := bson.M{}
	for _, filter := range filters {
		for key, value := range filter {
			result[key] = value
		}
	}
	return result
}

// set assigns a value from a partial update if it was sent.
func set[T any](target *T, value *T) {
	if value != nil {
		*target = *value
	}
}
