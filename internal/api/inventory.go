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
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// StockAdjustment is a request to correct the quantity of a stock record. Stock only
// changes when the request is approved.
type StockAdjustment struct {
	ID               uuid.UUID  `json:"id" bson:"_id"`
	TenantID         uuid.UUID  `json:"-" bson:"tenantId"`
	ItemID           uuid.UUID  `json:"itemId" bson:"itemId"`
	ProductID        uuid.UUID  `json:"productId" bson:"productId"`
	WarehouseID      uuid.UUID  `json:"warehouseId" bson:"warehouseId"`
	SKU              string     `json:"sku" bson:"sku"`
	CurrentQuantity  int        `json:"currentQuantity" bson:"currentQuantity"`
	AdjustedQuantity int        `json:"adjustedQuantity" bson:"adjustedQuantity"`
	Difference       int        `json:"difference" bson:"difference"`
	Reason           string     `json:"reason" bson:"reason"`
	Status           string     `json:"status" bson:"status"` // pending, approved or rejected
	RequestedBy      string     `json:"requestedBy" bson:"requestedBy"`
	DecidedBy        string     `json:"decidedBy" bson:"decidedBy"`
	DecidedAt        *time.Time `json:"decidedAt" bson:"decidedAt"`
	CreatedAt        time.Time  `json:"createdAt" bson:"createdAt"`

	ProductName   string `json:"productName" bson:"-"`
	WarehouseName string `json:"warehouseName" bson:"-"`
}

// CycleCount is a stock count of one warehouse.
type CycleCount struct {
	ID                uuid.UUID   `json:"id" bson:"_id"`
	TenantID          uuid.UUID   `json:"-" bson:"tenantId"`
	Name              string      `json:"name" bson:"name"`
	WarehouseID       uuid.UUID   `json:"warehouseId" bson:"warehouseId"`
	Status            string      `json:"status" bson:"status"` // pending, in_progress, completed or cancelled
	VarianceThreshold int         `json:"varianceThreshold" bson:"varianceThreshold"`
	Items             []CountItem `json:"items" bson:"items"`
	CreatedBy         string      `json:"createdBy" bson:"createdBy"`
	CreatedAt         time.Time   `json:"createdAt" bson:"createdAt"`
	CompletedAt       *time.Time  `json:"completedAt" bson:"completedAt"`
	Version           int64       `json:"-" bson:"version"`

	WarehouseName   string `json:"warehouseName" bson:"-"`
	TotalCounts     int    `json:"totalCounts" bson:"-"`
	CompletedCounts int    `json:"completedCounts" bson:"-"`
}

// CountItem is one stock record in a count. Its ID is the ID of the stock record.
type CountItem struct {
	ID              uuid.UUID `json:"id" bson:"id"`
	ProductID       uuid.UUID `json:"productId" bson:"productId"`
	ProductName     string    `json:"productName" bson:"productName"`
	SKU             string    `json:"sku" bson:"sku"`
	Location        string    `json:"location" bson:"location"`
	SystemQuantity  int       `json:"systemQuantity" bson:"systemQuantity"`
	CountedQuantity *int      `json:"countedQuantity" bson:"countedQuantity"`
	Variance        *int      `json:"variance" bson:"variance"`
	Status          string    `json:"status" bson:"status"` // pending, counted, recount or resolved
}

