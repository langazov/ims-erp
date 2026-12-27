package api

import (
	"cmp"
	"context"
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

type warehouseView struct {
	domain.Warehouse
	Status           string `json:"status"`
	UtilizedCapacity int    `json:"utilizedCapacity"`
	LocationCount    int    `json:"locationCount"`
	OperationCount   int    `json:"operationCount"`
}

type warehouseInput struct {
	Code     *string         `json:"code"`
	Name     *string         `json:"name"`
	Type     *string         `json:"type"`
	Status   *string         `json:"status"`
	Address  *domain.Address `json:"address"`
	Capacity *int            `json:"capacity"`
}

type locationView struct {
	domain.WarehouseLocation
	Occupancy int `json:"occupancy"`
}

type locationInput struct {
	Code     *string `json:"code"`
	Name     *string `json:"name"`
	Type     *string `json:"type"`
	Zone     *string `json:"zone"`
	Aisle    *string `json:"aisle"`
	Rack     *string `json:"rack"`
	Bin      *string `json:"bin"`
	Capacity *int    `json:"capacity"`
	IsActive *bool   `json:"isActive"`
}

type operationItemView struct {
	ID           uuid.UUID `json:"id"`
	ProductID    uuid.UUID `json:"productId"`
	ProductName  string    `json:"productName"`
	SKU          string    `json:"sku"`
	LocationID   uuid.UUID `json:"locationId"`
	LocationCode string    `json:"locationCode"`
	ExpectedQty  int       `json:"expectedQty"`
	ActualQty    int       `json:"actualQty"`
	Status       string    `json:"status"`
}

type operationView struct {
	domain.WarehouseOperation
	Items         []operationItemView `json:"items"`
	Reference     string              `json:"reference"`
	ToWarehouse   string              `json:"toWarehouseName"`
	CreatedByName string              `json:"createdByName"`
}

// RegisterWarehouses adds the warehouse, location and operation endpoints.
func (a *API) RegisterWarehouses(rt *httpapi.Router) {
	warehouses := base + "/warehouses"
	rt.Handle("GET "+warehouses, "warehouse:read", a.listWarehouses)
	rt.Handle("POST "+warehouses, "warehouse:write", a.createWarehouse)
	rt.Handle("GET "+warehouses+"/{id}", "warehouse:read", a.getWarehouse)
	rt.Handle("PATCH "+warehouses+"/{id}", "warehouse:write", a.updateWarehouse)
	rt.Handle("DELETE "+warehouses+"/{id}", "warehouse:delete", a.deleteWarehouse)
	rt.Handle("GET "+warehouses+"/{id}/locations", "warehouse:read", a.listLocations)
	rt.Handle("POST "+warehouses+"/{id}/locations", "warehouse:write", a.createLocation)
	rt.Handle("PATCH "+warehouses+"/{id}/locations/{locationId}", "warehouse:write", a.updateLocation)
	rt.Handle("DELETE "+warehouses+"/{id}/locations/{locationId}", "warehouse:delete", a.deleteLocation)
	rt.Handle("GET "+warehouses+"/{id}/operations", "warehouse:read", a.listOperations)
	rt.Handle("POST "+warehouses+"/{id}/operations", "warehouse:write", a.createOperation)
	rt.Handle("GET "+warehouses+"/{id}/operations/{operationId}", "warehouse:read", a.getOperation)
	rt.Handle("POST "+warehouses+"/{id}/operations/{operationId}/start", "warehouse:write", a.startOperation)
	rt.Handle("POST "+warehouses+"/{id}/operations/{operationId}/complete", "warehouse:write", a.completeOperation)
	rt.Handle("POST "+warehouses+"/{id}/operations/{operationId}/cancel", "warehouse:write", a.cancelOperation)
}

// tally counts or sums documents by an ID field.
func tally[T any](ctx context.Context, store *repository.TenantStore[T], tenantID string, match bson.M, field string, sum interface{}) (map[uuid.UUID]int, error) {
	var rows []struct {
		ID    uuid.UUID `bson:"_id"`
		Total int       `bson:"total"`
	}
	err := store.Aggregate(ctx, tenantID, []bson.M{{"$match": match}, {"$group": bson.M{"_id": "$" + field, "total": bson.M{"$sum": sum}}}}, &rows)
	result := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		result[row.ID] = row.Total
	}
	return result, err
}

