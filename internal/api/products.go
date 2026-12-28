package api

import (
	"cmp"
	"regexp"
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

// Category groups products. Products refer to a category by its slug.
type Category struct {
	ID          uuid.UUID  `json:"id" bson:"_id"`
	TenantID    uuid.UUID  `json:"-" bson:"tenantId"`
	Name        string     `json:"name" bson:"name"`
	Slug        string     `json:"slug" bson:"slug"`
	Description string     `json:"description" bson:"description"`
	ParentID    *uuid.UUID `json:"parentId" bson:"parentId"`
	Status      string     `json:"status" bson:"status"`
	SortOrder   int        `json:"sortOrder" bson:"sortOrder"`
	CreatedAt   time.Time  `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt" bson:"updatedAt"`

	ProductCount int `json:"productCount" bson:"-"`
}

// PriceChange is an entry in a product's price history.
type PriceChange struct {
	ID        uuid.UUID       `json:"id" bson:"_id"`
	TenantID  uuid.UUID       `json:"-" bson:"tenantId"`
	ProductID uuid.UUID       `json:"-" bson:"productId"`
	Type      string          `json:"type" bson:"type"` // base or sale
	Price     decimal.Decimal `json:"price" bson:"price"`
	OldPrice  decimal.Decimal `json:"oldPrice" bson:"oldPrice"`
	StartDate *time.Time      `json:"startDate" bson:"startDate"`
	EndDate   *time.Time      `json:"endDate" bson:"endDate"`
	CreatedBy string          `json:"createdBy" bson:"createdBy"`
	CreatedAt time.Time       `json:"createdAt" bson:"createdAt"`
}

type productView struct {
	ID                uuid.UUID              `json:"id"`
	TenantID          uuid.UUID              `json:"tenantId"`
	SKU               string                 `json:"sku"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	Category          string                 `json:"category"`
	Price             decimal.Decimal        `json:"price"`
	SalePrice         *decimal.Decimal       `json:"salePrice"`      // only while a sale is running
	Cost              *decimal.Decimal       `json:"cost,omitempty"` // only for those who may see it
	StockQuantity     int                    `json:"stockQuantity"`
	AvailableQuantity int                    `json:"availableQuantity"`
	LowStockThreshold int                    `json:"lowStockThreshold"`
	TrackStock        bool                   `json:"trackStock"`
	Unit              string                 `json:"unit"`
	Images            []string               `json:"images"`
	Attributes        map[string]interface{} `json:"attributes"`
	VariantOf         *uuid.UUID             `json:"variantOf"`
	Status            domain.ProductStatus   `json:"status"`
	CreatedAt         time.Time              `json:"createdAt"`
	UpdatedAt         time.Time              `json:"updatedAt"`
}

type productInput struct {
	SKU               *string                 `json:"sku"`
	Name              *string                 `json:"name"`
	Description       *string                 `json:"description"`
	Category          *string                 `json:"category"`
	Price             *decimal.Decimal        `json:"price"`
	Cost              *decimal.Decimal        `json:"cost"`
	StockQuantity     *int                    `json:"stockQuantity"`
	LowStockThreshold *int                    `json:"lowStockThreshold"`
	TrackStock        *bool                   `json:"trackStock"`
	Unit              *string                 `json:"unit"`
	Status            *string                 `json:"status"`
	Images            *[]string               `json:"images"`
	Attributes        *map[string]interface{} `json:"attributes"`
}

// RegisterProducts adds the product endpoints.
func (a *API) RegisterProducts(rt *httpapi.Router) {
	products := base + "/products"
	rt.Handle("GET "+products, "product:read", a.listProducts)
	rt.Handle("POST "+products, "product:write", a.createProduct)
	rt.Handle("GET "+products+"/stats", "product:read", a.productStats)
	rt.Handle("GET "+products+"/categories", "product:read", a.listCategories)
	rt.Handle("POST "+products+"/categories", "product:write", a.createCategory)
	rt.Handle("PATCH "+products+"/categories/{id}", "product:write", a.updateCategory)
	rt.Handle("DELETE "+products+"/categories/{id}", "product:delete", a.deleteCategory)
	rt.Handle("GET "+products+"/{id}", "product:read", a.getProduct)
	rt.Handle("PATCH "+products+"/{id}", "product:write", a.updateProduct)
	rt.Handle("DELETE "+products+"/{id}", "product:delete", a.deleteProduct)
	rt.Handle("GET "+products+"/{id}/variants", "product:read", a.listVariants)
	rt.Handle("POST "+products+"/{id}/variants", "product:write", a.createVariant)
	rt.Handle("GET "+products+"/{id}/pricing", "product:read", a.getPricing)
	rt.Handle("POST "+products+"/{id}/pricing", "product:write", a.changePrice)
	rt.Handle("POST "+products+"/{id}/pricing/tiers", "product:write", a.createTier)
	rt.Handle("PATCH "+products+"/{id}/pricing/tiers/{tierId}", "product:write", a.updateTier)
	rt.Handle("DELETE "+products+"/{id}/pricing/tiers/{tierId}", "product:write", a.deleteTier)
}

func newProductView(r *httpapi.Request, p domain.Product, level stockLevel) productView {
	view := productView{
		ID: p.ID, TenantID: p.TenantID, SKU: p.SKU, Name: p.Name, Description: p.Description, Category: string(p.Category),
		Price: p.Pricing.ListPrice, StockQuantity: p.Inventory.QuantityOnHand + level.OnHand,
		AvailableQuantity: p.Inventory.QuantityAvailable + level.Available, LowStockThreshold: p.Inventory.ReorderPoint,
		TrackStock: p.Inventory.TrackInventory, Unit: p.Unit, Attributes: p.Attributes, VariantOf: p.VariantOf, Status: p.Status,
		Images:    mapSlice(p.Images, func(i domain.ProductImage) string { return i.URL }),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if r.May(auth.ProductCost) {
		view.Cost = &p.Cost
	}
	if onSale(p.Pricing, now()) {
		view.SalePrice = &p.Pricing.SalePrice
	}
	return view
}

func onSale(p domain.ProductPricing, at time.Time) bool {
	return p.SalePrice.IsPositive() && (p.ValidFrom == nil || !at.Before(*p.ValidFrom)) && (p.ValidUntil == nil || at.Before(*p.ValidUntil))
}

func (a *API) productViews(r *httpapi.Request, products []domain.Product) ([]productView, error) {
	levels, err := a.stockLevels(r.Context(), r.TenantID(), mapSlice(products, func(p domain.Product) uuid.UUID { return p.ID }))
	if err != nil {
		return nil, err
	}
	return mapSlice(products, func(p domain.Product) productView { return newProductView(r, p, levels[p.ID]) }), nil
}

func (a *API) productView(r *httpapi.Request, product *domain.Product) (*productView, error) {
	views, err := a.productViews(r, []domain.Product{*product})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listProducts(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "name", "sku", "description")
	for _, field := range []string{"category", "status"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if r.Query("includeVariants") != "true" {
		filter["variantOf"] = nil
	}
	sortable := map[string]string{"name": "name", "sku": "sku", "category": "category", "status": "status", "price": "pricing.listPrice", "createdAt": "createdAt"}
	if r.May(auth.ProductCost) {
		sortable["cost"] = "cost"
	}
	page, err := a.products.List(r.Context(), r.TenantID(), filter, r.ListOptions(sortable))
	if err != nil {
		return nil, err
	}
	views, err := a.productViews(r, page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Product) productView { index++; return views[index-1] }), nil
}

func (a *API) loadProduct(r *httpapi.Request) (*domain.Product, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.products.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getProduct(r *httpapi.Request) (interface{}, error) {
	product, err := a.loadProduct(r)
	if err != nil {
		return nil, err
	}
	return a.productView(r, product)
}

func (a *API) productStats(r *httpapi.Request) (interface{}, error) {
	count := func(condition interface{}) bson.M { return bson.M{"$sum": bson.M{"$cond": bson.A{condition, 1, 0}}} }
	active := bson.M{"$eq": bson.A{"$status", domain.ProductStatusActive}}
	tracked := bson.M{"$and": bson.A{active, "$inventory.trackInventory"}}
	var rows []struct {
		Total      int `bson:"total" json:"total"`
		Active     int `bson:"active" json:"active"`
		LowStock   int `bson:"lowStock" json:"lowStock"`
		OutOfStock int `bson:"outOfStock" json:"outOfStock"`
	}
	err := a.products.Aggregate(r.Context(), r.TenantID(), append(slices.Clone(stockStages), bson.M{"$group": bson.M{
		"_id": nil, "total": bson.M{"$sum": 1}, "active": count(active),
		"lowStock": count(bson.M{"$and": bson.A{tracked, bson.M{"$gt": bson.A{"$available", 0}},
			bson.M{"$lte": bson.A{"$available", "$inventory.reorderPoint"}}}}),
		"outOfStock": count(bson.M{"$and": bson.A{tracked, bson.M{"$lte": bson.A{"$available", 0}}}}),
	}}), &rows)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return map[string]int{"total": 0, "active": 0, "lowStock": 0, "outOfStock": 0}, nil
	}
	return rows[0], nil
}

// mayCost refuses a cost price from someone who may not see it.
func (in *productInput) mayCost(r *httpapi.Request) error {
	if in.Cost != nil && !r.May(auth.ProductCost) {
		return apperr.Forbidden("you do not have permission to change cost prices")
	}
	return nil
}

// apply changes a product. inWarehouses is the stock that is kept per warehouse and
// cannot be changed from here.
func (in *productInput) apply(p *domain.Product, inWarehouses int) error {
	if in.SKU != nil {
		p.SKU = strings.TrimSpace(*in.SKU)
	}
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
	}
	set(&p.Description, in.Description)
	set(&p.Unit, in.Unit)
	set(&p.Attributes, in.Attributes)
	set(&p.Inventory.TrackInventory, in.TrackStock)
	if in.Category != nil {
		p.Category = domain.ProductCategory(*in.Category)
	}
	if err := cmp.Or(checkText("SKU", p.SKU, true), checkText("name", p.Name, true), checkText("description", p.Description, false)); err != nil {
		return err
	}
	if in.Status != nil {
		status := domain.ProductStatus(*in.Status)
		if !slices.Contains([]domain.ProductStatus{domain.ProductStatusActive, domain.ProductStatusInactive, domain.ProductStatusDiscontinued}, status) {
			return apperr.InvalidArgument("status is not valid")
		}
		p.Status = status
	}
	price, cost := p.Pricing.ListPrice, p.Cost
	set(&price, in.Price)
	set(&cost, in.Cost)
	if err := cmp.Or(checkAmount("price", price), checkAmount("cost", cost)); err != nil {
		return err
	}
	p.Cost = cost.Round(4)
	p.SetPricing(price.Round(4), p.Pricing.SalePrice, p.Cost)
	if in.LowStockThreshold != nil {
		if *in.LowStockThreshold < 0 || *in.LowStockThreshold > maxQuantity {
			return apperr.InvalidArgument("low stock threshold is not valid")
		}
		p.Inventory.ReorderPoint = *in.LowStockThreshold
	}
	if in.StockQuantity != nil {
		if *in.StockQuantity < 0 || *in.StockQuantity > maxQuantity {
			return apperr.InvalidArgument("stock quantity is not valid")
		}
		onProduct := *in.StockQuantity - inWarehouses
		if onProduct < p.Inventory.QuantityReserved {
			return apperr.Conflict("%d units are kept in warehouses or reserved, adjust them under Inventory", inWarehouses+p.Inventory.QuantityReserved)
		}
		p.SetInventory(onProduct, p.Inventory.ReorderPoint, p.Inventory.ReorderQuantity)
	}
	if in.Images != nil {
		p.Images = []domain.ProductImage{}
		for _, url := range *in.Images {
			if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
				return apperr.InvalidArgument("an image must be a web address")
			}
			p.AddImage(domain.ProductImage{URL: url, IsPrimary: len(p.Images) == 0})
		}
	}
	p.UpdatedAt = now()
	return nil
}

func (a *API) insertProduct(r *httpapi.Request, in *productInput, parent *domain.Product) (interface{}, error) {
	if err := in.mayCost(r); err != nil {
		return nil, err
	}
	product, err := domain.NewProduct(r.Tenant, r.User, "", "", domain.ProductTypeGood, "", domain.DefaultCurrency)
	if err != nil {
		return nil, err
	}
	product.Status = domain.ProductStatusActive
	if parent != nil {
		product.VariantOf = &parent.ID
		product.Category, product.Unit = parent.Category, parent.Unit
	}
	if err := in.apply(product, 0); err != nil {
		return nil, err
	}
	if err := a.products.Insert(r.Context(), product); err != nil {
		if apperr.Is(err, apperr.CodeAlreadyExists) {
			return nil, apperr.AlreadyExists("a product with SKU %s already exists", product.SKU)
		}
		return nil, err
	}
	a.record(r, "product", "created", product.ID, product.Name)
	return httpapi.Created(newProductView(r, *product, stockLevel{})), nil
}

func (a *API) createProduct(r *httpapi.Request) (interface{}, error) {
	var in productInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return a.insertProduct(r, &in, nil)
}

func (a *API) updateProduct(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in productInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := in.mayCost(r); err != nil {
		return nil, err
	}
	var oldPrice decimal.Decimal
	product, err := mutate(r.Context(), a.products, r.TenantID(), id, productVersion, func(p *domain.Product) error {
		levels, err := a.stockLevels(r.Context(), r.TenantID(), []uuid.UUID{p.ID})
		if err != nil {
			return err
		}
		oldPrice = p.Pricing.ListPrice
		p.UpdatedBy = r.User
		return in.apply(p, levels[p.ID].OnHand)
	})
	if err != nil {
		return nil, err
	}
	if !oldPrice.Equal(product.Pricing.ListPrice) {
		if err := a.logPrice(r, product.ID, "base", product.Pricing.ListPrice, oldPrice, nil, nil); err != nil {
			return nil, err
		}
	}
	a.record(r, "product", "updated", product.ID, product.Name)
	return a.productView(r, product)
}

func (a *API) deleteProduct(r *httpapi.Request) (interface{}, error) {
	product, err := a.loadProduct(r)
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()
	stock, err := a.items.Count(ctx, tenantID, bson.M{"productId": product.ID, "quantity": bson.M{"$ne": 0}})
	if err != nil {
		return nil, err
	}
	orders, err := a.orders.Count(ctx, tenantID, bson.M{"lines.productId": product.ID})
	if err != nil {
		return nil, err
	}
	variants, err := a.products.Count(ctx, tenantID, bson.M{"variantOf": product.ID})
	if err != nil {
		return nil, err
	}
	if stock+orders+variants > 0 || product.Inventory.QuantityReserved > 0 {
		return nil, apperr.Conflict("this product has stock, orders or variants, set it to discontinued instead")
	}
	if err := a.products.Delete(ctx, tenantID, product.ID.String(), nil); err != nil {
		return nil, err
	}
	a.record(r, "product", "deleted", product.ID, product.Name)
	return nil, nil
}

func (a *API) listVariants(r *httpapi.Request) (interface{}, error) {
	product, err := a.loadProduct(r)
	if err != nil {
		return nil, err
	}
	variants, err := a.products.Find(r.Context(), r.TenantID(), bson.M{"variantOf": product.ID})
	if err != nil {
		return nil, err
	}
	return a.productViews(r, variants)
}

func (a *API) createVariant(r *httpapi.Request) (interface{}, error) {
	parent, err := a.loadProduct(r)
	if err != nil {
		return nil, err
	}
	if parent.VariantOf != nil {
		return nil, apperr.InvalidArgument("a variant cannot have variants")
	}
	var in productInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return a.insertProduct(r, &in, parent)
}

func (a *API) logPrice(r *httpapi.Request, productID uuid.UUID, kind string, price, oldPrice decimal.Decimal, from, until *time.Time) error {
	return a.prices.Insert(r.Context(), &PriceChange{
		ID: uuid.New(), TenantID: r.Tenant, ProductID: productID, Type: kind, Price: price, OldPrice: oldPrice,
		StartDate: from, EndDate: until, CreatedBy: r.Identity.Email, CreatedAt: now(),
	})
}

func (a *API) pricingView(r *httpapi.Request, product *domain.Product) (interface{}, error) {
	history, err := a.prices.List(r.Context(), r.TenantID(), bson.M{"productId": product.ID}, repository.ListOptions{PageSize: 200})
	if err != nil {
		return nil, err
	}
	type tierView struct {
		domain.PriceTier
		Discount float64 `json:"discount"`
	}
	tiers := mapSlice(product.PriceTiers, func(t domain.PriceTier) tierView {
		view := tierView{PriceTier: t}
		if list := product.Pricing.ListPrice; list.IsPositive() {
			view.Discount = list.Sub(t.Price).Div(list).Mul(decimal.NewFromInt(100)).Round(1).InexactFloat64()
		}
		return view
	})
	view, err := a.productView(r, product)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"product": view, "history": history.Data, "tiers": tiers}, nil
}

func (a *API) getPricing(r *httpapi.Request) (interface{}, error) {
	product, err := a.loadProduct(r)
	if err != nil {
		return nil, err
	}
	return a.pricingView(r, product)
}

// changePrice sets the normal price, or a sale price for a period. A sale price of 0
// ends the sale.
func (a *API) changePrice(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Type      string           `json:"type"`
		Price     *decimal.Decimal `json:"price"`
		Cost      *decimal.Decimal `json:"cost"`
		StartDate string           `json:"startDate"`
		EndDate   string           `json:"endDate"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.Price == nil || in.Type != "base" && in.Type != "sale" {
		return nil, apperr.InvalidArgument("type and price are required")
	}
	if err := checkAmount("price", *in.Price); err != nil {
		return nil, err
	}
	from, err := parseDate("start date", in.StartDate)
	if err != nil {
		return nil, err
	}
	until, err := parseDate("end date", in.EndDate)
	if err != nil {
		return nil, err
	}
	if until != nil && len(in.EndDate) == len(time.DateOnly) { // the last day is included
		end := until.AddDate(0, 0, 1)
		until = &end
	}
	if from != nil && until != nil && !from.Before(*until) {
		return nil, apperr.InvalidArgument("the end date must be after the start date")
	}

	if err := (&productInput{Cost: in.Cost}).mayCost(r); err != nil {
		return nil, err
	}
	var oldPrice, newPrice decimal.Decimal
	product, err := mutate(r.Context(), a.products, r.TenantID(), id, productVersion, func(p *domain.Product) error {
		change := productInput{Cost: in.Cost}
		oldPrice = p.Pricing.ListPrice
		if in.Type == "base" {
			change.Price = in.Price
		} else {
			if in.Price.GreaterThanOrEqual(p.Pricing.ListPrice) {
				return apperr.InvalidArgument("the sale price must be lower than the normal price")
			}
			p.Pricing.SalePrice, p.Pricing.ValidFrom, p.Pricing.ValidUntil = in.Price.Round(4), from, until
		}
		if err := change.apply(p, 0); err != nil {
			return err
		}
		newPrice = p.Pricing.ListPrice
		if in.Type == "sale" {
			newPrice = p.Pricing.SalePrice
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !oldPrice.Equal(newPrice) {
		if in.Type == "base" {
			from, until = nil, nil
		}
		if err := a.logPrice(r, product.ID, in.Type, newPrice, oldPrice, from, until); err != nil {
			return nil, err
		}
		a.record(r, "product", "price_changed", product.ID, product.Name)
	}
	return a.pricingView(r, product)
}

func (a *API) changeTiers(r *httpapi.Request, change func([]domain.PriceTier) ([]domain.PriceTier, error)) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	product, err := mutate(r.Context(), a.products, r.TenantID(), id, productVersion, func(p *domain.Product) error {
		tiers, err := change(p.PriceTiers)
		if err != nil {
			return err
		}
		slices.SortFunc(tiers, func(x, y domain.PriceTier) int { return cmp.Compare(x.MinQuantity, y.MinQuantity) })
		for i := 1; i < len(tiers); i++ {
			if tiers[i].MinQuantity == tiers[i-1].MinQuantity {
				return apperr.Conflict("there is already a tier for %d units", tiers[i].MinQuantity)
			}
		}
		p.PriceTiers = tiers
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.pricingView(r, product)
}

type tierInput struct {
	Name        *string          `json:"name"`
	MinQuantity *int             `json:"minQuantity"`
	Price       *decimal.Decimal `json:"price"`
}

func (in *tierInput) apply(tier domain.PriceTier) (domain.PriceTier, error) {
	set(&tier.Name, in.Name)
	set(&tier.MinQuantity, in.MinQuantity)
	set(&tier.Price, in.Price)
	tier.Name = strings.TrimSpace(tier.Name)
	if tier.MinQuantity < 1 || tier.MinQuantity > maxQuantity {
		return tier, apperr.InvalidArgument("minimum quantity must be at least 1")
	}
	return tier, cmp.Or(checkText("name", tier.Name, true), checkAmount("price", tier.Price))
}

func (a *API) createTier(r *httpapi.Request) (interface{}, error) {
	var in tierInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	tier, err := in.apply(domain.PriceTier{ID: uuid.New()})
	if err != nil {
		return nil, err
	}
	return a.changeTiers(r, func(tiers []domain.PriceTier) ([]domain.PriceTier, error) { return append(tiers, tier), nil })
}

func (a *API) updateTier(r *httpapi.Request) (interface{}, error) {
	var in tierInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	return a.changeTiers(r, func(tiers []domain.PriceTier) ([]domain.PriceTier, error) {
		for i := range tiers {
			if tiers[i].ID.String() == r.PathValue("tierId") {
				tier, err := in.apply(tiers[i])
				tiers[i] = tier
				return tiers, err
			}
		}
		return nil, apperr.NotFound("price tier not found")
	})
}

func (a *API) deleteTier(r *httpapi.Request) (interface{}, error) {
	return a.changeTiers(r, func(tiers []domain.PriceTier) ([]domain.PriceTier, error) {
		return slices.DeleteFunc(tiers, func(t domain.PriceTier) bool { return t.ID.String() == r.PathValue("tierId") }), nil
	})
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(text string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(text), "-"), "-")
}

func (a *API) listCategories(r *httpapi.Request) (interface{}, error) {
	categories, err := a.categories.Find(r.Context(), r.TenantID(), nil)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Slug  string `bson:"_id"`
		Count int    `bson:"count"`
	}
	err = a.products.Aggregate(r.Context(), r.TenantID(), []bson.M{
		{"$match": bson.M{"variantOf": nil}}, {"$group": bson.M{"_id": "$category", "count": bson.M{"$sum": 1}}}}, &rows)
	if err != nil {
		return nil, err
	}
	for i := range categories {
		for _, row := range rows {
			if row.Slug == categories[i].Slug {
				categories[i].ProductCount = row.Count
			}
		}
	}
	slices.SortStableFunc(categories, func(x, y Category) int {
		return cmp.Or(cmp.Compare(x.SortOrder, y.SortOrder), cmp.Compare(x.Name, y.Name))
	})
	return categories, nil
}

type categoryInput struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	ParentID    *string `json:"parentId"`
	Status      *string `json:"status"`
	SortOrder   *int    `json:"sortOrder"`
}

func (a *API) applyCategory(r *httpapi.Request, in *categoryInput, c *Category) error {
	set(&c.Name, in.Name)
	set(&c.Slug, in.Slug)
	set(&c.Description, in.Description)
	set(&c.Status, in.Status)
	set(&c.SortOrder, in.SortOrder)
	c.Name = strings.TrimSpace(c.Name)
	c.Slug = slugify(cmp.Or(c.Slug, c.Name))
	if err := cmp.Or(checkText("name", c.Name, true), checkText("slug", c.Slug, true), checkText("description", c.Description, false)); err != nil {
		return err
	}
	if c.Status != "active" && c.Status != "inactive" {
		return apperr.InvalidArgument("status is not valid")
	}
	if in.ParentID != nil {
		c.ParentID = nil
		if *in.ParentID != "" {
			parent, err := parseID("parent category", *in.ParentID)
			if err != nil {
				return err
			}
			// Walk up from the parent, so that a category cannot end up inside itself.
			for next, depth := &parent, 0; next != nil; depth++ {
				if *next == c.ID || depth > 20 {
					return apperr.InvalidArgument("a category cannot be inside itself")
				}
				category, err := a.categories.Get(r.Context(), r.TenantID(), next.String())
				if err != nil {
					return err
				}
				next = category.ParentID
			}
			c.ParentID = &parent
		}
	}
	taken, err := a.categories.Count(r.Context(), r.TenantID(), bson.M{"slug": c.Slug, "_id": bson.M{"$ne": c.ID}})
	if err != nil {
		return err
	}
	if taken > 0 {
		return apperr.AlreadyExists("a category with slug %s already exists", c.Slug)
	}
	c.UpdatedAt = now()
	return nil
}

func (a *API) createCategory(r *httpapi.Request) (interface{}, error) {
	var in categoryInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	category := &Category{ID: uuid.New(), TenantID: r.Tenant, Status: "active", CreatedAt: now()}
	if err := a.applyCategory(r, &in, category); err != nil {
		return nil, err
	}
	if err := a.categories.Insert(r.Context(), category); err != nil {
		return nil, err
	}
	return httpapi.Created(category), nil
}

func (a *API) updateCategory(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in categoryInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	category, err := a.categories.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	read, oldSlug := category.UpdatedAt, category.Slug
	if err := a.applyCategory(r, &in, category); err != nil {
		return nil, err
	}
	if err := a.categories.Replace(r.Context(), r.TenantID(), id, bson.M{"updatedAt": read}, category); err != nil {
		return nil, err
	}
	if oldSlug != category.Slug {
		_, err := a.products.UpdateMany(r.Context(), r.TenantID(), bson.M{"category": oldSlug},
			bson.M{"$set": bson.M{"category": category.Slug}, "$inc": bson.M{"version": 1}})
		if err != nil {
			return nil, err
		}
	}
	return category, nil
}

func (a *API) deleteCategory(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	category, err := a.categories.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	products, err := a.products.Count(r.Context(), r.TenantID(), bson.M{"category": category.Slug})
	if err != nil {
		return nil, err
	}
	children, err := a.categories.Count(r.Context(), r.TenantID(), bson.M{"parentId": id})
	if err != nil {
		return nil, err
	}
	if products+children > 0 {
		return nil, apperr.Conflict("move the products and subcategories of %s first", category.Name)
	}
	return nil, a.categories.Delete(r.Context(), r.TenantID(), id, nil)
}