type itemView struct {
	ID                uuid.UUID        `json:"id"`
	TenantID          uuid.UUID        `json:"tenantId"`
	ProductID         uuid.UUID        `json:"productId"`
	ProductName       string           `json:"productName"`
	SKU               string           `json:"sku"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName"`
	LocationID        uuid.UUID        `json:"locationId"`
	Location          string           `json:"location"`
	Quantity          int              `json:"quantity"`
	ReservedQuantity  int              `json:"reservedQuantity"`
	AvailableQuantity int              `json:"availableQuantity"`
	LowStockThreshold int              `json:"lowStockThreshold"`
	UnitCost          *decimal.Decimal `json:"unitCost,omitempty"` // costs are only for those who may see them
	TotalValue        *decimal.Decimal `json:"totalValue,omitempty"`
	Status            string           `json:"status"` // available, low_stock or out_of_stock
	LastCountDate     *time.Time       `json:"lastCountDate"`
	ExpirationDate    *time.Time       `json:"expirationDate"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

func countVersion(c *CycleCount) *int64 { return &c.Version }

// RegisterInventory adds the stock endpoints.
func (a *API) RegisterInventory(rt *httpapi.Router) {
	inventory := base + "/inventory"
	rt.Handle("GET "+inventory+"/items", "inventory:read", a.listItems)
	rt.Handle("POST "+inventory+"/items", "inventory:write", a.createItem)
	rt.Handle("GET "+inventory+"/items/low-stock", "inventory:read", a.lowStock)
	rt.Handle("GET "+inventory+"/items/product/{productId}", "inventory:read", a.itemsOfProduct)
	rt.Handle("GET "+inventory+"/items/{id}", "inventory:read", a.getItem)
	rt.Handle("POST "+inventory+"/items/{id}/adjust", auth.InventoryApprove, a.adjustItem)
	rt.Handle("GET "+inventory+"/stats", "inventory:read", a.inventoryStats)
	rt.Handle("GET "+inventory+"/transactions", "inventory:read", a.listMovements)
	rt.Handle("GET "+inventory+"/adjustments", "inventory:read", a.listAdjustments)
	rt.Handle("POST "+inventory+"/adjustments", "inventory:write", a.createAdjustment)
	rt.Handle("POST "+inventory+"/adjustments/{id}/approve", auth.InventoryApprove, a.approveAdjustment)
	rt.Handle("POST "+inventory+"/adjustments/{id}/reject", auth.InventoryApprove, a.rejectAdjustment)
	rt.Handle("GET "+inventory+"/reservations", "inventory:read", a.listReservations)
	rt.Handle("POST "+inventory+"/reservations", "inventory:write", a.createReservation)
	rt.Handle("POST "+inventory+"/reservations/{id}/release", "inventory:write", a.releaseReservation)
	rt.Handle("POST "+inventory+"/reservations/{id}/fulfill", "inventory:write", a.fulfillReservation)
	rt.Handle("GET "+inventory+"/cycle-counts", "inventory:read", a.listCounts)
	rt.Handle("POST "+inventory+"/cycle-counts", "inventory:write", a.createCount)
	rt.Handle("GET "+inventory+"/cycle-counts/{id}", "inventory:read", a.getCount)
	rt.Handle("POST "+inventory+"/cycle-counts/{id}/start", "inventory:write", a.startCount)
	rt.Handle("POST "+inventory+"/cycle-counts/{id}/record", "inventory:write", a.recordCount)
	rt.Handle("POST "+inventory+"/cycle-counts/{id}/complete", auth.InventoryApprove, a.completeCount)
	rt.Handle("POST "+inventory+"/cycle-counts/{id}/cancel", "inventory:write", a.cancelCount)
}

// stockNames holds the names that stock records refer to.
type stockNames struct {
	products   map[uuid.UUID]domain.Product
	warehouses map[uuid.UUID]string
	locations  map[uuid.UUID]string
}

func (a *API) loadStockNames(ctx context.Context, tenantID string, products, warehouses, locations []uuid.UUID) (*stockNames, error) {
	result := &stockNames{products: map[uuid.UUID]domain.Product{}}
	docs, err := a.products.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": products}})
	if err != nil {
		return nil, err
	}
	for _, product := range docs {
		result.products[product.ID] = product
	}
	result.warehouses, err = names(ctx, a.warehouses, tenantID, warehouses, func(w domain.Warehouse) (uuid.UUID, string) { return w.ID, w.Name })
	if err != nil {
		return nil, err
	}
	result.locations, err = names(ctx, a.locations, tenantID, locations, func(l domain.WarehouseLocation) (uuid.UUID, string) { return l.ID, l.Code })
	return result, err
}

func (a *API) itemViews(r *httpapi.Request, items []domain.InventoryItem) ([]itemView, error) {
	known, err := a.loadStockNames(r.Context(), r.TenantID(),
		mapSlice(items, func(i domain.InventoryItem) uuid.UUID { return i.ProductID }),
		mapSlice(items, func(i domain.InventoryItem) uuid.UUID { return i.WarehouseID }),
		mapSlice(items, func(i domain.InventoryItem) uuid.UUID { return i.LocationID }))
	if err != nil {
		return nil, err
	}
	return mapSlice(items, func(i domain.InventoryItem) itemView {
		product := known.products[i.ProductID]
		view := itemView{
			ID: i.ID, TenantID: i.TenantID, ProductID: i.ProductID, ProductName: product.Name, SKU: cmp.Or(product.SKU, i.SKU),
			WarehouseID: i.WarehouseID, WarehouseName: known.warehouses[i.WarehouseID],
			LocationID: i.LocationID, Location: known.locations[i.LocationID],
			Quantity: i.Quantity, ReservedQuantity: i.ReservedQty, AvailableQuantity: i.AvailableQty,
			LowStockThreshold: product.Inventory.ReorderPoint,
			Status:            stockStatus(i.AvailableQty, product.Inventory.ReorderPoint), LastCountDate: i.LastCountedAt, ExpirationDate: i.ExpirationDate, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		}
		if r.May(auth.ProductCost) {
			view.UnitCost, view.TotalValue = &i.UnitCost, &i.TotalValue
		}
		return view
	}), nil
}

func (a *API) itemView(r *httpapi.Request, item *domain.InventoryItem) (*itemView, error) {
	views, err := a.itemViews(r, []domain.InventoryItem{*item})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// productSearch limits a filter to products whose name or SKU matches.
func (a *API) productSearch(r *httpapi.Request, filter bson.M) error {
	if r.Query("search") == "" {
		return nil
	}
	matches, err := a.products.List(r.Context(), r.TenantID(), repository.SearchFilter(r.Query("search"), "name", "sku"), repository.ListOptions{PageSize: 200})
	if err != nil {
		return err
	}
	filter["productId"] = bson.M{"$in": mapSlice(matches.Data, func(p domain.Product) uuid.UUID { return p.ID })}
	return nil
}

func stockStatus(available, reorderPoint int) string {
	switch {
	case available <= 0:
		return "out_of_stock"
	case available <= reorderPoint:
		return "low_stock"
	default:
		return "available"
	}
}

// itemsWithStatus compares stock records with the reorder point of their product.
func (a *API) itemsWithStatus(ctx context.Context, tenantID, status string) ([]uuid.UUID, error) {
	var rows []struct {
		ID           uuid.UUID `bson:"_id"`
		Available    int       `bson:"available"`
		ReorderPoint int       `bson:"reorderPoint"`
	}
	err := a.items.Aggregate(ctx, tenantID, []bson.M{
		{"$lookup": bson.M{"from": "products", "localField": "productId", "foreignField": "_id", "as": "product"}},
		{"$project": bson.M{"available": "$availableQty", "reorderPoint": bson.M{"$ifNull": bson.A{bson.M{"$first": "$product.inventory.reorderPoint"}, 0}}}},
	}, &rows)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for _, row := range rows {
		if stockStatus(row.Available, row.ReorderPoint) == status {
			ids = append(ids, row.ID)
		}
	}
	return ids, nil
}

func (a *API) listItems(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if err := a.productSearch(r, filter); err != nil {
		return nil, err
	}
	for _, field := range []string{"warehouseId", "productId", "locationId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if status := r.Query("status"); status != "" {
		if !slices.Contains([]string{"available", "low_stock", "out_of_stock"}, status) {
			return nil, apperr.InvalidArgument("status is not valid")
		}
		ids, err := a.itemsWithStatus(r.Context(), r.TenantID(), status)
		if err != nil {
			return nil, err
		}
		filter["_id"] = bson.M{"$in": ids}
	}
	page, err := a.items.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"sku": "sku", "quantity": "quantity", "availableQuantity": "availableQty", "reservedQuantity": "reservedQty",
		"createdAt": "createdAt", "updatedAt": "updatedAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.itemViews(r, page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.InventoryItem) itemView { index++; return views[index-1] }), nil
}

func (a *API) getItem(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	item, err := a.items.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	return a.itemView(r, item)
}

func (a *API) itemsOfProduct(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("productId")
	if err != nil {
		return nil, err
	}
	items, err := a.items.Find(r.Context(), r.TenantID(), bson.M{"productId": id})
	if err != nil {
		return nil, err
	}
	return a.itemViews(r, items)
}

// createItem puts a product in a warehouse for the first time, or adds to what is there.
func (a *API) createItem(r *httpapi.Request) (interface{}, error) {
	var in struct {
		ProductID   uuid.UUID `json:"productId"`
		WarehouseID uuid.UUID `json:"warehouseId"`
		LocationID  uuid.UUID `json:"locationId"`
		Quantity    int       `json:"quantity"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.Quantity < 0 || in.Quantity > maxQuantity {
		return nil, apperr.InvalidArgument("quantity is not valid")
	}
	item, err := a.itemFor(r.Context(), r.Tenant, in.ProductID, in.WarehouseID, in.LocationID)
	if err != nil {
		return nil, err
	}
	if in.Quantity > 0 {
		item, err = a.changeStock(r.Context(), r.TenantID(), item.ID.String(), in.Quantity,
			movement{Type: domain.MovementTypeReceipt, Reason: "Stock added", User: r.User})
		if err != nil {
			return nil, err
		}
	}
	a.record(r, "inventory", "stock_added", item.ID, item.SKU)
	view, err := a.itemView(r, item)
	if err != nil {
		return nil, err
	}
	return httpapi.Created(view), nil
}