func (a *API) warehouseViews(ctx context.Context, tenantID string, warehouses []domain.Warehouse) ([]warehouseView, error) {
	match := bson.M{"warehouseId": bson.M{"$in": mapSlice(warehouses, func(w domain.Warehouse) uuid.UUID { return w.ID })}}
	stock, err := tally(ctx, a.items, tenantID, match, "warehouseId", "$quantity")
	if err != nil {
		return nil, err
	}
	locations, err := tally(ctx, a.locations, tenantID, match, "warehouseId", 1)
	if err != nil {
		return nil, err
	}
	operations, err := tally(ctx, a.operations, tenantID, match, "warehouseId", 1)
	if err != nil {
		return nil, err
	}
	return mapSlice(warehouses, func(w domain.Warehouse) warehouseView {
		status := "inactive"
		if w.IsActive {
			status = "active"
		}
		return warehouseView{Warehouse: w, Status: status, UtilizedCapacity: stock[w.ID], LocationCount: locations[w.ID], OperationCount: operations[w.ID]}
	}), nil
}

func (a *API) warehouseView(ctx context.Context, warehouse *domain.Warehouse) (*warehouseView, error) {
	views, err := a.warehouseViews(ctx, warehouse.TenantID.String(), []domain.Warehouse{*warehouse})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listWarehouses(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "name", "code", "address.city")
	if value := r.Query("type"); value != "" {
		filter["type"] = value
	}
	if value := r.Query("status"); value != "" {
		filter["isActive"] = value == "active"
	}
	page, err := a.warehouses.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"name": "name", "code": "code", "type": "type", "capacity": "capacity", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.warehouseViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Warehouse) warehouseView { index++; return views[index-1] }), nil
}

