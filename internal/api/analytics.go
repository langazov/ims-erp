package api

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// Dismissal remembers that a user has read a notification.
type Dismissal struct {
	ID             uuid.UUID `bson:"_id"`
	TenantID       uuid.UUID `bson:"tenantId"`
	UserID         uuid.UUID `bson:"userId"`
	NotificationID string    `bson:"notificationId"`
	CreatedAt      time.Time `bson:"createdAt"`
}

// Notification points out something that needs attention. It is worked out from the
// current data, so it disappears when the matter is settled.
type Notification struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // info, warning or error
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	URL       string    `json:"url"`
	Timestamp time.Time `json:"timestamp"`
	Read      bool      `json:"read"`
}

type point struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// RegisterAnalytics adds the reports, activity, search and notification endpoints.
func (a *API) RegisterAnalytics(rt *httpapi.Router) {
	analytics := base + "/analytics"
	rt.Handle("GET "+analytics+"/dashboard", "analytics:read", a.dashboard)
	rt.Handle("GET "+analytics+"/revenue", "analytics:read", a.revenueSeries)
	rt.Handle("GET "+analytics+"/sales", "analytics:read", a.sales)
	rt.Handle("GET "+analytics+"/top-clients", "analytics:read", a.topClients)
	rt.Handle("GET "+analytics+"/invoice-aging", "analytics:read", a.invoiceAging)
	rt.Handle("GET "+analytics+"/payment-methods", "analytics:read", a.paymentMethods)
	rt.Handle("GET "+analytics+"/order-fulfillment", "analytics:read", a.orderFulfillment)
	rt.Handle("GET "+analytics+"/inventory-turnover", "analytics:read", a.inventoryTurnover)
	rt.Handle("GET "+base+"/activity", "analytics:read", a.listActivity)
	rt.Handle("GET "+base+"/search", httpapi.SignedIn, a.search)
	rt.Handle("GET "+base+"/notifications", httpapi.SignedIn, a.listNotifications)
	rt.Handle("POST "+base+"/notifications/read", httpapi.SignedIn, a.readNotifications)
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// periodStart returns the first day of a named period, which includes today.
func periodStart(period string) (time.Time, error) {
	day := today()
	switch period {
	case "today":
		return day, nil
	case "week":
		return day.AddDate(0, 0, -6), nil
	case "", "month":
		return monthStart(day), nil
	case "quarter":
		return time.Date(day.Year(), (day.Month()-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC), nil
	case "year":
		return time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC), nil
	}
	return day, apperr.InvalidArgument("period is not valid")
}

// netPayment is what was kept of a payment. Older ones have no lost amount.
var netPayment = bson.M{"$subtract": bson.A{"$amount", bson.M{"$add": bson.A{"$refundedAmount", bson.M{"$ifNull": bson.A{"$lostAmount", decimal.Zero}}}}}}

func received(from, until time.Time) bson.M {
	return bson.M{"$match": bson.M{
		"status":      bson.M{"$in": bson.A{domain.PaymentStatusCompleted, domain.PaymentStatusRefunded}},
		"processedAt": bson.M{"$gte": from, "$lt": until},
	}}
}

// revenue is the money received in a period, less refunds.
func (a *API) revenue(ctx context.Context, tenantID string, from, until time.Time) (decimal.Decimal, error) {
	var rows []struct {
		Total decimal.Decimal `bson:"total"`
	}
	err := a.payments.Aggregate(ctx, tenantID, []bson.M{received(from, until), {"$group": bson.M{"_id": nil, "total": bson.M{"$sum": netPayment}}}}, &rows)
	if err != nil || len(rows) == 0 {
		return decimal.Zero, err
	}
	return rows[0].Total, nil
}

func (a *API) overdueInvoices(ctx context.Context, tenantID string) (int, decimal.Decimal, error) {
	var rows []struct {
		Count int             `bson:"count"`
		Total decimal.Decimal `bson:"total"`
	}
	err := a.invoices.Aggregate(ctx, tenantID, []bson.M{
		{"$match": bson.M{"status": domain.InvoiceStatusSent, "dueDate": bson.M{"$lt": today()}}},
		{"$group": bson.M{"_id": nil, "count": bson.M{"$sum": 1}, "total": bson.M{"$sum": "$amountDue"}}},
	}, &rows)
	if err != nil || len(rows) == 0 {
		return 0, decimal.Zero, err
	}
	return rows[0].Count, rows[0].Total, nil
}

func (a *API) dashboard(r *httpapi.Request) (interface{}, error) {
	ctx, tenantID := r.Context(), r.TenantID()
	day, month, end := today(), monthStart(today()), now().Add(time.Second)
	previous := month.AddDate(0, -1, 0)
	revenueToday, err := a.revenue(ctx, tenantID, day, end)
	if err != nil {
		return nil, err
	}
	thisMonth, err := a.revenue(ctx, tenantID, month, end)
	if err != nil {
		return nil, err
	}
	// Compare with the same number of days of the month before.
	until := previous.Add(end.Sub(month))
	if until.After(month) {
		until = month
	}
	lastMonth, err := a.revenue(ctx, tenantID, previous, until)
	if err != nil {
		return nil, err
	}
	growth := 0.0
	if lastMonth.IsPositive() {
		growth = thisMonth.Sub(lastMonth).Div(lastMonth).Mul(decimal.NewFromInt(100)).Round(1).InexactFloat64()
	}
	overdue, overdueAmount, err := a.overdueInvoices(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	low, err := a.lowProducts(ctx, tenantID, 100_000)
	if err != nil {
		return nil, err
	}
	result := map[string]interface{}{
		"revenueToday": revenueToday, "revenueThisMonth": thisMonth, "revenueGrowthPct": growth,
		"overdueInvoices": overdue, "overdueAmount": overdueAmount, "lowStockItems": len(low),
	}
	existing := bson.M{"$ne": domain.ClientStatusMerged}
	for name, count := range map[string]func() (int64, error){
		"pendingOrders": func() (int64, error) {
			return a.orders.Count(ctx, tenantID, bson.M{"status": domain.OrderStatusPending})
		},
		"activeOrders": func() (int64, error) {
			return a.orders.Count(ctx, tenantID, bson.M{"status": bson.M{"$in": bson.A{domain.OrderStatusPending, domain.OrderStatusConfirmed, domain.OrderStatusProcessing, domain.OrderStatusShipped}}})
		},
		"totalClients": func() (int64, error) { return a.clients.Count(ctx, tenantID, bson.M{"status": existing}) },
		"newClientsThisMonth": func() (int64, error) {
			return a.clients.Count(ctx, tenantID, bson.M{"status": existing, "createdAt": bson.M{"$gte": month}})
		},
	} {
		if result[name], err = count(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (a *API) revenueSeries(r *httpapi.Request) (interface{}, error) {
	period := cmp.Or(r.Query("period"), "daily")
	until, err := parseDate("end date", r.Query("dateTo"))
	if err != nil {
		return nil, err
	}
	from, err := parseDate("start date", r.Query("dateFrom"))
	if err != nil {
		return nil, err
	}
	last := today()
	if until != nil {
		last = until.Truncate(24 * time.Hour)
	}
	var next func(time.Time) time.Time
	var bucket func(time.Time) time.Time
	var first time.Time
	switch period {
	case "daily":
		bucket = func(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }
		next = func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
		first = last.AddDate(0, 0, -29)
	case "weekly":
		bucket = func(t time.Time) time.Time {
			t = t.UTC().Truncate(24 * time.Hour)
			return t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
		}
		next = func(t time.Time) time.Time { return t.AddDate(0, 0, 7) }
		first = last.AddDate(0, 0, -7*11)
	case "monthly":
		bucket = func(t time.Time) time.Time { return monthStart(t.UTC()) }
		next = func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }
		first = monthStart(last).AddDate(0, -11, 0)
	default:
		return nil, apperr.InvalidArgument("period is not valid")
	}
	if from != nil {
		first = *from
	}
	first = bucket(first)
	if first.After(last) || last.Sub(first) > 5*366*24*time.Hour {
		return nil, apperr.InvalidArgument("the date range is not valid")
	}

	series := func(first, last time.Time) ([]point, error) {
		var rows []struct {
			Day   time.Time       `bson:"_id"`
			Total decimal.Decimal `bson:"total"`
		}
		err := a.payments.Aggregate(r.Context(), r.TenantID(), []bson.M{received(first, next(bucket(last))), {"$group": bson.M{
			"_id": bson.M{"$dateTrunc": bson.M{"date": "$processedAt", "unit": "day"}}, "total": bson.M{"$sum": netPayment}}}}, &rows)
		if err != nil {
			return nil, err
		}
		totals := map[time.Time]decimal.Decimal{}
		for _, row := range rows {
			totals[bucket(row.Day)] = totals[bucket(row.Day)].Add(row.Total)
		}
		points := []point{}
		for at := first; !at.After(last); at = next(at) {
			points = append(points, point{at.Format(time.DateOnly), totals[at].InexactFloat64()})
		}
		return points, nil
	}
	current, err := series(first, last)
	if err != nil {
		return nil, err
	}
	// The same number of periods before the first one.
	start := first
	switch period {
	case "daily":
		start = first.AddDate(0, 0, -len(current))
	case "weekly":
		start = first.AddDate(0, 0, -7*len(current))
	case "monthly":
		start = first.AddDate(0, -len(current), 0)
	}
	previous, err := series(start, first.Add(-time.Second))
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"current": current, "previous": previous, "period": period}, nil
}

type dailyOrders struct {
	Date      string `json:"date"`
	Created   int    `json:"created"`
	Delivered int    `json:"delivered"`
}

type soldProduct struct {
	ProductID uuid.UUID       `json:"productId"`
	Name      string          `json:"name"`
	Quantity  int             `json:"quantity"`
	Amount    decimal.Decimal `json:"amount"`
}

type soldCategory struct {
	Category string          `json:"category"`
	Amount   decimal.Decimal `json:"amount"`
}

// sales reports orders per day for two weeks, what was ordered in a period and how
// many products are in stock now. Cancelled orders do not count as sales.
func (a *API) sales(r *httpapi.Request) (interface{}, error) {
	from, err := periodStart(r.Query("period"))
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()

	const days = 14
	first := today().AddDate(0, 0, 1-days)
	perDay := func(field string) (map[string]int, error) {
		var rows []struct {
			Day   time.Time `bson:"_id"`
			Count int       `bson:"count"`
		}
		err := a.orders.Aggregate(ctx, tenantID, []bson.M{{"$match": bson.M{field: bson.M{"$gte": first}}},
			{"$group": bson.M{"_id": bson.M{"$dateTrunc": bson.M{"date": "$" + field, "unit": "day"}}, "count": bson.M{"$sum": 1}}}}, &rows)
		counts := map[string]int{}
		for _, row := range rows {
			counts[row.Day.UTC().Format(time.DateOnly)] = row.Count
		}
		return counts, err
	}
	created, err := perDay("createdAt")
	if err != nil {
		return nil, err
	}
	delivered, err := perDay("deliveredDate")
	if err != nil {
		return nil, err
	}
	orders := make([]dailyOrders, days)
	for i := range orders {
		date := first.AddDate(0, 0, i).Format(time.DateOnly)
		orders[i] = dailyOrders{date, created[date], delivered[date]}
	}

	var sold []struct {
		Key struct {
			ProductID uuid.UUID `bson:"productId"`
			Name      string    `bson:"name"` // only for items that are not in the catalog
		} `bson:"_id"`
		Name     string          `bson:"name"`
		Quantity int             `bson:"quantity"`
		Amount   decimal.Decimal `bson:"amount"`
	}
	err = a.orders.Aggregate(ctx, tenantID, []bson.M{
		{"$match": bson.M{"createdAt": bson.M{"$gte": from}, "status": bson.M{"$ne": domain.OrderStatusCancelled}}},
		{"$unwind": "$lines"},
		{"$group": bson.M{
			"_id":  bson.M{"productId": "$lines.productId", "name": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$lines.productId", uuid.Nil}}, "$lines.name", ""}}},
			"name": bson.M{"$last": "$lines.name"}, "quantity": bson.M{"$sum": "$lines.quantity"}, "amount": bson.M{"$sum": "$lines.rowTotal"},
		}},
		{"$sort": bson.D{{Key: "quantity", Value: -1}, {Key: "name", Value: 1}}},
	}, &sold)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for _, row := range sold {
		ids = append(ids, row.Key.ProductID)
	}
	products, err := a.products.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	categories, err := a.categories.Find(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}
	names, categoryOf := map[string]string{}, map[uuid.UUID]string{}
	for _, category := range categories {
		names[category.Slug] = category.Name
	}
	for _, product := range products {
		slug := string(product.Category)
		categoryOf[product.ID] = cmp.Or(names[slug], slug)
	}
	top, amounts := []soldProduct{}, map[string]decimal.Decimal{}
	for _, row := range sold {
		if len(top) < 5 {
			top = append(top, soldProduct{row.Key.ProductID, row.Name, row.Quantity, row.Amount})
		}
		category := cmp.Or(categoryOf[row.Key.ProductID], "Other")
		amounts[category] = amounts[category].Add(row.Amount)
	}
	byCategory := []soldCategory{}
	for category, amount := range amounts {
		byCategory = append(byCategory, soldCategory{category, amount})
	}
	slices.SortFunc(byCategory, func(x, y soldCategory) int {
		return cmp.Or(y.Amount.Cmp(x.Amount), strings.Compare(x.Category, y.Category))
	})

	tracked, err := a.products.Count(ctx, tenantID, bson.M{"status": domain.ProductStatusActive, "inventory.trackInventory": true})
	if err != nil {
		return nil, err
	}
	low, err := a.lowProducts(ctx, tenantID, 100_000)
	if err != nil {
		return nil, err
	}
	out := 0
	for _, product := range low {
		if product.AvailableQuantity <= 0 {
			out++
		}
	}
	return map[string]interface{}{
		"orders": orders, "products": top, "categories": byCategory,
		"stock": map[string]int{"available": int(tracked) - len(low), "low": len(low) - out, "out": out},
	}, nil
}

func (a *API) topClients(r *httpapi.Request) (interface{}, error) {
	from, err := periodStart(r.Query("period"))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ClientID uuid.UUID       `bson:"_id"`
		Total    decimal.Decimal `bson:"total"`
		Invoices []uuid.UUID     `bson:"invoices"`
		Last     time.Time       `bson:"last"`
	}
	err = a.payments.Aggregate(r.Context(), r.TenantID(), []bson.M{received(from, now().Add(time.Second)),
		{"$group": bson.M{"_id": "$clientId", "total": bson.M{"$sum": netPayment}, "invoices": bson.M{"$addToSet": "$invoiceId"}, "last": bson.M{"$max": "$processedAt"}}},
		{"$match": bson.M{"total": bson.M{"$gt": decimal.Zero}}},
		{"$sort": bson.M{"total": -1}}, {"$limit": min(max(r.QueryInt("limit", 10), 1), 100)},
	}, &rows)
	if err != nil {
		return nil, err
	}
	type client struct {
		ClientID     uuid.UUID       `json:"clientId"`
		ClientName   string          `json:"clientName"`
		TotalRevenue decimal.Decimal `json:"totalRevenue"`
		InvoiceCount int             `json:"invoiceCount"`
		LastActivity time.Time       `json:"lastActivity"`
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ClientID
	}
	known, err := a.clientNames(r.Context(), r.TenantID(), ids)
	if err != nil {
		return nil, err
	}
	result := make([]client, len(rows))
	for i, row := range rows {
		result[i] = client{row.ClientID, known[row.ClientID], row.Total, len(row.Invoices), row.Last}
	}
	return result, nil
}

func (a *API) invoiceAging(r *httpapi.Request) (interface{}, error) {
	invoices, err := a.invoices.Find(r.Context(), r.TenantID(), bson.M{"status": domain.InvoiceStatusSent})
	if err != nil {
		return nil, err
	}
	buckets := map[string]decimal.Decimal{"current": decimal.Zero, "days1_30": decimal.Zero, "days31_60": decimal.Zero, "days61_90": decimal.Zero, "over90": decimal.Zero}
	total := decimal.Zero
	for _, invoice := range invoices {
		days := 0
		if invoice.DueDate != nil {
			days = int(today().Sub(invoice.DueDate.Truncate(24*time.Hour)).Hours() / 24)
		}
		name := "over90"
		switch {
		case days <= 0:
			name = "current"
		case days <= 30:
			name = "days1_30"
		case days <= 60:
			name = "days31_60"
		case days <= 90:
			name = "days61_90"
		}
		buckets[name] = buckets[name].Add(invoice.AmountDue)
		total = total.Add(invoice.AmountDue)
	}
	buckets["totalOutstanding"] = total
	return buckets, nil
}

func (a *API) paymentMethods(r *httpapi.Request) (interface{}, error) {
	from, err := periodStart(r.Query("period"))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Method     string          `bson:"_id" json:"method"`
		Count      int             `bson:"count" json:"count"`
		Amount     decimal.Decimal `bson:"amount" json:"amount"`
		Percentage float64         `bson:"-" json:"percentage"`
	}
	err = a.payments.Aggregate(r.Context(), r.TenantID(), []bson.M{received(from, now().Add(time.Second)),
		{"$group": bson.M{"_id": "$method", "count": bson.M{"$sum": 1}, "amount": bson.M{"$sum": netPayment}}}, {"$sort": bson.M{"amount": -1}}}, &rows)
	if err != nil {
		return nil, err
	}
	total := decimal.Zero
	for _, row := range rows {
		total = total.Add(row.Amount)
	}
	for i := range rows {
		if total.IsPositive() {
			rows[i].Percentage = rows[i].Amount.Div(total).Mul(decimal.NewFromInt(100)).Round(1).InexactFloat64()
		}
	}
	return append(rows[:0:0], rows...), nil
}

func (a *API) orderFulfillment(r *httpapi.Request) (interface{}, error) {
	from, err := periodStart(r.Query("period"))
	if err != nil {
		return nil, err
	}
	orders, err := a.orders.Find(r.Context(), r.TenantID(), bson.M{"createdAt": bson.M{"$gte": from}})
	if err != nil {
		return nil, err
	}
	fulfilled, cancelled, shipped := 0, 0, 0
	var days float64
	for _, order := range orders {
		switch order.Status {
		case domain.OrderStatusShipped, domain.OrderStatusDelivered, domain.OrderStatusCompleted:
			fulfilled++
		case domain.OrderStatusCancelled:
			cancelled++
		}
		if order.ShippedDate != nil {
			shipped++
			days += order.ShippedDate.Sub(order.CreatedAt).Hours() / 24
		}
	}
	rate, average := 0.0, 0.0
	if wanted := len(orders) - cancelled; wanted > 0 {
		rate = float64(fulfilled) / float64(wanted) * 100
	}
	if shipped > 0 {
		average = days / float64(shipped)
	}
	return map[string]interface{}{"totalOrders": len(orders), "fulfilled": fulfilled, "pending": len(orders) - fulfilled - cancelled, "cancelled": cancelled,
		"fulfillmentRate": round1(rate), "avgFulfillmentDays": round1(average)}, nil
}

func round1(value float64) float64 { return decimal.NewFromFloat(value).Round(1).InexactFloat64() }

// inventoryTurnover compares what left the warehouses in the last 90 days with what is
// there now.
func (a *API) inventoryTurnover(r *httpapi.Request) (interface{}, error) {
	const days = 90
	match := bson.M{}
	if warehouse := r.Query("warehouseId"); warehouse != "" {
		match["warehouseId"] = warehouse
	}
	stock, err := tally(r.Context(), a.items, r.TenantID(), match, "productId", "$quantity")
	if err != nil {
		return nil, err
	}
	sold, err := tally(r.Context(), a.movements, r.TenantID(), merge(match, bson.M{"movementType": domain.MovementTypeShipment, "createdAt": bson.M{"$gte": now().AddDate(0, 0, -days)}}),
		"productId", bson.M{"$abs": "$quantity"})
	if err != nil {
		return nil, err
	}
	onHand, shipped, slow := 0, 0, 0
	for product, quantity := range stock {
		onHand += quantity
		if quantity > 0 && sold[product] == 0 {
			slow++
		}
	}
	for _, quantity := range sold {
		shipped += quantity
	}
	rate, inStock := 0.0, 0.0
	if onHand > 0 {
		rate = float64(shipped) / float64(onHand) * 365 / days
	}
	if rate > 0 {
		inStock = 365 / rate
	}
	return map[string]interface{}{"turnoverRate": round1(rate), "avgDaysInStock": round1(inStock), "slowMovingItems": slow}, nil
}

func (a *API) listActivity(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	for _, field := range []string{"module", "entityId", "userId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	return a.eventLog.List(r.Context(), r.TenantID(), filter, r.ListOptions(nil))
}

type searchResult struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	URL      string `json:"url"`
}

// search looks in every module that the caller may read.
func (a *API) search(r *httpapi.Request) (interface{}, error) {
	text := r.Query("q")
	results := []searchResult{}
	if len(text) < 2 {
		return results, nil
	}
	ctx, tenantID, few := r.Context(), r.TenantID(), repository.ListOptions{PageSize: 5}
	allowed := func(module string) bool { return httpapi.Allowed(r.Identity.Permissions, module+":read") }
	if allowed("client") {
		page, err := a.clients.List(ctx, tenantID, merge(repository.SearchFilter(text, "name", "email", "code"), bson.M{"status": bson.M{"$ne": domain.ClientStatusMerged}}), few)
		if err != nil {
			return nil, err
		}
		for _, c := range page.Data {
			results = append(results, searchResult{c.ID.String(), "client", c.Name, c.Email, "/clients/" + c.ID.String()})
		}
	}
	if allowed("product") {
		page, err := a.products.List(ctx, tenantID, repository.SearchFilter(text, "name", "sku"), few)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Data {
			results = append(results, searchResult{p.ID.String(), "product", p.Name, p.SKU, "/products/" + p.ID.String()})
		}
	}
	if allowed("order") {
		filter, err := a.clientSearch(ctx, tenantID, text, "orderNumber")
		if err != nil {
			return nil, err
		}
		page, err := a.orders.List(ctx, tenantID, filter, few)
		if err != nil {
			return nil, err
		}
		for _, o := range page.Data {
			results = append(results, searchResult{o.ID.String(), "order", o.OrderNumber, o.Total.StringFixed(2) + " " + o.Currency, "/orders/" + o.ID.String()})
		}
	}
	if allowed("invoice") {
		filter, err := a.clientSearch(ctx, tenantID, text, "invoiceNumber")
		if err != nil {
			return nil, err
		}
		page, err := a.invoices.List(ctx, tenantID, filter, few)
		if err != nil {
			return nil, err
		}
		for _, i := range page.Data {
			results = append(results, searchResult{i.ID.String(), "invoice", i.InvoiceNumber, i.Total.StringFixed(2) + " " + i.Currency, "/invoices/" + i.ID.String()})
		}
	}
	if allowed("time") {
		filter, err := a.clientSearch(ctx, tenantID, text, "name")
		if err != nil {
			return nil, err
		}
		if !managesTime(r) {
			filter["members.userId"] = r.User
		}
		page, err := a.projects.List(ctx, tenantID, filter, few)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Data {
			results = append(results, searchResult{p.ID.String(), "project", p.Name, p.Description, "/time/projects/" + p.ID.String()})
		}
	}
	if allowed("document") {
		page, err := a.documents.List(ctx, tenantID, repository.SearchFilter(text, "name", "tags", "text"), few)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Data {
			results = append(results, searchResult{d.ID.String(), "document", d.Name, d.Type, "/documents/" + d.ID.String()})
		}
	}
	if allowed("user") {
		users, _, err := a.users.List(ctx, tenantID, repository.SearchFilter(text, "email", "firstname", "lastname"), repository.ListOptions{Page: 1, PageSize: 5})
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			view := newUserView(u)
			results = append(results, searchResult{u.ID.String(), "user", cmp.Or(view.Name, u.Email), u.Email, "/users/" + u.ID.String()})
		}
	}
	return results, nil
}

func (a *API) notifications(r *httpapi.Request) ([]Notification, error) {
	ctx, tenantID := r.Context(), r.TenantID()
	allowed := func(module string) bool { return httpapi.Allowed(r.Identity.Permissions, module+":read") }
	latest := repository.ListOptions{PageSize: 20}
	result := []Notification{}
	if allowed("invoice") {
		page, err := a.invoices.List(ctx, tenantID, bson.M{"status": domain.InvoiceStatusSent, "dueDate": bson.M{"$lt": today()}}, repository.ListOptions{PageSize: 20, SortBy: "dueDate"})
		if err != nil {
			return nil, err
		}
		for _, i := range page.Data {
			result = append(result, Notification{ID: "overdue-" + i.ID.String(), Type: "error", Title: "Invoice " + i.InvoiceNumber + " is overdue",
				Message: i.AmountDue.StringFixed(2) + " " + i.Currency + " was due on " + i.DueDate.Format("2 January 2006"), URL: "/invoices/" + i.ID.String(), Timestamp: i.DueDate.AddDate(0, 0, 1)})
		}
	}
	if allowed("payment") {
		list, err := a.paymentNotifications(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		result = append(result, list...)
	}
	if allowed("product") {
		low, err := a.lowProducts(ctx, tenantID, 20)
		if err != nil {
			return nil, err
		}
		for _, p := range low {
			title, kind := p.Name+" is running low", "warning"
			if p.AvailableQuantity <= 0 {
				title, kind = p.Name+" is out of stock", "error"
			}
			// The state is part of the ID, so reading "low" does not hide "out of stock".
			result = append(result, Notification{ID: "stock-" + kind + "-" + p.ID.String(), Type: kind, Title: title,
				Message: fmt.Sprintf("%d available, the threshold is %d", p.AvailableQuantity, p.LowStockThreshold), URL: "/products/" + p.ID.String(), Timestamp: p.UpdatedAt})
		}
	}
	if allowed("order") {
		page, err := a.orders.List(ctx, tenantID, bson.M{"status": domain.OrderStatusPending}, latest)
		if err != nil {
			return nil, err
		}
		for _, o := range page.Data {
			result = append(result, Notification{ID: "order-" + o.ID.String(), Type: "info", Title: "Order " + o.OrderNumber + " needs confirmation",
				Message: o.Total.StringFixed(2) + " " + o.Currency, URL: "/orders/" + o.ID.String(), Timestamp: o.CreatedAt})
		}
	}
	if managesTime(r) {
		submitted, err := a.timeEntries.List(ctx, tenantID, bson.M{"status": domain.TimeStatusSubmitted}, repository.ListOptions{PageSize: 1, SortBy: "updatedAt"})
		if err != nil {
			return nil, err
		}
		if len(submitted.Data) > 0 { // the newest entry is part of the ID, so new time is announced again
			newest := submitted.Data[0]
			result = append(result, Notification{ID: "time-" + newest.ID.String(), Type: "info", Title: "Time needs approval",
				Message: fmt.Sprintf("%d time entries", submitted.Total), URL: "/time/approvals", Timestamp: newest.UpdatedAt})
		}
	}
	if allowed("inventory") {
		page, err := a.adjustments.List(ctx, tenantID, bson.M{"status": "pending"}, latest)
		if err != nil {
			return nil, err
		}
		if err := a.nameAdjustments(ctx, tenantID, page.Data); err != nil {
			return nil, err
		}
		for _, s := range page.Data {
			result = append(result, Notification{ID: "adjustment-" + s.ID.String(), Type: "info", Title: "Stock adjustment needs approval",
				Message: fmt.Sprintf("%s: %+d, requested by %s", s.ProductName, s.Difference, s.RequestedBy), URL: "/inventory/adjustments", Timestamp: s.CreatedAt})
		}
	}
	return result, nil
}

func (a *API) listNotifications(r *httpapi.Request) (interface{}, error) {
	list, err := a.notifications(r)
	if err != nil {
		return nil, err
	}
	read, err := a.dismissed.Find(r.Context(), r.TenantID(), bson.M{"userId": r.User})
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Read = slices.ContainsFunc(read, func(d Dismissal) bool { return d.NotificationID == list[i].ID })
	}
	slices.SortStableFunc(list, func(x, y Notification) int { return y.Timestamp.Compare(x.Timestamp) })
	return list, nil
}

// readNotifications marks notifications as read, or all of them if no IDs are given.
func (a *API) readNotifications(r *httpapi.Request) (interface{}, error) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	list, err := a.notifications(r)
	if err != nil {
		return nil, err
	}
	for _, notification := range list {
		if len(in.IDs) > 0 && !slices.Contains(in.IDs, notification.ID) {
			continue
		}
		err := a.dismissed.Insert(r.Context(), &Dismissal{ID: uuid.New(), TenantID: r.Tenant, UserID: r.User, NotificationID: notification.ID, CreatedAt: now()})
		if err != nil && !apperr.Is(err, apperr.CodeAlreadyExists) {
			return nil, err
		}
	}
	return nil, nil
}