// adjustItem adds the given quantity, which may be negative.
func (a *API) adjustItem(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Quantity  int    `json:"quantity"`
		Reason    string `json:"reason"`
		Reference string `json:"reference"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := cmp.Or(checkText("reason", in.Reason, true), checkText("reference", in.Reference, false)); err != nil {
		return nil, err
	}
	item, err := a.changeStock(r.Context(), r.TenantID(), id, in.Quantity,
		movement{Type: domain.MovementTypeAdjustment, Reason: in.Reason, Notes: in.Reference, User: r.User})
	if err != nil {
		return nil, err
	}
	a.record(r, "inventory", "adjusted", item.ID, item.SKU)
	return a.itemView(r, item)
}

// lowProducts returns active products at or below their threshold, stock included.
func (a *API) lowProducts(r *httpapi.Request, limit int) ([]productView, error) {
	var rows []struct {
		domain.Product `bson:",inline"`
		OnHand         int `bson:"onHand"`
		Available      int `bson:"available"`
	}
	err := a.products.Aggregate(r.Context(), r.TenantID(), append(append([]bson.M{{"$match": bson.M{
		"status": domain.ProductStatusActive, "inventory.trackInventory": true}}}, stockStages...),
		bson.M{"$match": bson.M{"$expr": bson.M{"$lte": bson.A{"$available", "$inventory.reorderPoint"}}}},
		bson.M{"$sort": bson.M{"available": 1, "name": 1}}, bson.M{"$limit": limit}), &rows)
	if err != nil {
		return nil, err
	}
	views := make([]productView, len(rows))
	for i, row := range rows {
		views[i] = newProductView(r, row.Product, stockLevel{
			OnHand:    row.OnHand - row.Inventory.QuantityOnHand,
			Available: row.Available - row.Inventory.QuantityAvailable,
		})
	}
	return views, nil
}

func (a *API) lowStock(r *httpapi.Request) (interface{}, error) {
	return a.lowProducts(r, 200)
}

func (a *API) inventoryStats(r *httpapi.Request) (interface{}, error) {
	levels := []bson.M{{"$group": bson.M{"_id": nil, "items": bson.M{"$sum": 1}, "quantity": bson.M{"$sum": "$quantity"},
		"reserved": bson.M{"$sum": "$reservedQty"}, "value": bson.M{"$sum": "$totalValue"}}}}
	var rows []struct {
		Items    int             `bson:"items"`
		Quantity int             `bson:"quantity"`
		Reserved int             `bson:"reserved"`
		Value    decimal.Decimal `bson:"value"`
	}
	if err := a.items.Aggregate(r.Context(), r.TenantID(), levels, &rows); err != nil {
		return nil, err
	}
	low, err := a.lowProducts(r, 100_000)
	if err != nil {
		return nil, err
	}
	out := 0
	for _, product := range low {
		if product.AvailableQuantity <= 0 {
			out++
		}
	}
	stats := map[string]interface{}{"totalItems": 0, "totalQuantity": 0, "totalReserved": 0, "lowStock": len(low) - out, "outOfStock": out}
	if len(rows) > 0 {
		stats["totalItems"], stats["totalQuantity"], stats["totalReserved"] = rows[0].Items, rows[0].Quantity, rows[0].Reserved
	}
	if r.May(auth.ProductCost) {
		stats["totalValue"] = decimal.Zero
		if len(rows) > 0 {
			stats["totalValue"] = rows[0].Value
		}
	}
	return stats, nil
}

type movementView struct {
	domain.InventoryTransaction
	ProductName   string `json:"productName"`
	SKU           string `json:"sku"`
	WarehouseName string `json:"warehouseName"`
	FromLocation  string `json:"fromLocation"`
	ToLocation    string `json:"toLocation"`
	PerformedName string `json:"performedByName"`
}

func (a *API) listMovements(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if err := a.productSearch(r, filter); err != nil {
		return nil, err
	}
	for query, field := range map[string]string{"type": "movementType", "warehouseId": "warehouseId", "productId": "productId"} {
		if value := r.Query(query); value != "" {
			filter[field] = value
		}
	}
	if err := dateRange(r, filter, "createdAt"); err != nil {
		return nil, err
	}
	page, err := a.movements.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"createdAt": "createdAt", "quantity": "quantity", "type": "movementType",
	}))
	if err != nil {
		return nil, err
	}
	var locations, users []uuid.UUID
	for _, m := range page.Data {
		for _, id := range []*uuid.UUID{m.FromLocationID, m.ToLocationID} {
			if id != nil {
				locations = append(locations, *id)
			}
		}
		users = append(users, m.PerformedBy)
	}
	known, err := a.loadStockNames(r.Context(), r.TenantID(),
		mapSlice(page.Data, func(m domain.InventoryTransaction) uuid.UUID { return m.ProductID }),
		mapSlice(page.Data, func(m domain.InventoryTransaction) uuid.UUID { return m.WarehouseID }), locations)
	if err != nil {
		return nil, err
	}
	userNames, err := a.userNames(r.Context(), r.TenantID(), users)
	if err != nil {
		return nil, err
	}
	location := func(id *uuid.UUID) string {
		if id == nil {
			return ""
		}
		return known.locations[*id]
	}
	return convertPage(page, func(m domain.InventoryTransaction) movementView {
		product := known.products[m.ProductID]
		return movementView{
			InventoryTransaction: m, ProductName: product.Name, SKU: product.SKU, WarehouseName: known.warehouses[m.WarehouseID],
			FromLocation: location(m.FromLocationID), ToLocation: location(m.ToLocationID), PerformedName: userNames[m.PerformedBy],
		}
	}), nil
}

// dateRange adds the dateFrom and dateTo query parameters to a filter. Both days are included.
func dateRange(r *httpapi.Request, filter bson.M, field string) error {
	return limitDates(filter, field, r.Query("dateFrom"), r.Query("dateTo"))
}

// limitDates adds a period to a filter. Both ends are part of it and can be empty.
func limitDates(filter bson.M, field, dateFrom, dateTo string) error {
	from, err := parseDate("start date", dateFrom)
	if err != nil {
		return err
	}
	to, err := parseDate("end date", dateTo)
	if err != nil {
		return err
	}
	limits := bson.M{}
	if from != nil {
		limits["$gte"] = *from
	}
	if to != nil {
		if len(dateTo) == len(time.DateOnly) {
			*to = to.AddDate(0, 0, 1)
		}
		limits["$lt"] = *to
	}
	if len(limits) > 0 {
		filter[field] = limits
	}
	return nil
}

func (a *API) nameAdjustments(ctx context.Context, tenantID string, list []StockAdjustment) error {
	known, err := a.loadStockNames(ctx, tenantID,
		mapSlice(list, func(s StockAdjustment) uuid.UUID { return s.ProductID }),
		mapSlice(list, func(s StockAdjustment) uuid.UUID { return s.WarehouseID }), nil)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].ProductName = known.products[list[i].ProductID].Name
		list[i].WarehouseName = known.warehouses[list[i].WarehouseID]
	}
	return nil
}

func (a *API) listAdjustments(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if err := a.productSearch(r, filter); err != nil {
		return nil, err
	}
	if status := r.Query("status"); status != "" {
		filter["status"] = status
	}
	page, err := a.adjustments.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{"createdAt": "createdAt", "status": "status", "difference": "difference"}))
	if err != nil {
		return nil, err
	}
	return page, a.nameAdjustments(r.Context(), r.TenantID(), page.Data)
}

func (a *API) createAdjustment(r *httpapi.Request) (interface{}, error) {
	var in struct {
		ItemID           uuid.UUID `json:"itemId"`
		AdjustedQuantity int       `json:"adjustedQuantity"`
		Reason           string    `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("reason", strings.TrimSpace(in.Reason), true); err != nil {
		return nil, err
	}
	if in.AdjustedQuantity < 0 || in.AdjustedQuantity > maxQuantity {
		return nil, apperr.InvalidArgument("quantity is not valid")
	}
	item, err := a.items.Get(r.Context(), r.TenantID(), in.ItemID.String())
	if err != nil {
		return nil, err
	}
	if item.Quantity == in.AdjustedQuantity {
		return nil, apperr.InvalidArgument("the quantity is already %d", item.Quantity)
	}
	adjustment := StockAdjustment{
		ID: uuid.New(), TenantID: r.Tenant, ItemID: item.ID, ProductID: item.ProductID, WarehouseID: item.WarehouseID, SKU: item.SKU,
		CurrentQuantity: item.Quantity, AdjustedQuantity: in.AdjustedQuantity, Difference: in.AdjustedQuantity - item.Quantity,
		Reason: strings.TrimSpace(in.Reason), Status: "pending", RequestedBy: r.Identity.Email, CreatedAt: now(),
	}
	if err := a.adjustments.Insert(r.Context(), &adjustment); err != nil {
		return nil, err
	}
	list := []StockAdjustment{adjustment}
	if err := a.nameAdjustments(r.Context(), r.TenantID(), list); err != nil {
		return nil, err
	}
	a.record(r, "inventory", "adjustment_requested", adjustment.ID, list[0].ProductName)
	return httpapi.Created(list[0]), nil
}

