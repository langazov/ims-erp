package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// UserRepository stores users in MongoDB. Field names are the lower-case Go names,
// as in the accounts that already exist.
type UserRepository struct {
	collection *mongo.Collection
}

// Accounts that were created before have an ObjectID as _id, so lookups use "id".
type userDocument struct {
	DocumentID  interface{} `bson:"_id"`
	domain.User `bson:",inline"`
}

// NewUserRepository returns a user store.
func NewUserRepository(db *repository.MongoDB) *UserRepository {
	return &UserRepository{collection: db.Collection("users")}
}

// EnsureIndexes makes emails unique within a tenant, and links to IMS Authy unique.
func (r *UserRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "tenantid", Value: 1}, {Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "authyissuer", Value: 1}, {Key: "authysubject", Value: 1}},
			Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"authysubject": bson.M{"$gt": ""}})},
	})
	if err != nil {
		return fmt.Errorf("failed to create user index: %w", err)
	}
	return nil
}

// Create adds a user.
func (r *UserRepository) Create(ctx context.Context, user *domain.User) error {
	_, err := r.collection.InsertOne(ctx, userDocument{DocumentID: user.ID.String(), User: *user})
	if mongo.IsDuplicateKeyError(err) {
		return apperr.AlreadyExists("a user with this email already exists")
	}
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}
	return nil
}

// Update saves a user.
func (r *UserRepository) Update(ctx context.Context, user *domain.User) error {
	result, err := r.collection.UpdateOne(ctx, byID(user.TenantID.String(), user.ID.String()), bson.M{"$set": user})
	if mongo.IsDuplicateKeyError(err) {
		return apperr.AlreadyExists("a user with this email already exists")
	}
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}
	if result.MatchedCount == 0 {
		return apperr.NotFound("user not found")
	}
	return nil
}

// Delete removes a user.
func (r *UserRepository) Delete(ctx context.Context, tenantID, id string) error {
	result, err := r.collection.DeleteOne(ctx, byID(tenantID, id))
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	if result.DeletedCount == 0 {
		return apperr.NotFound("user not found")
	}
	return nil
}

// FindByEmail returns the user with an email, or nil.
func (r *UserRepository) FindByEmail(ctx context.Context, email, tenantID string) (*domain.User, error) {
	return r.findOne(ctx, bson.M{"tenantid": tenantID, "email": email})
}

// FindByAuthy returns the user who is linked to an IMS Authy account, or nil.
func (r *UserRepository) FindByAuthy(ctx context.Context, tenantID, issuer, subject string) (*domain.User, error) {
	return r.findOne(ctx, bson.M{"tenantid": tenantID, "authyissuer": issuer, "authysubject": subject})
}

// FindByID returns the user with an ID, or nil.
func (r *UserRepository) FindByID(ctx context.Context, tenantID, id string) (*domain.User, error) {
	return r.findOne(ctx, byID(tenantID, id))
}

func (r *UserRepository) findOne(ctx context.Context, filter bson.M) (*domain.User, error) {
	var doc userDocument
	if err := r.collection.FindOne(ctx, filter).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to find user: %w", err)
	}
	return &doc.User, nil
}

// List returns one page of users that match a filter, and the number of matches.
func (r *UserRepository) List(ctx context.Context, tenantID string, filter bson.M, opts repository.ListOptions) ([]domain.User, int64, error) {
	query := bson.M{"tenantid": tenantID}
	for key, value := range filter {
		query[key] = value
	}
	total, err := r.collection.CountDocuments(ctx, query)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count users: %w", err)
	}
	if opts.SortBy == "" {
		opts.SortBy = "createdat"
	}
	order := -1
	if opts.SortAsc {
		order = 1
	}
	cursor, err := r.collection.Find(ctx, query, options.Find().
		SetSort(bson.D{{Key: opts.SortBy, Value: order}, {Key: "_id", Value: 1}}).
		SetSkip(int64(opts.Page-1)*int64(opts.PageSize)).SetLimit(int64(opts.PageSize)))
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list users: %w", err)
	}
	var docs []userDocument
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, 0, fmt.Errorf("failed to decode users: %w", err)
	}
	users := make([]domain.User, len(docs))
	for i := range docs {
		users[i] = docs[i].User
	}
	return users, total, nil
}

func byID(tenantID, id string) bson.M { return bson.M{"tenantid": tenantID, "id": id} }

// Names returns the display name of each user with one of the IDs.
func (r *UserRepository) Names(ctx context.Context, tenantID string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	result := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return result, nil
	}
	cursor, err := r.collection.Find(ctx, bson.M{"tenantid": tenantID, "id": bson.M{"$in": ids}})
	if err != nil {
		return nil, fmt.Errorf("failed to find users: %w", err)
	}
	var docs []userDocument
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("failed to decode users: %w", err)
	}
	for i := range docs {
		result[docs[i].ID] = DisplayName(&docs[i].User)
	}
	return result, nil
}

// DisplayName returns a user's full name, or their email if they have none.
func DisplayName(user *domain.User) string {
	if name := strings.TrimSpace(user.FullName()); name != "" {
		return name
	}
	return user.Email
}

// Count returns the number of users that match a filter.
func (r *UserRepository) Count(ctx context.Context, tenantID string, filter bson.M) (int64, error) {
	query := bson.M{"tenantid": tenantID}
	for key, value := range filter {
		query[key] = value
	}
	total, err := r.collection.CountDocuments(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}
	return total, nil
}