func (a *API) loadWarehouse(r *httpapi.Request) (*domain.Warehouse, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.warehouses.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getWarehouse(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	return a.warehouseView(r.Context(), warehouse)
}

func checkCapacity(capacity int) error {
	if capacity < 0 || capacity > maxQuantity {
		return apperr.InvalidArgument("capacity is not valid")
	}
	return nil
}

func (in *warehouseInput) apply(w *domain.Warehouse) error {
	set(&w.Code, in.Code)
	set(&w.Name, in.Name)
	set(&w.Address, in.Address)
	set(&w.Capacity, in.Capacity)
	w.Code, w.Name = strings.TrimSpace(w.Code), strings.TrimSpace(w.Name)
	if in.Type != nil {
		w.Type = domain.WarehouseType(*in.Type)
	}
	if !w.Type.IsValid() {
		return domain.ErrInvalidWarehouseType
	}
	if in.Status != nil {
		if *in.Status != "active" && *in.Status != "inactive" {
			return apperr.InvalidArgument("status is not valid")
		}
		w.IsActive = *in.Status == "active"
	}
	w.UpdatedAt = now()
	return cmp.Or(checkText("code", w.Code, true), checkText("name", w.Name, true), checkCapacity(w.Capacity))
}

func (a *API) createWarehouse(r *httpapi.Request) (interface{}, error) {
	var in warehouseInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	warehouse := domain.NewWarehouse(r.Tenant, "", "", domain.WarehouseTypeMain)
	if err := in.apply(warehouse); err != nil {
		return nil, err
	}
	if err := a.warehouses.Insert(r.Context(), warehouse); err != nil {
		if apperr.Is(err, apperr.CodeAlreadyExists) {
			return nil, apperr.AlreadyExists("a warehouse with code %s already exists", warehouse.Code)
		}
		return nil, err
	}
	a.record(r, "warehouse", "created", warehouse.ID, warehouse.Name)
	view, err := a.warehouseView(r.Context(), warehouse)
	return httpapi.Created(view), err
}

func (a *API) updateWarehouse(r *httpapi.Request) (interface{}, error) {
	var in warehouseInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	read := warehouse.UpdatedAt
	if err := in.apply(warehouse); err != nil {
		return nil, err
	}
	if err := a.warehouses.Replace(r.Context(), r.TenantID(), warehouse.ID.String(), bson.M{"updatedAt": read}, warehouse); err != nil {
		return nil, err
	}
	a.record(r, "warehouse", "updated", warehouse.ID, warehouse.Name)
	return a.warehouseView(r.Context(), warehouse)
}

func (a *API) deleteWarehouse(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	stock, err := a.items.Count(r.Context(), r.TenantID(), bson.M{"warehouseId": warehouse.ID})
	if err != nil {
		return nil, err
	}
	operations, err := a.operations.Count(r.Context(), r.TenantID(), bson.M{"warehouseId": warehouse.ID})
	if err != nil {
		return nil, err
	}
	locations, err := a.locations.Count(r.Context(), r.TenantID(), bson.M{"warehouseId": warehouse.ID})
	if err != nil {
		return nil, err
	}
	if stock+operations+locations > 0 {
		return nil, apperr.Conflict("this warehouse has stock, locations or operations, set it to inactive instead")
	}
	if err := a.warehouses.Delete(r.Context(), r.TenantID(), warehouse.ID.String(), nil); err != nil {
		return nil, err
	}
	a.record(r, "warehouse", "deleted", warehouse.ID, warehouse.Name)
	return nil, nil
}

func (a *API) listLocations(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	locations, err := a.locations.Find(r.Context(), r.TenantID(), bson.M{"warehouseId": warehouse.ID})
	if err != nil {
		return nil, err
	}
	stock, err := tally(r.Context(), a.items, r.TenantID(), bson.M{"warehouseId": warehouse.ID}, "locationId", "$quantity")
	if err != nil {
		return nil, err
	}
	return mapSlice(locations, func(l domain.WarehouseLocation) locationView {
		return locationView{WarehouseLocation: l, Occupancy: stock[l.ID]}
	}), nil
}

func (in *locationInput) apply(l *domain.WarehouseLocation) error {
	for _, field := range []struct{ target, value *string }{
		{&l.Code, in.Code}, {&l.Name, in.Name}, {&l.Type, in.Type}, {&l.Zone, in.Zone}, {&l.Aisle, in.Aisle}, {&l.Rack, in.Rack}, {&l.Bin, in.Bin},
	} {
		if field.value != nil {
			*field.target = strings.TrimSpace(*field.value)
		}
	}
	set(&l.Capacity, in.Capacity)
	set(&l.IsActive, in.IsActive)
	l.Name = cmp.Or(l.Name, l.Code)
	l.UpdatedAt = now()
	return cmp.Or(checkText("code", l.Code, true), checkText("name", l.Name, true), checkCapacity(l.Capacity))
}

func (a *API) createLocation(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	var in locationInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	location := &domain.WarehouseLocation{ID: uuid.New(), TenantID: r.Tenant, WarehouseID: warehouse.ID, Type: "bin", IsActive: true, CreatedAt: now()}
	if err := in.apply(location); err != nil {
		return nil, err
	}
	if err := a.locations.Insert(r.Context(), location); err != nil {
		if apperr.Is(err, apperr.CodeAlreadyExists) {
			return nil, apperr.AlreadyExists("location %s already exists in this warehouse", location.Code)
		}
		return nil, err
	}
	return httpapi.Created(locationView{WarehouseLocation: *location}), nil
}

func (a *API) loadLocation(r *httpapi.Request) (*domain.WarehouseLocation, int, error) {
	warehouseID, err := r.ID("id")
	if err != nil {
		return nil, 0, err
	}
	id, err := r.ID("locationId")
	if err != nil {
		return nil, 0, err
	}
	location, err := a.locations.FindOne(r.Context(), r.TenantID(), bson.M{"_id": id, "warehouseId": warehouseID})
	if err != nil {
		return nil, 0, err
	}
	stock, err := tally(r.Context(), a.items, r.TenantID(), bson.M{"locationId": id}, "locationId", "$quantity")
	return location, stock[location.ID], err
}

func (a *API) updateLocation(r *httpapi.Request) (interface{}, error) {
	var in locationInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	location, occupancy, err := a.loadLocation(r)
	if err != nil {
		return nil, err
	}
	read := location.UpdatedAt
	if err := in.apply(location); err != nil {
		return nil, err
	}
	if !location.IsActive && occupancy > 0 {
		return nil, domain.ErrCannotDeactivateLocationWithStock
	}
	if location.Capacity > 0 && location.Capacity < occupancy {
		return nil, domain.ErrCapacityCannotBeLessThanStock
	}
	if err := a.locations.Replace(r.Context(), r.TenantID(), location.ID.String(), bson.M{"updatedAt": read}, location); err != nil {
		return nil, err
	}
	return locationView{WarehouseLocation: *location, Occupancy: occupancy}, nil
}

func (a *API) deleteLocation(r *httpapi.Request) (interface{}, error) {
	location, _, err := a.loadLocation(r)
	if err != nil {
		return nil, err
	}
	used, err := a.items.Count(r.Context(), r.TenantID(), bson.M{"locationId": location.ID})
	if err != nil {
		return nil, err
	}
	open, err := a.operations.Count(r.Context(), r.TenantID(), bson.M{"items.locationId": location.ID, "status": bson.M{"$in": bson.A{"pending", "in_progress"}}})
	if err != nil {
		return nil, err
	}
	if used+open > 0 {
		return nil, apperr.Conflict("location %s is in use, set it to inactive instead", location.Code)
	}
	return nil, a.locations.Delete(r.Context(), r.TenantID(), location.ID.String(), nil)
}

func (a *API) operationViews(ctx context.Context, tenantID string, operations []domain.WarehouseOperation) ([]operationView, error) {
	var products, warehouses, locations, users []uuid.UUID
	for _, operation := range operations {
		users = append(users, operation.CreatedBy)
		if operation.ToWarehouseID != nil {
			warehouses = append(warehouses, *operation.ToWarehouseID)
		}
		for _, item := range operation.Items {
			products = append(products, item.ProductID)
			locations = append(locations, item.LocationID)
		}
	}
	known, err := a.loadStockNames(ctx, tenantID, append([]uuid.UUID{}, products...), warehouses, locations)
	if err != nil {
		return nil, err
	}
	userNames, err := a.userNames(ctx, tenantID, users)
	if err != nil {
		return nil, err
	}
	return mapSlice(operations, func(o domain.WarehouseOperation) operationView {
		view := operationView{WarehouseOperation: o, Reference: strings.ToUpper(string(o.Type)[:3]) + "-" + o.ID.String()[:8], CreatedByName: userNames[o.CreatedBy]}
		if o.ToWarehouseID != nil {
			view.ToWarehouse = known.warehouses[*o.ToWarehouseID]
		}
		view.Items = mapSlice(o.Items, func(i domain.OperationItem) operationItemView {
			product := known.products[i.ProductID]
			return operationItemView{ID: i.ID, ProductID: i.ProductID, ProductName: product.Name, SKU: product.SKU, LocationID: i.LocationID,
				LocationCode: known.locations[i.LocationID], ExpectedQty: i.Quantity, ActualQty: i.QuantityDone, Status: i.Status}
		})
		return view
	}), nil
}

func (a *API) operationView(ctx context.Context, operation *domain.WarehouseOperation) (*operationView, error) {
	views, err := a.operationViews(ctx, operation.TenantID.String(), []domain.WarehouseOperation{*operation})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// listOperations returns the latest operations of a warehouse, newest first.
func (a *API) listOperations(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"warehouseId": warehouse.ID}
	for _, field := range []string{"status", "type"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	page, err := a.operations.List(r.Context(), r.TenantID(), filter, repository.ListOptions{PageSize: 200})
	if err != nil {
		return nil, err
	}
	return a.operationViews(r.Context(), r.TenantID(), page.Data)
}

func (a *API) loadOperation(r *httpapi.Request) (*domain.WarehouseOperation, error) {
	warehouseID, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	id, err := r.ID("operationId")
	if err != nil {
		return nil, err
	}
	return a.operations.FindOne(r.Context(), r.TenantID(), bson.M{"_id": id, "warehouseId": warehouseID})
}

func (a *API) getOperation(r *httpapi.Request) (interface{}, error) {
	operation, err := a.loadOperation(r)
	if err != nil {
		return nil, err
	}
	return a.operationView(r.Context(), operation)
}

func (a *API) createOperation(r *httpapi.Request) (interface{}, error) {
	warehouse, err := a.loadWarehouse(r)
	if err != nil {
		return nil, err
	}
	if !warehouse.IsActive {
		return nil, apperr.Conflict("this warehouse is not active")
	}
	var in struct {
		Type          string     `json:"type"`
		ReferenceType string     `json:"referenceType"`
		ToWarehouseID *uuid.UUID `json:"toWarehouseId"`
		Notes         string     `json:"notes"`
		Items         []struct {
			ProductID   uuid.UUID `json:"productId"`
			LocationID  uuid.UUID `json:"locationId"`
			ExpectedQty int       `json:"expectedQty"`
		} `json:"items"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := cmp.Or(checkText("notes", in.Notes, false), checkText("reference type", in.ReferenceType, false)); err != nil {
		return nil, err
	}
	kind := domain.OperationType(in.Type)
	if stockEffect(kind) == effectUnknown {
		return nil, domain.ErrInvalidOperationType
	}
	if len(in.Items) == 0 || len(in.Items) > 500 {
		return nil, apperr.InvalidArgument("add between 1 and 500 items")
	}
	operation, err := domain.NewWarehouseOperation(r.Tenant, warehouse.ID, r.User, kind, in.ReferenceType, uuid.Nil)
	if err != nil {
		return nil, err
	}
	operation.Notes = in.Notes
	if kind == domain.OperationTypeTransfer {
		if in.ToWarehouseID == nil || *in.ToWarehouseID == warehouse.ID {
			return nil, apperr.InvalidArgument("choose another warehouse to transfer to")
		}
		if _, err := a.warehouses.Get(r.Context(), r.TenantID(), in.ToWarehouseID.String()); err != nil {
			return nil, err
		}
		operation.ToWarehouseID = in.ToWarehouseID
	}
	for _, item := range in.Items {
		if err := checkOperationQuantity(kind, item.ExpectedQty); err != nil {
			return nil, err
		}
		if _, err := a.products.Get(r.Context(), r.TenantID(), item.ProductID.String()); err != nil {
			return nil, err
		}
		if item.LocationID != uuid.Nil {
			if _, err := a.locations.FindOne(r.Context(), r.TenantID(), bson.M{"_id": item.LocationID, "warehouseId": warehouse.ID}); err != nil {
				return nil, err
			}
		}
		operation.AddItem(domain.OperationItem{ID: uuid.New(), ProductID: item.ProductID, LocationID: item.LocationID, Quantity: item.ExpectedQty, Status: "pending"})
	}
	if err := a.operations.Insert(r.Context(), operation); err != nil {
		return nil, err
	}
	a.record(r, "warehouse", "operation_created", operation.ID, warehouse.Name, string(kind))
	view, err := a.operationView(r.Context(), operation)
	return httpapi.Created(view), err
}

type effect int

const (
	effectUnknown effect = iota
	effectIn
	effectOut
	effectMove
	effectSigned // the quantity says whether stock is added or removed
	effectCount  // the quantity is what was counted
)

func stockEffect(kind domain.OperationType) effect {
	switch kind {
	case domain.OperationTypeReceipt, domain.OperationTypeReturn:
		return effectIn
	case domain.OperationTypeIssue:
		return effectOut
	case domain.OperationTypeTransfer:
		return effectMove
	case domain.OperationTypeAdjustment:
		return effectSigned
	case domain.OperationTypeCount:
		return effectCount
	}
	return effectUnknown
}

func checkOperationQuantity(kind domain.OperationType, quantity int) error {
	if quantity > maxQuantity || quantity < -maxQuantity {
		return apperr.InvalidArgument("quantity is not valid")
	}
	switch effect := stockEffect(kind); {
	case effect == effectCount && quantity < 0, effect == effectSigned && quantity == 0,
		effect != effectCount && effect != effectSigned && quantity <= 0:
		return apperr.InvalidArgument("quantity is not valid")
	}
	return nil
}

func (a *API) startOperation(r *httpapi.Request) (interface{}, error) {
	operation, err := a.loadOperation(r)
	if err != nil {
		return nil, err
	}
	operation, err = a.operations.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": operation.ID, "status": "pending"},
		bson.M{"$set": bson.M{"status": "in_progress", "startedAt": now(), "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	return a.operationView(r.Context(), operation)
}

func (a *API) cancelOperation(r *httpapi.Request) (interface{}, error) {
	operation, err := a.loadOperation(r)
	if err != nil {
		return nil, err
	}
	operation, err = a.operations.UpdateWhere(r.Context(), r.TenantID(),
		bson.M{"_id": operation.ID, "status": bson.M{"$in": bson.A{"pending", "in_progress"}}},
		bson.M{"$set": bson.M{"status": "cancelled", "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	return a.operationView(r.Context(), operation)
}

// stockChange is one step of an operation, kept so that it can be undone.
type stockChange struct {
	itemID uuid.UUID
	delta  int
	kind   domain.MovementType
}

// completeOperation changes the stock. If one item fails, for example because there is
// too little stock, the items before it are undone and the operation stays open.
func (a *API) completeOperation(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Items []struct {
			ID        uuid.UUID `json:"id"`
			ActualQty int       `json:"actualQty"`
		} `json:"items"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	operation, err := a.loadOperation(r)
	if err != nil {
		return nil, err
	}
	if corrects := operation.Type == domain.OperationTypeAdjustment || operation.Type == domain.OperationTypeCount; corrects && !r.May(auth.InventoryApprove) {
		return nil, apperr.Forbidden("someone who may approve stock corrections must complete this operation")
	}
	actual := map[uuid.UUID]int{}
	for _, item := range in.Items {
		actual[item.ID] = item.ActualQty
	}
	for i := range operation.Items {
		item := &operation.Items[i]
		item.QuantityDone = item.Quantity
		if quantity, ok := actual[item.ID]; ok {
			if quantity != 0 || stockEffect(operation.Type) == effectCount {
				if err := checkOperationQuantity(operation.Type, quantity); err != nil {
					return nil, err
				}
			}
			item.QuantityDone = quantity
		}
		item.Status = "completed"
	}
	ctx, tenantID := r.Context(), r.TenantID()
	operation, err = a.operations.UpdateWhere(ctx, tenantID, bson.M{"_id": operation.ID, "status": "in_progress"},
		bson.M{"$set": bson.M{"status": "completed", "items": operation.Items, "completedAt": now(), "updatedAt": now()}})
	if err != nil {
		return nil, err
	}

	why := movement{ReferenceType: "operation", ReferenceID: operation.ID, User: r.User, Reason: operation.Notes}
	var done []stockChange
	for _, item := range operation.Items {
		steps, err := a.operationSteps(ctx, r.Tenant, operation, item)
		if err == nil {
			for _, step := range steps {
				why.Type = step.kind
				if _, err = a.changeStock(ctx, tenantID, step.itemID.String(), step.delta, why); err != nil {
					break
				}
				done = append(done, step)
			}
		}
		if err != nil {
			a.undoOperation(ctx, tenantID, operation, done, why)
			return nil, err
		}
	}
	a.record(r, "warehouse", "operation_completed", operation.ID, string(operation.Type))
	return a.operationView(ctx, operation)
}

func (a *API) operationSteps(ctx context.Context, tenant uuid.UUID, operation *domain.WarehouseOperation, item domain.OperationItem) ([]stockChange, error) {
	kind := stockEffect(operation.Type)
	if item.QuantityDone == 0 && kind != effectCount {
		return nil, nil
	}
	if kind == effectOut || kind == effectMove {
		return a.takeSteps(ctx, tenant, operation, item)
	}
	stock, err := a.itemFor(ctx, tenant, item.ProductID, operation.WarehouseID, item.LocationID)
	if err != nil {
		return nil, err
	}
	switch kind {
	case effectIn:
		movementType := domain.MovementTypeReceipt
		if operation.Type == domain.OperationTypeReturn {
			movementType = domain.MovementTypeReturn
		}
		return []stockChange{{stock.ID, item.QuantityDone, movementType}}, nil
	case effectSigned:
		return []stockChange{{stock.ID, item.QuantityDone, domain.MovementTypeAdjustment}}, nil
	default:
		if stock.Quantity == item.QuantityDone {
			return nil, nil
		}
		return []stockChange{{stock.ID, item.QuantityDone - stock.Quantity, domain.MovementTypeCycleCount}}, nil
	}
}

// takeSteps takes stock from the given location, or from any locations of the warehouse
// if none was given. A transfer adds the same quantity to the other warehouse.
func (a *API) takeSteps(ctx context.Context, tenant uuid.UUID, operation *domain.WarehouseOperation, item domain.OperationItem) ([]stockChange, error) {
	filter := bson.M{"productId": item.ProductID, "warehouseId": operation.WarehouseID, "availableQty": bson.M{"$gt": 0}}
	if item.LocationID != uuid.Nil {
		filter["locationId"] = item.LocationID
	}
	stock, err := a.items.Find(ctx, tenant.String(), filter)
	if err != nil {
		return nil, err
	}
	movementType := domain.MovementTypeShipment
	if operation.Type == domain.OperationTypeTransfer {
		movementType = domain.MovementTypeTransferOut
	}
	var steps []stockChange
	left := item.QuantityDone
	for _, place := range stock {
		if take := min(left, place.AvailableQty); take > 0 {
			steps = append(steps, stockChange{place.ID, -take, movementType})
			left -= take
		}
	}
	if left > 0 {
		return nil, domain.ErrInsufficientInventory
	}
	if operation.Type == domain.OperationTypeTransfer {
		target, err := a.itemFor(ctx, tenant, item.ProductID, *operation.ToWarehouseID, uuid.Nil)
		if err != nil {
			return nil, err
		}
		steps = append(steps, stockChange{target.ID, item.QuantityDone, domain.MovementTypeTransferIn})
	}
	return steps, nil
}

func (a *API) undoOperation(ctx context.Context, tenantID string, operation *domain.WarehouseOperation, done []stockChange, why movement) {
	why.Reason = "Operation could not be completed"
	for i := len(done) - 1; i >= 0; i-- {
		a.undo(ctx, "revert stock", func(ctx context.Context) error {
			why.Type = done[i].kind
			_, err := a.changeStock(ctx, tenantID, done[i].itemID.String(), -done[i].delta, why)
			return err
		})
	}
	a.undo(ctx, "reopen operation", func(ctx context.Context) error {
		_, err := a.operations.UpdateWhere(ctx, tenantID, bson.M{"_id": operation.ID},
			bson.M{"$set": bson.M{"status": "in_progress", "completedAt": (*time.Time)(nil)}})
		return err
	})
}