func (a *API) decideAdjustment(r *httpapi.Request, status string) (*StockAdjustment, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.adjustments.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": id, "status": "pending"},
		bson.M{"$set": bson.M{"status": status, "decidedBy": r.Identity.Email, "decidedAt": now()}})
}

// approveAdjustment applies the difference, not the absolute quantity, so sales made
// since the request are kept.
func (a *API) approveAdjustment(r *httpapi.Request) (interface{}, error) {
	adjustment, err := a.decideAdjustment(r, "approved")
	if err != nil {
		return nil, err
	}
	_, err = a.changeStock(r.Context(), r.TenantID(), adjustment.ItemID.String(), adjustment.Difference, movement{
		Type: domain.MovementTypeAdjustment, Reason: adjustment.Reason, ReferenceType: "adjustment", ReferenceID: adjustment.ID, User: r.User,
	})
	if err != nil {
		a.undo(r.Context(), "reopen adjustment", func(ctx context.Context) error {
			_, err := a.adjustments.UpdateWhere(ctx, r.TenantID(), bson.M{"_id": adjustment.ID},
				bson.M{"$set": bson.M{"status": "pending", "decidedBy": "", "decidedAt": nil}})
			return err
		})
		return nil, err
	}
	a.record(r, "inventory", "adjustment_approved", adjustment.ID, adjustment.SKU)
	return adjustment, nil
}

