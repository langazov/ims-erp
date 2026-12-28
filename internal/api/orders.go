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
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const maxLines = 500

type orderItemView struct {
	ProductID   *uuid.UUID      `json:"productId"`
	SKU         string          `json:"sku"`
	ProductName string          `json:"productName"`
	Quantity    int             `json:"quantity"`
	UnitPrice   decimal.Decimal `json:"unitPrice"`
	Total       decimal.Decimal `json:"total"`
}

type orderView struct {
	ID              uuid.UUID          `json:"id"`
	TenantID        uuid.UUID          `json:"tenantId"`
	OrderNumber     string             `json:"orderNumber"`
	ClientID        uuid.UUID          `json:"clientId"`
	ClientName      string             `json:"clientName"`
	Status          domain.OrderStatus `json:"status"`
	Items           []orderItemView    `json:"items"`
	Subtotal        decimal.Decimal    `json:"subtotal"`
	Tax             decimal.Decimal    `json:"tax"`
	Total           decimal.Decimal    `json:"total"`
	Currency        string             `json:"currency"`
	ShippingAddress *domain.Address    `json:"shippingAddress"`
	TrackingNumber  string             `json:"trackingNumber"`
	Carrier         string             `json:"carrier"`
	InvoiceID       *uuid.UUID         `json:"invoiceId"`
	ProjectID       *uuid.UUID         `json:"projectId"`
	ProjectName     string             `json:"projectName"`
	Notes           string             `json:"notes"`
	ShippedAt       *time.Time         `json:"shippedAt"`
	DeliveredAt     *time.Time         `json:"deliveredAt"`
	CreatedAt       time.Time          `json:"createdAt"`
	UpdatedAt       time.Time          `json:"updatedAt"`
}

func orderVersion(o *domain.Order) *int64 { return &o.Version }

// orderSteps lists the statuses an order can go to from each status.
var orderSteps = map[domain.OrderStatus][]domain.OrderStatus{
	domain.OrderStatusPending:    {domain.OrderStatusConfirmed, domain.OrderStatusCancelled},
	domain.OrderStatusConfirmed:  {domain.OrderStatusProcessing, domain.OrderStatusCancelled},
	domain.OrderStatusProcessing: {domain.OrderStatusShipped, domain.OrderStatusCancelled},
	domain.OrderStatusShipped:    {domain.OrderStatusDelivered},
}

// RegisterOrders adds the order endpoints.
func (a *API) RegisterOrders(rt *httpapi.Router) {
	orders := base + "/orders"
	rt.Handle("GET "+orders, "order:read", a.listOrders)
	rt.Handle("POST "+orders, "order:write", a.createOrder)
	rt.Handle("GET "+orders+"/report/summary", "order:read", a.orderSummary)
	rt.Handle("GET "+orders+"/{id}", "order:read", a.getOrder)
	rt.Handle("PATCH "+orders+"/{id}", "order:write", a.updateOrder)
	rt.Handle("PUT "+orders+"/{id}/project", "order:write", a.setOrderProject)
	rt.Handle("DELETE "+orders+"/{id}", "order:delete", a.deleteOrder)
	rt.Handle("POST "+orders+"/{id}/invoice", "invoice:write", a.invoiceOrder)
}

