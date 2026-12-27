// Package service starts and stops the HTTP services in the same way.
package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ims-erp/system/internal/api"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/infrastructure/storage"
	"github.com/ims-erp/system/internal/mail"
	"github.com/ims-erp/system/internal/messaging"
	"github.com/ims-erp/system/internal/payments"
	"github.com/ims-erp/system/internal/repository"
	"github.com/ims-erp/system/pkg/logger"
	"github.com/ims-erp/system/pkg/tracer"
)

const (
	devSecret       = "dev-secret-key-change-in-production"
	minSecretLength = 32
)

// Env is what a service is built from.
type Env struct {
	Config *config.Config
	Log    *logger.Logger
	DB     *repository.MongoDB
	API    *api.API
	Router *httpapi.Router
	Tokens *auth.JWTService

	ctx context.Context
}

// Every runs a job now and then at an interval, until the service stops.
func (e *Env) Every(interval time.Duration, name string, job func(context.Context) error) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if err := job(e.ctx); err != nil && e.ctx.Err() == nil {
				e.Log.Error("Background job failed", "job", name, "error", err)
			}
			select {
			case <-e.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// CheckSecret refuses to start with a missing secret, or with a guessable one in production.
func CheckSecret(cfg *config.Config) error {
	if cfg.Auth.JWT_SECRET == "" {
		return errors.New("auth.jwt_secret is required, set ERP_AUTH_JWT_SECRET to the same value for all services")
	}
	if cfg.App.Environment == "production" && (cfg.Auth.JWT_SECRET == devSecret || len(cfg.Auth.JWT_SECRET) < minSecretLength) {
		return fmt.Errorf("auth.jwt_secret must be a random value of at least %d characters in production", minSecretLength)
	}
	return nil
}

// newStripe returns nil if Stripe is not set up. A key for real money is refused outside
// production, so that a test cannot charge anyone.
func newStripe(cfg *config.Config) (*payments.Stripe, error) {
	stripe := payments.NewStripe(cfg.Payments.StripeSecretKey, cfg.Payments.StripeWebhookSecret)
	if stripe != nil && stripe.Live() && cfg.App.Environment != "production" {
		return nil, errors.New("payments.stripe_secret_key is a live key, which is only allowed in production")
	}
	return stripe, nil
}

// Main runs a service until it is told to stop. Setup registers its endpoints.
func Main(name string, setup func(*Env) error) {
	if err := run(name, setup); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

func run(name string, setup func(*Env) error) error {
	cfg, log, stop, err := Start(name)
	if err != nil {
		return err
	}
	defer stop()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := repository.NewMongoDB(cfg.MongoDB, log)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close(context.Background()) }()
	publisher, err := messaging.NewPublisher(messaging.NATSConfig{
		URLs: cfg.NATS.URLs, Username: cfg.NATS.Username, Password: cfg.NATS.Password, Token: cfg.NATS.Token,
		MaxReconnect: cfg.NATS.MaxReconnect, ReconnectWait: cfg.NATS.ReconnectWait, ConnectTimeout: cfg.NATS.ConnectTimeout,
		JetStream: cfg.NATS.JetStream.Enabled, StreamPrefix: cfg.NATS.JetStream.StreamPrefix,
	}, log)
	if err != nil {
		return err
	}
	defer func() { _ = publisher.Close() }()

	files, err := fileStore(ctx, cfg, db)
	if err != nil {
		return err
	}
	provider, err := einvoice.NewProvider(cfg.EInvoicing.URL, cfg.EInvoicing.APIKey, cfg.EInvoicing.WebhookSecret)
	if err != nil {
		return err
	}
	stripe, err := newStripe(cfg)
	if err != nil {
		return err
	}
	linkKey := sha256.Sum256([]byte("document-links:" + cfg.Auth.JWT_SECRET))
	tokens := auth.NewJWTService(&cfg.Auth, log)
	options := api.Options{Stripe: stripe, StripeTenant: cfg.Payments.StripeTenantID,
		Provider: provider, Files: files, LinkKey: linkKey[:], PublicURL: cfg.App.PublicURL}
	if sender := mail.NewSender(cfg.SMTP); sender != nil {
		options.Mailer = sender
	}
	env := &Env{Config: cfg, Log: log, DB: db, Tokens: tokens, Router: httpapi.NewRouter(tokens, log), ctx: ctx,
		API: api.New(db, publisher, log, options)}
	if err := env.API.EnsureIndexes(ctx); err != nil {
		return fmt.Errorf("failed to create indexes: %w", err)
	}
	health := healthHandler(name, db)
	env.Router.HandleRaw("GET /health", health)
	env.Router.HandleRaw("GET /ready", health)
	if err := setup(env); err != nil {
		return err
	}
	return Serve(ctx, cfg, log, env.Router)
}

// Start loads the configuration of a service and sets up logging and tracing.
func Start(name string) (*config.Config, *logger.Logger, func(), error) {
	cfg, err := config.Load(os.Getenv("ERP_CONFIG"), name)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := CheckSecret(cfg); err != nil {
		return nil, nil, nil, err
	}
	log, err := logger.New(logger.Config{Level: cfg.Logging.Level, Format: cfg.Logging.Format, ServiceName: cfg.App.Name})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create logger: %w", err)
	}
	traces, err := tracer.New(tracer.Config{
		Enabled: cfg.Tracing.Enabled, ServiceName: cfg.App.Name, ExporterType: cfg.Tracing.ExporterType,
		Endpoint: cfg.Tracing.Endpoint, SamplerType: cfg.Tracing.SamplerType, SamplerRatio: cfg.Tracing.SamplerRatio,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create tracer: %w", err)
	}
	messaging.SetupTracePropagation()
	return cfg, log, func() {
		_ = traces.Shutdown(context.Background())
		_ = log.Sync()
	}, nil
}

// Serve answers requests until the context ends, then finishes the open ones.
func Serve(ctx context.Context, cfg *config.Config, log *logger.Logger, handler http.Handler) error {
	server := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.App.Port), Handler: httpapi.RequestID(log, handler), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: cfg.App.ReadTimeout, WriteTimeout: cfg.App.WriteTimeout, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("Service started", "service", cfg.App.Name, "port", cfg.App.Port)
	select {
	case err := <-failed:
		return fmt.Errorf("server failed: %w", err)
	case <-ctx.Done():
	}
	log.Info("Service is stopping", "service", cfg.App.Name)
	stopping, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(stopping); err != nil {
		return fmt.Errorf("failed to stop cleanly: %w", err)
	}
	return nil
}

