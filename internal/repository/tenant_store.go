package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	defaultPageSize = 20
	maxPageSize     = 200
)

// Page is one page of results. Its JSON shape is what the frontend expects.
type Page[T any] struct {
	Data       []T   `json:"data"`
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	PageSize   int   `json:"pageSize"`
	TotalPages int   `json:"totalPages"`
}

// ListOptions controls paging and sorting. SortBy must be a stored field name.
type ListOptions struct {
	Page     int
	PageSize int
	SortBy   string
	SortAsc  bool
}

// TenantStore stores typed documents. Every method is limited to one tenant, so a
// caller cannot read or change another tenant's data by guessing an ID.
type TenantStore[T any] struct {
	collection *mongo.Collection
	name       string
}

// NewTenantStore returns a store for a collection. The name is used in error messages.
func NewTenantStore[T any](db *MongoDB, collection, name string) *TenantStore[T] {
	return &TenantStore[T]{collection: db.Collection(collection), name: name}
}

// EnsureIndex creates an index on the given fields, prefixed by the tenant.
func (s *TenantStore[T]) EnsureIndex(ctx context.Context, unique bool, fields ...string) error {
	keys := bson.D{{Key: "tenantId", Value: 1}}
	for _, field := range fields {
		keys = append(keys, bson.E{Key: field, Value: 1})
	}
	_, err := s.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    keys,
		Options: options.Index().SetUnique(unique),
	})
	if err != nil {
		return fmt.Errorf("failed to create %s index: %w", s.name, err)
	}
	return nil
}

// EnsureLookup creates an index for finding documents of any tenant by one field.
func (s *TenantStore[T]) EnsureLookup(ctx context.Context, field string) error {
	_, err := s.collection.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: field, Value: 1}}, Options: options.Index().SetSparse(true)})
	if err != nil {
		return fmt.Errorf("failed to create %s index: %w", s.name, err)
	}
	return nil
}

// EnsureExpiry removes documents some time after the date in a field.
func (s *TenantStore[T]) EnsureExpiry(ctx context.Context, field string, after time.Duration) error {
	_, err := s.collection.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: field, Value: 1}}, Options: options.Index().SetExpireAfterSeconds(int32(after.Seconds()))})
	if err != nil {
		return fmt.Errorf("failed to create %s index: %w", s.name, err)
	}
	return nil
}

// Save changes the match, or adds a document with the same values if there is none.
// The values in added are only set on a new document.
func (s *TenantStore[T]) Save(ctx context.Context, tenantID string, filter, values, added bson.M) (*T, error) {
	var doc T
	update := bson.M{"$set": values}
	if len(added) > 0 {
		update["$setOnInsert"] = added
	}
	err := s.collection.FindOneAndUpdate(ctx, scoped(tenantID, filter), update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&doc)
	if err != nil {
		return nil, fmt.Errorf("failed to save %s: %w", s.name, err)
	}
	return &doc, nil
}

// Insert adds a document.
func (s *TenantStore[T]) Insert(ctx context.Context, doc *T) error {
	if _, err := s.collection.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return apperr.AlreadyExists("%s already exists", s.name)
		}
		return fmt.Errorf("failed to create %s: %w", s.name, err)
	}
	return nil
}

// InsertNew adds the documents that are not there yet and returns how many it added.
func (s *TenantStore[T]) InsertNew(ctx context.Context, docs []T) (int, error) {
	if len(docs) == 0 {
		return 0, nil
	}
	items := make([]interface{}, len(docs))
	for i := range docs {
		items[i] = &docs[i]
	}
	_, err := s.collection.InsertMany(ctx, items, options.InsertMany().SetOrdered(false))
	if err == nil {
		return len(docs), nil
	}
	var failed mongo.BulkWriteException
	if !errors.As(err, &failed) || failed.WriteConcernError != nil {
		return 0, fmt.Errorf("failed to create %s: %w", s.name, err)
	}
	for _, problem := range failed.WriteErrors {
		if !mongo.IsDuplicateKeyError(problem.WriteError) {
			return 0, fmt.Errorf("failed to create %s: %w", s.name, err)
		}
	}
	return len(docs) - len(failed.WriteErrors), nil
}

