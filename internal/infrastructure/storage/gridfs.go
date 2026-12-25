package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/gridfs"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// GridFS stores files in MongoDB, so that no separate storage server is needed.
type GridFS struct {
	database *mongo.Database
}

// NewGridFS returns a file store in a database.
func NewGridFS(database *mongo.Database) *GridFS { return &GridFS{database: database} }

func (g *GridFS) bucket(ctx context.Context, name string) (*gridfs.Bucket, error) {
	bucket, err := gridfs.NewBucket(g.database, options.GridFSBucket().SetName(name))
	if err != nil {
		return nil, fmt.Errorf("failed to open file bucket: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := errors.Join(bucket.SetReadDeadline(deadline), bucket.SetWriteDeadline(deadline)); err != nil {
			return nil, fmt.Errorf("failed to set deadline: %w", err)
		}
	}
	return bucket, nil
}

// Upload saves a file.
func (g *GridFS) Upload(ctx context.Context, bucketName, key string, data []byte, contentType string) error {
	bucket, err := g.bucket(ctx, bucketName)
	if err != nil {
		return err
	}
	err = bucket.UploadFromStreamWithID(key, key, bytes.NewReader(data), options.GridFSUpload().SetMetadata(bson.M{"contentType": contentType}))
	if err != nil {
		return fmt.Errorf("failed to store file: %w", err)
	}
	return nil
}

// Download reads a file.
func (g *GridFS) Download(ctx context.Context, bucketName, key string) ([]byte, error) {
	bucket, err := g.bucket(ctx, bucketName)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if _, err := bucket.DownloadToStream(key, &out); err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	return out.Bytes(), nil
}

// Delete removes a file. It is not an error if the file does not exist.
func (g *GridFS) Delete(ctx context.Context, bucketName, key string) error {
	bucket, err := g.bucket(ctx, bucketName)
	if err != nil {
		return err
	}
	if err := bucket.DeleteContext(ctx, key); err != nil && !errors.Is(err, gridfs.ErrFileNotFound) {
		return fmt.Errorf("failed to delete file: %w", err)
	}
	return nil
}