func healthHandler(name string, db *repository.MongoDB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		status, code := "healthy", http.StatusOK
		if err := db.Health(ctx); err != nil {
			status, code = "unhealthy", http.StatusServiceUnavailable
		}
		httpapi.WriteJSON(w, code, map[string]string{"service": name, "status": status})
	})
}

// fileStore keeps documents in MongoDB, or in an S3 compatible server if one is configured.
func fileStore(ctx context.Context, cfg *config.Config, db *repository.MongoDB) (api.FileStore, error) {
	if cfg.MinIO.Endpoint == "" || cfg.MinIO.AccessKey == "" {
		return storage.NewGridFS(db.Database()), nil
	}
	store, err := storage.NewMinIOStorageService(storage.MinIOConfig{
		Endpoint: cfg.MinIO.Endpoint, AccessKey: cfg.MinIO.AccessKey, SecretKey: cfg.MinIO.SecretKey, UseSSL: cfg.MinIO.UseSSL, Region: cfg.MinIO.Region,
	})
	if err != nil {
		return nil, err
	}
	bucket := cfg.MinIO.BucketPrefix + api.DocumentBucket
	exists, err := store.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("failed to reach file storage: %w", err)
	}
	if !exists {
		if err := store.CreateBucket(ctx, bucket); err != nil {
			return nil, err
		}
	}
	return prefixed{store, cfg.MinIO.BucketPrefix}, nil
}

// prefixed adds the configured prefix to bucket names.
type prefixed struct {
	store  api.FileStore
	prefix string
}

func (p prefixed) Upload(ctx context.Context, bucket, key string, data []byte, contentType string) error {
	return p.store.Upload(ctx, p.prefix+bucket, key, data, contentType)
}

func (p prefixed) Download(ctx context.Context, bucket, key string) ([]byte, error) {
	return p.store.Download(ctx, p.prefix+bucket, key)
}

func (p prefixed) Delete(ctx context.Context, bucket, key string) error {
	return p.store.Delete(ctx, p.prefix+bucket, key)
}