func (a *API) rejectAdjustment(r *httpapi.Request) (interface{}, error) {
	adjustment, err := a.decideAdjustment(r, "rejected")
	if err != nil {
		return nil, err
	}
	a.record(r, "inventory", "adjustment_rejected", adjustment.ID, adjustment.SKU)
	return adjustment, nil
}

type reservationView struct {
	domain.StockReservation
	ProductName   string `json:"productName"`
	SKU           string `json:"sku"`
	WarehouseName string `json:"warehouseName"`
	ReservedBy    string `json:"reservedBy"`
	ReservedFor   string `json:"reservedFor"`
}

func (a *API) reservationViews(ctx context.Context, tenantID string, list []domain.StockReservation) ([]reservationView, error) {
	known, err := a.loadStockNames(ctx, tenantID,
		mapSlice(list, func(s domain.StockReservation) uuid.UUID { return s.ProductID }),
		mapSlice(list, func(s domain.StockReservation) uuid.UUID { return s.WarehouseID }), nil)
	if err != nil {
		return nil, err
	}
	users, err := a.userNames(ctx, tenantID, mapSlice(list, func(s domain.StockReservation) uuid.UUID { return s.CreatedBy }))
	if err != nil {
		return nil, err
	}
	orders, err := names(ctx, a.orders, tenantID, mapSlice(list, func(s domain.StockReservation) uuid.UUID { return s.ReferenceID }),
		func(o domain.Order) (uuid.UUID, string) { return o.ID, "Order " + o.OrderNumber })
	if err != nil {
		return nil, err
	}
	return mapSlice(list, func(s domain.StockReservation) reservationView {
		product := known.products[s.ProductID]
		return reservationView{
			StockReservation: s, ProductName: product.Name, SKU: product.SKU, WarehouseName: known.warehouses[s.WarehouseID],
			ReservedBy: users[s.CreatedBy], ReservedFor: cmp.Or(s.Notes, orders[s.ReferenceID]),
		}
	}), nil
}