func (a *API) orderViews(ctx context.Context, tenantID string, orders []domain.Order) ([]orderView, error) {
	clients, err := a.clientNames(ctx, tenantID, mapSlice(orders, func(o domain.Order) uuid.UUID { return o.ClientID }))
	if err != nil {
		return nil, err
	}
	var projectIDs []uuid.UUID
	for _, order := range orders {
		if order.ProjectID != nil {
			projectIDs = append(projectIDs, *order.ProjectID)
		}
	}
	projects, err := a.projectNames(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, err
	}
	return mapSlice(orders, func(o domain.Order) orderView {
		return orderView{ProjectID: o.ProjectID, ProjectName: projects[deref(o.ProjectID)],
			ID: o.ID, TenantID: o.TenantID, OrderNumber: o.OrderNumber, ClientID: o.ClientID, ClientName: clients[o.ClientID], Status: o.Status,
			Subtotal: o.Subtotal, Tax: o.TaxTotal, Total: o.Total, Currency: o.Currency, ShippingAddress: o.ShippingAddress,
			TrackingNumber: o.TrackingNumber, Carrier: o.ShippingProvider, InvoiceID: o.InvoiceID, Notes: o.Notes,
			ShippedAt: o.ShippedDate, DeliveredAt: o.DeliveredDate, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
			Items: mapSlice(o.Lines, func(l domain.OrderLine) orderItemView {
				view := orderItemView{SKU: l.SKU, ProductName: l.Name, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Total: l.RowTotal}
				if l.ProductID != uuid.Nil {
					view.ProductID = &l.ProductID
				}
				return view
			}),
		}
	}), nil
}

func (a *API) orderView(ctx context.Context, order *domain.Order) (*orderView, error) {
	views, err := a.orderViews(ctx, order.TenantID.String(), []domain.Order{*order})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listOrders(r *httpapi.Request) (interface{}, error) {
	filter, err := a.clientSearch(r.Context(), r.TenantID(), r.Query("search"), "orderNumber")
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"status", "clientId", "projectId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if err := dateRange(r, filter, "createdAt"); err != nil {
		return nil, err
	}
	page, err := a.orders.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"orderNumber": "orderNumber", "status": "status", "total": "total", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.orderViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Order) orderView { index++; return views[index-1] }), nil
}