// Get returns the document with the given ID.
func (s *TenantStore[T]) Get(ctx context.Context, tenantID, id string) (*T, error) {
	return s.FindOne(ctx, tenantID, bson.M{"_id": id})
}

// FindOne returns the first document that matches the filter.
func (s *TenantStore[T]) FindOne(ctx context.Context, tenantID string, filter bson.M) (*T, error) {
	var doc T
	if err := s.collection.FindOne(ctx, scoped(tenantID, filter)).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, apperr.NotFound("%s not found", s.name)
		}
		return nil, fmt.Errorf("failed to find %s: %w", s.name, err)
	}
	return &doc, nil
}

// Find returns every match, oldest first.
func (s *TenantStore[T]) Find(ctx context.Context, tenantID string, filter bson.M) ([]T, error) {
	return s.find(ctx, tenantID, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
}

func (s *TenantStore[T]) find(ctx context.Context, tenantID string, filter bson.M, opts *options.FindOptions) ([]T, error) {
	cursor, err := s.collection.Find(ctx, scoped(tenantID, filter), opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list %s: %w", s.name, err)
	}
	docs := []T{}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", s.name, err)
	}
	return docs, nil
}

// List returns one page of matches.
func (s *TenantStore[T]) List(ctx context.Context, tenantID string, filter bson.M, opts ListOptions) (*Page[T], error) {
	if opts.Page < 1 {
		opts.Page = 1
	}
	if opts.PageSize < 1 {
		opts.PageSize = defaultPageSize
	}
	opts.PageSize = min(opts.PageSize, maxPageSize)
	if opts.SortBy == "" {
		opts.SortBy = "createdAt"
	}
	order := -1
	if opts.SortAsc {
		order = 1
	}

	total, err := s.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, err
	}
	docs, err := s.find(ctx, tenantID, filter, options.Find().
		SetSort(bson.D{{Key: opts.SortBy, Value: order}, {Key: "_id", Value: order}}).
		SetSkip(int64(opts.Page-1)*int64(opts.PageSize)).
		SetLimit(int64(opts.PageSize)))
	if err != nil {
		return nil, err
	}
	return &Page[T]{
		Data:       docs,
		Total:      total,
		Page:       opts.Page,
		PageSize:   opts.PageSize,
		TotalPages: int((total + int64(opts.PageSize) - 1) / int64(opts.PageSize)),
	}, nil
}

// Count returns the number of matches.
func (s *TenantStore[T]) Count(ctx context.Context, tenantID string, filter bson.M) (int64, error) {
	total, err := s.collection.CountDocuments(ctx, scoped(tenantID, filter))
	if err != nil {
		return 0, fmt.Errorf("failed to count %s: %w", s.name, err)
	}
	return total, nil
}

// Replace saves a document if the stored one still matches guard. Pass the version
// or status that was read, so that two simultaneous changes cannot overwrite each other.
func (s *TenantStore[T]) Replace(ctx context.Context, tenantID, id string, guard bson.M, doc *T) error {
	filter := scoped(tenantID, guard)
	filter["_id"] = id
	result, err := s.collection.ReplaceOne(ctx, filter, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return apperr.AlreadyExists("%s already exists", s.name)
		}
		return fmt.Errorf("failed to update %s: %w", s.name, err)
	}
	if result.MatchedCount == 0 {
		return apperr.Conflict("%s was changed by someone else, reload and try again", s.name)
	}
	return nil
}

// UpdateWhere applies an update to one match and returns the new document.
// It returns a conflict if nothing matches.
func (s *TenantStore[T]) UpdateWhere(ctx context.Context, tenantID string, filter, update bson.M) (*T, error) {
	var doc T
	err := s.collection.FindOneAndUpdate(ctx, scoped(tenantID, filter), update,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, apperr.Conflict("%s cannot be changed in its current state", s.name)
		}
		return nil, fmt.Errorf("failed to update %s: %w", s.name, err)
	}
	return &doc, nil
}