func (a *API) listReservations(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if err := a.productSearch(r, filter); err != nil {
		return nil, err
	}
	for _, field := range []string{"status", "itemId", "productId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	page, err := a.reservations.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{"createdAt": "createdAt", "quantity": "quantity", "expiresAt": "expiresAt"}))
	if err != nil {
		return nil, err
	}
	views, err := a.reservationViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.StockReservation) reservationView { index++; return views[index-1] }), nil
}

func (a *API) createReservation(r *httpapi.Request) (interface{}, error) {
	var in struct {
		ItemID      uuid.UUID `json:"itemId"`
		Quantity    int       `json:"quantity"`
		ReservedFor string    `json:"reservedFor"`
		ExpiresAt   string    `json:"expiresAt"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("reserved for", strings.TrimSpace(in.ReservedFor), true); err != nil {
		return nil, err
	}
	expires, err := parseDate("expiry date", in.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if expires != nil && len(in.ExpiresAt) == len(time.DateOnly) { // valid through that day
		*expires = expires.AddDate(0, 0, 1)
	}
	if expires != nil && expires.Before(now()) {
		return nil, apperr.InvalidArgument("the expiry date is in the past")
	}
	reservation, err := a.reserveItem(r.Context(), r.TenantID(), in.ItemID.String(), in.Quantity, "manual", uuid.Nil)
	if err != nil {
		return nil, err
	}
	reservation, err = a.reservations.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": reservation.ID},
		bson.M{"$set": bson.M{"notes": strings.TrimSpace(in.ReservedFor), "createdBy": r.User, "expiresAt": expires}})
	if err != nil {
		return nil, err
	}
	views, err := a.reservationViews(r.Context(), r.TenantID(), []domain.StockReservation{*reservation})
	if err != nil {
		return nil, err
	}
	a.record(r, "inventory", "reserved", reservation.ID, views[0].ProductName)
	return httpapi.Created(views[0]), nil
}

func (a *API) endReservation(r *httpapi.Request, commit bool) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	reservation, err := a.reservations.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	if reservation.ReferenceType == "order" {
		return nil, apperr.Conflict("this stock is reserved by an order, ship or cancel the order instead")
	}
	return a.closeReservation(r.Context(), r.TenantID(), id, commit, r.User)
}

func (a *API) releaseReservation(r *httpapi.Request) (interface{}, error) {
	return a.endReservation(r, false)
}
func (a *API) fulfillReservation(r *httpapi.Request) (interface{}, error) {
	return a.endReservation(r, true)
}

// ExpireReservations releases reservations whose time is up, in all tenants.
func (a *API) ExpireReservations(ctx context.Context) error {
	expired, err := a.reservations.FindInAllTenants(ctx, bson.M{"status": "active", "expiresAt": bson.M{"$lte": now()}}, 500)
	if err != nil {
		return err
	}
	for _, reservation := range expired {
		tenantID, id := reservation.TenantID.String(), reservation.ID.String()
		if _, err := a.closeReservation(ctx, tenantID, id, false, uuid.Nil); err != nil {
			if apperr.Is(err, apperr.CodeConflict) { // closed by someone else just now
				continue
			}
			return err
		}
		if _, err := a.reservations.UpdateWhere(ctx, tenantID, bson.M{"_id": id}, bson.M{"$set": bson.M{"status": "expired"}}); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) nameCounts(ctx context.Context, tenantID string, counts []CycleCount) error {
	warehouses, err := names(ctx, a.warehouses, tenantID, mapSlice(counts, func(c CycleCount) uuid.UUID { return c.WarehouseID }),
		func(w domain.Warehouse) (uuid.UUID, string) { return w.ID, w.Name })
	if err != nil {
		return err
	}
	for i := range counts {
		count := &counts[i]
		count.WarehouseName = warehouses[count.WarehouseID]
		count.TotalCounts = len(count.Items)
		for _, item := range count.Items {
			if item.CountedQuantity != nil {
				count.CompletedCounts++
			}
		}
	}
	return nil
}

func (a *API) countResult(r *httpapi.Request, count *CycleCount) (interface{}, error) {
	list := []CycleCount{*count}
	err := a.nameCounts(r.Context(), r.TenantID(), list)
	return list[0], err
}

func (a *API) listCounts(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "name")
	for _, field := range []string{"status", "warehouseId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	page, err := a.counts.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{"name": "name", "status": "status", "createdAt": "createdAt"}))
	if err != nil {
		return nil, err
	}
	return page, a.nameCounts(r.Context(), r.TenantID(), page.Data)
}

func (a *API) getCount(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	count, err := a.counts.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	return a.countResult(r, count)
}

func (a *API) createCount(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Name              string    `json:"name"`
		WarehouseID       uuid.UUID `json:"warehouseId"`
		VarianceThreshold int       `json:"varianceThreshold"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("name", strings.TrimSpace(in.Name), true); err != nil {
		return nil, err
	}
	if in.VarianceThreshold < 0 {
		return nil, apperr.InvalidArgument("variance threshold cannot be negative")
	}
	if _, err := a.warehouses.Get(r.Context(), r.TenantID(), in.WarehouseID.String()); err != nil {
		return nil, err
	}
	count := &CycleCount{
		ID: uuid.New(), TenantID: r.Tenant, Name: strings.TrimSpace(in.Name), WarehouseID: in.WarehouseID, Status: "pending",
		VarianceThreshold: in.VarianceThreshold, Items: []CountItem{}, CreatedBy: r.Identity.Email, CreatedAt: now(),
	}
	if err := a.counts.Insert(r.Context(), count); err != nil {
		return nil, err
	}
	a.record(r, "inventory", "count_created", count.ID, count.Name)
	result, err := a.countResult(r, count)
	return httpapi.Created(result), err
}

func (a *API) changeCount(r *httpapi.Request, status string, change func(*CycleCount) error) (*CycleCount, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return mutate(r.Context(), a.counts, r.TenantID(), id, countVersion, func(c *CycleCount) error {
		if c.Status != status {
			return apperr.Conflict("this count is %s", strings.ReplaceAll(c.Status, "_", " "))
		}
		return change(c)
	})
}

// startCount notes what the system says is in the warehouse.
func (a *API) startCount(r *httpapi.Request) (interface{}, error) {
	count, err := a.changeCount(r, "pending", func(c *CycleCount) error {
		items, err := a.items.Find(r.Context(), r.TenantID(), bson.M{"warehouseId": c.WarehouseID})
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return apperr.Conflict("there is no stock to count in this warehouse")
		}
		views, err := a.itemViews(r, items)
		if err != nil {
			return err
		}
		c.Items = mapSlice(views, func(v itemView) CountItem {
			return CountItem{ID: v.ID, ProductID: v.ProductID, ProductName: v.ProductName, SKU: v.SKU, Location: v.Location, SystemQuantity: v.Quantity, Status: "pending"}
		})
		c.Status = "in_progress"
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.countResult(r, count)
}

// recordCount saves what was counted. A second count of the same item that confirms a
// large variance settles it.
func (a *API) recordCount(r *httpapi.Request) (interface{}, error) {
	var in struct {
		ItemID   uuid.UUID `json:"itemId"`
		Quantity *int      `json:"quantity"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.Quantity == nil || *in.Quantity < 0 || *in.Quantity > maxQuantity {
		return nil, apperr.InvalidArgument("quantity is not valid")
	}
	count, err := a.changeCount(r, "in_progress", func(c *CycleCount) error {
		i := slices.IndexFunc(c.Items, func(item CountItem) bool { return item.ID == in.ItemID })
		if i < 0 {
			return apperr.NotFound("item not found in this count")
		}
		item := &c.Items[i]
		variance := *in.Quantity - item.SystemQuantity
		confirmed := item.Status == "recount" && item.CountedQuantity != nil && *item.CountedQuantity == *in.Quantity
		item.Status = "counted"
		if confirmed {
			item.Status = "resolved"
		} else if max(variance, -variance) > c.VarianceThreshold {
			item.Status = "recount"
		}
		item.CountedQuantity, item.Variance = in.Quantity, &variance
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.countResult(r, count)
}

// completeCount corrects the stock by the variances found.
func (a *API) completeCount(r *httpapi.Request) (interface{}, error) {
	count, err := a.changeCount(r, "in_progress", func(c *CycleCount) error {
		for _, item := range c.Items {
			if item.CountedQuantity == nil {
				return apperr.Conflict("%s has not been counted yet", item.ProductName)
			}
			if item.Status == "recount" {
				return apperr.Conflict("%s must be counted again, its variance is above the threshold", item.ProductName)
			}
			stock, err := a.items.Get(r.Context(), r.TenantID(), item.ID.String())
			if err != nil {
				return err
			}
			if stock.AvailableQty+*item.Variance < 0 {
				return apperr.Conflict("more of %s is reserved than was counted, release reservations first", item.ProductName)
			}
		}
		completed := now()
		c.Status, c.CompletedAt = "completed", &completed
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, item := range count.Items {
		stock, err := mutate(r.Context(), a.items, r.TenantID(), item.ID.String(), itemVersion, func(stock *domain.InventoryItem) error {
			stock.Count(stock.Quantity + *item.Variance) // keeps movements made during the count
			return nil
		})
		if err != nil {
			return nil, err
		}
		if *item.Variance != 0 {
			err = a.logMovement(r.Context(), stock, *item.Variance, movement{
				Type: domain.MovementTypeCycleCount, Reason: count.Name, ReferenceType: "cycle_count", ReferenceID: count.ID, User: r.User,
			})
			if err != nil {
				return nil, err
			}
		}
	}
	a.record(r, "inventory", "count_completed", count.ID, count.Name)
	return a.countResult(r, count)
}

func (a *API) cancelCount(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	count, err := a.counts.UpdateWhere(r.Context(), r.TenantID(),
		bson.M{"_id": id, "status": bson.M{"$in": bson.A{"pending", "in_progress"}}},
		bson.M{"$set": bson.M{"status": "cancelled"}, "$inc": bson.M{"version": 1}})
	if err != nil {
		return nil, err
	}
	return a.countResult(r, count)
}