func (a *API) loadOrder(r *httpapi.Request) (*domain.Order, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.orders.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getOrder(r *httpapi.Request) (interface{}, error) {
	order, err := a.loadOrder(r)
	if err != nil {
		return nil, err
	}
	return a.orderView(r.Context(), order)
}

// activeClient returns a client that may be billed.
func (a *API) activeClient(ctx context.Context, tenantID string, id uuid.UUID) (*clientView, error) {
	client, err := a.clients.Get(ctx, tenantID, id.String())
	if err != nil {
		return nil, err
	}
	if client.Status != domain.ClientStatusActive {
		return nil, apperr.Conflict("the client %s is %s", client.Name, client.Status)
	}
	return a.clientView(ctx, client)
}

// unitPrice returns the price of a product for a quantity, with sales and price tiers.
func unitPrice(p *domain.Product, quantity int, at time.Time) decimal.Decimal {
	price := p.Pricing.ListPrice
	if onSale(p.Pricing, at) {
		price = decimal.Min(price, p.Pricing.SalePrice)
	}
	for _, tier := range p.PriceTiers {
		if quantity >= tier.MinQuantity {
			price = decimal.Min(price, tier.Price)
		}
	}
	return price
}

func (a *API) createOrder(r *httpapi.Request) (interface{}, error) {
	var in struct {
		ClientID uuid.UUID `json:"clientId"`
		Items    []struct {
			ProductID   string           `json:"productId"`
			ProductName string           `json:"productName"`
			Quantity    decimal.Decimal  `json:"quantity"`
			UnitPrice   *decimal.Decimal `json:"unitPrice"`
		} `json:"items"`
		ShippingAddress *domain.Address  `json:"shippingAddress"`
		TaxRate         *decimal.Decimal `json:"taxRate"`
		Notes           string           `json:"notes"`
		ProjectID       *uuid.UUID       `json:"projectId"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if len(in.Items) == 0 || len(in.Items) > maxLines {
		return nil, apperr.InvalidArgument("an order needs between 1 and %d items", maxLines)
	}
	if err := checkText("notes", in.Notes, false); err != nil {
		return nil, err
	}
	client, err := a.activeClient(r.Context(), r.TenantID(), in.ClientID)
	if err != nil {
		return nil, err
	}
	if err := a.checkProject(r, in.ProjectID, &client.ID); err != nil {
		return nil, err
	}
	order, err := domain.NewOrder(r.Tenant, client.ID, r.User, domain.OrderTypeStandard, domain.OrderSourceWeb, domain.DefaultCurrency)
	if err != nil {
		return nil, err
	}
	order.Status = domain.OrderStatusPending
	order.Notes = in.Notes
	order.ProjectID = in.ProjectID
	order.ShippingAddress = in.ShippingAddress
	for i, item := range in.Items {
		if !item.Quantity.IsInteger() || !item.Quantity.IsPositive() || item.Quantity.GreaterThan(decimal.NewFromInt(maxQuantity)) {
			return nil, apperr.InvalidArgument("item %d: quantity must be a whole number above 0", i+1)
		}
		line := domain.OrderLine{Name: strings.TrimSpace(item.ProductName), Quantity: int(item.Quantity.IntPart())}
		if item.ProductID != "" {
			productID, err := parseID("product", item.ProductID)
			if err != nil {
				return nil, err
			}
			product, err := a.products.Get(r.Context(), r.TenantID(), productID.String())
			if err != nil {
				return nil, err
			}
			if product.Status != domain.ProductStatusActive {
				return nil, apperr.Conflict("%s is not for sale", product.Name)
			}
			line.ProductID, line.SKU, line.Name, line.UnitCost = product.ID, product.SKU, product.Name, product.Cost
			line.UnitPrice = unitPrice(product, line.Quantity, now())
		} else if item.UnitPrice == nil {
			return nil, apperr.InvalidArgument("item %d: unit price is required", i+1)
		}
		set(&line.UnitPrice, item.UnitPrice)
		if err := cmp.Or(checkText("product name", line.Name, true), checkAmount("unit price", line.UnitPrice)); err != nil {
			return nil, err
		}
		order.AddLine(line)
	}
	if in.TaxRate != nil && !in.TaxRate.IsZero() {
		if in.TaxRate.IsNegative() || in.TaxRate.GreaterThan(decimal.NewFromInt(100)) {
			return nil, apperr.InvalidArgument("tax rate must be between 0 and 100")
		}
		order.AddTax(domain.OrderTax{Name: "Tax", Rate: *in.TaxRate, Amount: order.Subtotal.Mul(*in.TaxRate).Div(decimal.NewFromInt(100)).Round(2)})
	}
	if client.CreditLimit.IsPositive() && !client.CanMakePurchase(order.Total) {
		return nil, apperr.Conflict("this order exceeds the credit limit of %s: %s is available", client.Name, client.AvailableCredit().StringFixed(2))
	}
	number, err := a.counter.Next(r.Context(), r.TenantID(), fmt.Sprintf("order-%d", now().Year()))
	if err != nil {
		return nil, err
	}
	order.OrderNumber = fmt.Sprintf("ORD-%d-%05d", now().Year(), number)
	if err := a.orders.Insert(r.Context(), order); err != nil {
		return nil, err
	}
	a.record(r, "order", "created", order.ID, order.OrderNumber)
	view, err := a.orderView(r.Context(), order)
	return httpapi.Created(view), err
}

func (a *API) updateOrder(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Status          *domain.OrderStatus `json:"status"`
		TrackingNumber  *string             `json:"trackingNumber"`
		Carrier         *string             `json:"carrier"`
		Reason          string              `json:"reason"`
		Notes           *string             `json:"notes"`
		ShippingAddress *domain.Address     `json:"shippingAddress"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := cmp.Or(checkText("notes", deref(in.Notes), false), checkText("reason", in.Reason, false), checkText("tracking number", deref(in.TrackingNumber), false)); err != nil {
		return nil, err
	}
	order, err := a.loadOrder(r)
	if err != nil {
		return nil, err
	}
	from, to := order.Status, order.Status
	if in.Status != nil {
		to = *in.Status
	}
	if to != from && !slices.Contains(orderSteps[from], to) {
		return nil, apperr.Conflict("an order that is %s cannot become %s", from, to)
	}

	ctx, tenantID := r.Context(), r.TenantID()
	var reserved []domain.StockReservation
	if from != to && to == domain.OrderStatusConfirmed {
		for _, line := range order.Lines {
			if line.ProductID == uuid.Nil {
				continue
			}
			made, err := a.reserveProduct(ctx, tenantID, line.ProductID, line.Quantity, order.ID)
			if err != nil {
				a.releaseAll(ctx, tenantID, reserved)
				return nil, err
			}
			reserved = append(reserved, made...)
		}
	}
	order, err = mutate(ctx, a.orders, tenantID, order.ID.String(), orderVersion, func(o *domain.Order) error {
		if o.Status != from {
			return apperr.Conflict("this order was changed by someone else, reload and try again")
		}
		set(&o.Notes, in.Notes)
		set(&o.TrackingNumber, in.TrackingNumber)
		set(&o.ShippingProvider, in.Carrier)
		if in.ShippingAddress != nil {
			if to == domain.OrderStatusShipped || to == domain.OrderStatusDelivered {
				return apperr.Conflict("the address cannot be changed after shipping")
			}
			o.SetShippingAddress(in.ShippingAddress)
		}
		if from != to {
			switch to {
			case domain.OrderStatusConfirmed:
				o.Confirm()
				o.ConfirmedBy = &r.User
			case domain.OrderStatusProcessing:
				o.Process()
			case domain.OrderStatusShipped:
				o.Ship(o.TrackingNumber, o.ShippingProvider)
				for i := range o.Lines {
					o.Lines[i].ShippedQty, o.Lines[i].FulfilledQty = o.Lines[i].Quantity, o.Lines[i].Quantity
				}
			case domain.OrderStatusDelivered:
				o.Deliver()
			case domain.OrderStatusCancelled:
				o.Cancel(in.Reason)
			}
		}
		o.UpdatedBy, o.UpdatedAt = r.User, now()
		return nil
	})
	if err != nil {
		a.releaseAll(ctx, tenantID, reserved)
		return nil, err
	}
	// Repeating the request finishes this step if it failed halfway.
	if to == domain.OrderStatusShipped || to == domain.OrderStatusCancelled {
		if err := a.settleReservations(ctx, tenantID, order.ID, to == domain.OrderStatusShipped, r.User); err != nil {
			return nil, err
		}
	}
	if from != to {
		a.record(r, "order", string(to), order.ID, order.OrderNumber)
	}
	return a.orderView(ctx, order)
}

// settleReservations takes or releases all stock that is reserved for an order.
func (a *API) settleReservations(ctx context.Context, tenantID string, orderID uuid.UUID, commit bool, user uuid.UUID) error {
	active, err := a.reservations.Find(ctx, tenantID, bson.M{"referenceId": orderID, "referenceType": "order", "status": "active"})
	if err != nil {
		return err
	}
	for _, reservation := range active {
		if _, err := a.closeReservation(ctx, tenantID, reservation.ID.String(), commit, user); err != nil && !apperr.Is(err, apperr.CodeConflict) {
			return err
		}
	}
	return nil
}

func (a *API) deleteOrder(r *httpapi.Request) (interface{}, error) {
	order, err := a.loadOrder(r)
	if err != nil {
		return nil, err
	}
	if order.Status != domain.OrderStatusPending && order.Status != domain.OrderStatusCancelled {
		return nil, apperr.Conflict("cancel this order before deleting it")
	}
	if err := a.orders.Delete(r.Context(), r.TenantID(), order.ID.String(), bson.M{"status": order.Status}); err != nil {
		return nil, err
	}
	a.record(r, "order", "deleted", order.ID, order.OrderNumber)
	return nil, nil
}

func (a *API) orderSummary(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		Status string `bson:"_id"`
		Count  int    `bson:"count"`
	}
	err := a.orders.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$group": bson.M{"_id": "$status", "count": bson.M{"$sum": 1}}}}, &rows)
	if err != nil {
		return nil, err
	}
	summary := map[string]int{"pending": 0, "confirmed": 0, "processing": 0, "shipped": 0, "delivered": 0, "cancelled": 0, "total": 0}
	for _, row := range rows {
		summary[row.Status] = row.Count
		summary["total"] += row.Count
	}
	return summary, nil
}
