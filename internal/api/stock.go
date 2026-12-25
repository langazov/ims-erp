package api

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// maxQuantity keeps stock arithmetic far away from integer overflow.
const maxQuantity = 1_000_000_000

// movement describes why stock changes.
type movement struct {
	Type          domain.MovementType
	Reason        string
	Notes         string
	ReferenceType string
	ReferenceID   uuid.UUID
	User          uuid.UUID
}

func itemVersion(i *domain.InventoryItem) *int64 { return &i.Version }
func productVersion(p *domain.Product) *int64    { return &p.Version }

func checkQuantity(quantity int) error {
	if quantity <= 0 || quantity > maxQuantity {
		return apperr.InvalidArgument("quantity must be between 1 and %d", maxQuantity)
	}
	return nil
}

// changeStock adds to or takes from an item and logs the movement. Reserved stock
// cannot be taken.
func (a *API) changeStock(ctx context.Context, tenantID, itemID string, delta int, why movement) (*domain.InventoryItem, error) {
	if delta == 0 || delta > maxQuantity || delta < -maxQuantity {
		return nil, apperr.InvalidArgument("quantity is not valid")
	}
	item, err := mutate(ctx, a.items, tenantID, itemID, itemVersion, func(item *domain.InventoryItem) error {
		if item.AvailableQty+delta < 0 {
			return domain.ErrInsufficientInventory
		}
		item.Adjust(delta, why.Reason)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return item, a.logMovement(ctx, item, delta, why)
}

func (a *API) logMovement(ctx context.Context, item *domain.InventoryItem, quantity int, why movement) error {
	entry := domain.NewInventoryTransaction(item.TenantID, item.ProductID, item.WarehouseID, why.User, why.Type, quantity)
	entry.SetReference(why.ReferenceType, why.ReferenceID)
	entry.Reason = why.Reason
	entry.Notes = why.Notes
	if quantity < 0 {
		entry.FromLocationID = &item.LocationID
	} else {
		entry.ToLocationID = &item.LocationID
	}
	return a.movements.Insert(ctx, entry)
}

// itemFor returns the stock record of a product at a location, creating an empty one
// if there is none yet.
func (a *API) itemFor(ctx context.Context, tenant uuid.UUID, productID, warehouseID, locationID uuid.UUID) (*domain.InventoryItem, error) {
	filter := bson.M{"productId": productID, "warehouseId": warehouseID, "locationId": locationID}
	item, err := a.items.FindOne(ctx, tenant.String(), filter)
	if err == nil || !apperr.Is(err, apperr.CodeNotFound) {
		return item, err
	}
	product, err := a.products.Get(ctx, tenant.String(), productID.String())
	if err != nil {
		return nil, err
	}
	if _, err := a.warehouses.Get(ctx, tenant.String(), warehouseID.String()); err != nil {
		return nil, err
	}
	if locationID != uuid.Nil {
		if _, err := a.locations.FindOne(ctx, tenant.String(), bson.M{"_id": locationID, "warehouseId": warehouseID}); err != nil {
			return nil, err
		}
	}
	item = domain.NewInventoryItem(tenant, productID, warehouseID, product.SKU, 0, product.Cost)
	item.LocationID = locationID
	if err := a.items.Insert(ctx, item); err != nil {
		if apperr.Is(err, apperr.CodeAlreadyExists) { // created by someone else just now
			return a.items.FindOne(ctx, tenant.String(), filter)
		}
		return nil, err
	}
	return item, nil
}

// reserveItem sets stock of one item aside.
func (a *API) reserveItem(ctx context.Context, tenantID, itemID string, quantity int, referenceType string, referenceID uuid.UUID) (*domain.StockReservation, error) {
	if err := checkQuantity(quantity); err != nil {
		return nil, err
	}
	item, err := mutate(ctx, a.items, tenantID, itemID, itemVersion, func(item *domain.InventoryItem) error {
		return item.Reserve(quantity)
	})
	if err != nil {
		return nil, err
	}
	reservation := domain.NewStockReservation(item.TenantID, item.ProductID, item.WarehouseID, referenceID, referenceType, quantity)
	reservation.ItemID = item.ID
	if err := a.reservations.Insert(ctx, reservation); err != nil {
		a.undo(ctx, "release stock", func(ctx context.Context) error {
			_, err := mutate(ctx, a.items, tenantID, itemID, itemVersion, func(item *domain.InventoryItem) error {
				item.ReleaseReservation(quantity)
				return nil
			})
			return err
		})
		return nil, err
	}
	return reservation, nil
}

// undo runs a compensating step even if the request was cancelled.
func (a *API) undo(ctx context.Context, what string, step func(context.Context) error) {
	if err := step(context.WithoutCancel(ctx)); err != nil {
		a.log.New(ctx).Error("Failed to undo a partial change", "step", what, "error", err)
	}
}

// reserveProduct sets stock aside for an order, from several places if needed.
// Products that do not track stock need no reservation.
func (a *API) reserveProduct(ctx context.Context, tenantID string, productID uuid.UUID, quantity int, orderID uuid.UUID) ([]domain.StockReservation, error) {
	if err := checkQuantity(quantity); err != nil {
		return nil, err
	}
	product, err := a.products.Get(ctx, tenantID, productID.String())
	if err != nil {
		return nil, err
	}
	if !product.Inventory.TrackInventory {
		return nil, nil
	}
	items, err := a.items.Find(ctx, tenantID, bson.M{"productId": productID})
	if err != nil {
		return nil, err
	}

	var made []domain.StockReservation
	remaining := quantity
	for _, item := range items {
		take := min(remaining, item.AvailableQty)
		if take <= 0 {
			continue
		}
		reservation, err := a.reserveItem(ctx, tenantID, item.ID.String(), take, "order", orderID)
		if err != nil {
			if errorsIsStock(err) { // sold in the meantime, try the next place
				continue
			}
			a.releaseAll(ctx, tenantID, made)
			return nil, err
		}
		made = append(made, *reservation)
		if remaining -= take; remaining == 0 {
			return made, nil
		}
	}
	rest, err := a.reserveUnlocated(ctx, tenantID, product, remaining, orderID)
	if err != nil {
		a.releaseAll(ctx, tenantID, made)
		return nil, err
	}
	return append(made, rest...), nil
}

// reserveUnlocated reserves stock that is kept on the product, not in a warehouse.
func (a *API) reserveUnlocated(ctx context.Context, tenantID string, product *domain.Product, quantity int, orderID uuid.UUID) ([]domain.StockReservation, error) {
	_, err := mutate(ctx, a.products, tenantID, product.ID.String(), productVersion, func(p *domain.Product) error {
		return p.ReserveStock(quantity)
	})
	if err != nil {
		if errorsIsStock(err) {
			return nil, apperr.Conflict("not enough stock of %s", product.Name)
		}
		return nil, err
	}
	reservation := domain.NewStockReservation(product.TenantID, product.ID, uuid.Nil, orderID, "order", quantity)
	if err := a.reservations.Insert(ctx, reservation); err != nil {
		a.undo(ctx, "release product stock", func(ctx context.Context) error {
			_, err := mutate(ctx, a.products, tenantID, product.ID.String(), productVersion, func(p *domain.Product) error {
				p.ReleaseReservation(quantity)
				return nil
			})
			return err
		})
		return nil, err
	}
	return []domain.StockReservation{*reservation}, nil
}

func (a *API) releaseAll(ctx context.Context, tenantID string, reservations []domain.StockReservation) {
	for _, reservation := range reservations {
		a.undo(ctx, "release reservation", func(ctx context.Context) error {
			_, err := a.closeReservation(ctx, tenantID, reservation.ID.String(), false, uuid.Nil)
			return err
		})
	}
}

// closeReservation ends an active reservation: the stock is either taken (commit) or
// made available again. Only one caller can close a reservation.
func (a *API) closeReservation(ctx context.Context, tenantID, id string, commit bool, user uuid.UUID) (*domain.StockReservation, error) {
	status := "released"
	if commit {
		status = "fulfilled"
	}
	reservation, err := a.reservations.UpdateWhere(ctx, tenantID,
		bson.M{"_id": id, "status": "active"},
		bson.M{"$set": bson.M{"status": status, "releasedAt": now()}})
	if err != nil {
		return nil, err
	}

	if reservation.ItemID == uuid.Nil {
		_, err = mutate(ctx, a.products, tenantID, reservation.ProductID.String(), productVersion, func(p *domain.Product) error {
			if commit {
				p.CommitReservation(reservation.Quantity)
			} else {
				p.ReleaseReservation(reservation.Quantity)
			}
			return nil
		})
		if err != nil {
			a.reopen(ctx, tenantID, id)
			return nil, err
		}
		return reservation, nil
	}

	item, err := mutate(ctx, a.items, tenantID, reservation.ItemID.String(), itemVersion, func(item *domain.InventoryItem) error {
		item.ReleaseReservation(reservation.Quantity)
		if commit {
			return item.Ship(reservation.Quantity)
		}
		return nil
	})
	if err != nil {
		a.reopen(ctx, tenantID, id)
		return nil, err
	}
	if commit {
		return reservation, a.logMovement(ctx, item, -reservation.Quantity, movement{
			Type: domain.MovementTypeShipment, ReferenceType: reservation.ReferenceType,
			ReferenceID: reservation.ReferenceID, User: user,
		})
	}
	return reservation, nil
}

func (a *API) reopen(ctx context.Context, tenantID, id string) {
	a.undo(ctx, "reopen reservation", func(ctx context.Context) error {
		_, err := a.reservations.UpdateWhere(ctx, tenantID, bson.M{"_id": id},
			bson.M{"$set": bson.M{"status": "active", "releasedAt": nil}})
		return err
	})
}

// stockLevel is the stock of a product in all warehouses.
type stockLevel struct {
	ProductID uuid.UUID       `bson:"_id"`
	OnHand    int             `bson:"onHand"`
	Reserved  int             `bson:"reserved"`
	Available int             `bson:"available"`
	Value     decimal.Decimal `bson:"value"`
}

func (a *API) stockLevels(ctx context.Context, tenantID string, products []uuid.UUID) (map[uuid.UUID]stockLevel, error) {
	var rows []stockLevel
	err := a.items.Aggregate(ctx, tenantID, []bson.M{
		{"$match": bson.M{"productId": bson.M{"$in": products}}},
		{"$group": bson.M{
			"_id": "$productId", "onHand": bson.M{"$sum": "$quantity"}, "reserved": bson.M{"$sum": "$reservedQty"},
			"available": bson.M{"$sum": "$availableQty"}, "value": bson.M{"$sum": "$totalValue"},
		}},
	}, &rows)
	if err != nil {
		return nil, err
	}
	levels := make(map[uuid.UUID]stockLevel, len(rows))
	for _, row := range rows {
		levels[row.ProductID] = row
	}
	return levels, nil
}

// stockStages adds onHand and available to products in a pipeline: the stock kept on
// the product itself plus the stock in warehouses.
var stockStages = []bson.M{
	{"$lookup": bson.M{"from": "inventory_items", "localField": "_id", "foreignField": "productId", "as": "stock"}},
	{"$addFields": bson.M{
		"onHand":    bson.M{"$add": bson.A{"$inventory.quantityOnHand", bson.M{"$sum": "$stock.quantity"}}},
		"available": bson.M{"$add": bson.A{"$inventory.quantityAvailable", bson.M{"$sum": "$stock.availableQty"}}},
	}},
	{"$project": bson.M{"stock": 0}},
}

// errorsIsStock reports whether an error means that there is too little stock.
func errorsIsStock(err error) bool {
	return errors.Is(err, domain.ErrInsufficientInventory) || err == error(domain.ErrInsufficientStock)
}