// UpdateMany applies an update to every match and returns how many matched.
func (s *TenantStore[T]) UpdateMany(ctx context.Context, tenantID string, filter, update bson.M) (int64, error) {
	result, err := s.collection.UpdateMany(ctx, scoped(tenantID, filter), update)
	if err != nil {
		return 0, fmt.Errorf("failed to update %s: %w", s.name, err)
	}
	return result.MatchedCount, nil
}

// FindInAllTenants is for background jobs only. Never call it to answer a request.
func (s *TenantStore[T]) FindInAllTenants(ctx context.Context, filter bson.M, limit int64) ([]T, error) {
	cursor, err := s.collection.Find(ctx, filter, options.Find().SetLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("failed to list %s: %w", s.name, err)
	}
	docs := []T{}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", s.name, err)
	}
	return docs, nil
}

// Delete removes a document if it matches guard.
func (s *TenantStore[T]) Delete(ctx context.Context, tenantID, id string, guard bson.M) error {
	filter := scoped(tenantID, guard)
	filter["_id"] = id
	result, err := s.collection.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("failed to delete %s: %w", s.name, err)
	}
	if result.DeletedCount == 0 {
		return apperr.NotFound("%s not found", s.name)
	}
	return nil
}

// Aggregate runs a pipeline over the tenant's documents and decodes the rows into out.
func (s *TenantStore[T]) Aggregate(ctx context.Context, tenantID string, pipeline []bson.M, out interface{}) error {
	stages := append([]bson.M{{"$match": bson.M{"tenantId": tenantID}}}, pipeline...)
	cursor, err := s.collection.Aggregate(ctx, stages)
	if err != nil {
		return fmt.Errorf("failed to aggregate %s: %w", s.name, err)
	}
	if err := cursor.All(ctx, out); err != nil {
		return fmt.Errorf("failed to decode %s report: %w", s.name, err)
	}
	return nil
}

func scoped(tenantID string, filter bson.M) bson.M {
	result := make(bson.M, len(filter)+2)
	for key, value := range filter {
		result[key] = value
	}
	result["tenantId"] = tenantID
	return result
}

// SearchFilter matches text anywhere in one of the fields, ignoring case. The text
// is escaped, so it cannot be used to inject a pattern. Empty text matches everything.
func SearchFilter(text string, fields ...string) bson.M {
	text = strings.TrimSpace(text)
	if text == "" {
		return bson.M{}
	}
	matches := make([]bson.M, 0, len(fields))
	for _, field := range fields {
		matches = append(matches, bson.M{field: bson.M{"$regex": regexp.QuoteMeta(text), "$options": "i"}})
	}
	return bson.M{"$or": matches}
}

// Counter hands out numbers in sequence.
type Counter struct {
	collection *mongo.Collection
}

// NewCounter returns a counter backed by the counters collection.
func NewCounter(db *MongoDB) *Counter {
	return &Counter{collection: db.Collection("counters")}
}

// Current returns the last number that was handed out, or 0.
func (c *Counter) Current(ctx context.Context, tenantID, key string) (int64, error) {
	var doc struct {
		Sequence int64 `bson:"sequence"`
	}
	err := c.collection.FindOne(ctx, bson.M{"_id": tenantID + ":" + key}).Decode(&doc)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, fmt.Errorf("failed to read the %s number: %w", key, err)
	}
	return doc.Sequence, nil
}

// Next returns the next number for a tenant and key, starting at 1.
func (c *Counter) Next(ctx context.Context, tenantID, key string) (int64, error) {
	var doc struct {
		Sequence int64 `bson:"sequence"`
	}
	err := c.collection.FindOneAndUpdate(ctx,
		bson.M{"_id": tenantID + ":" + key},
		bson.M{"$inc": bson.M{"sequence": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return 0, fmt.Errorf("failed to get the next %s number: %w", key, err)
	}
	return doc.Sequence, nil
}
