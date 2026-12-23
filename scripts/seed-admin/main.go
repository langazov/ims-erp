// Command seed-admin creates the first administrator. It leaves an existing account
// alone unless -reset-password is given.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/repository"
	"github.com/ims-erp/system/pkg/logger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-admin:", err)
		os.Exit(1)
	}
}

func run() error {
	uri := flag.String("mongodb", cmp.Or(os.Getenv("MONGODB_URI"), "mongodb://localhost:27017"), "MongoDB connection URI")
	database := flag.String("database", cmp.Or(os.Getenv("MONGODB_DATABASE"), "erp_system"), "MongoDB database name")
	tenant := flag.String("tenant", "00000000-0000-0000-0000-000000000001", "tenant ID")
	email := flag.String("email", "admin@erp.local", "email of the administrator")
	reset := flag.Bool("reset-password", false, "set the password of an existing administrator")
	flag.Parse()
	password := cmp.Or(os.Getenv("ERP_ADMIN_PASSWORD"), "Admin123!")

	tenantID, err := uuid.Parse(*tenant)
	if err != nil {
		return fmt.Errorf("invalid tenant ID: %w", err)
	}
	log, err := logger.New(logger.Config{Level: "error", Format: "console", ServiceName: "seed-admin"})
	if err != nil {
		return fmt.Errorf("failed to create logger: %w", err)
	}
	db, err := repository.NewMongoDB(config.MongoDBConfig{URI: *uri, Database: *database, ServerSelection: 5 * time.Second}, log)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer func() { _ = db.Close(ctx) }()

	users := auth.NewUserRepository(db)
	user, err := users.FindByEmail(ctx, *email, tenantID.String())
	if err != nil {
		return err
	}
	if user != nil && !*reset {
		fmt.Printf("%s already exists, nothing changed. Use -reset-password to set its password.\n", *email)
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	now := time.Now().UTC()
	if user != nil {
		user.PasswordHash, user.UpdatedAt = string(hash), now
		user.Unlock()
		user.Status = domain.UserStatusActive
		if err := users.Update(ctx, user); err != nil {
			return err
		}
		fmt.Printf("The password of %s was set.\n", *email)
		return nil
	}
	user = &domain.User{ID: uuid.New(), TenantID: tenantID, Email: *email, PasswordHash: string(hash), FirstName: "System", LastName: "Administrator",
		Role: "admin", TenantRole: "admin", Permissions: []string{"*"}, Status: domain.UserStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := users.Create(ctx, user); err != nil {
		return err
	}
	fmt.Printf("Administrator created.\n  Email:  %s\n  Tenant: %s\n", *email, tenantID)
	if os.Getenv("ERP_ADMIN_PASSWORD") == "" {
		fmt.Printf("  Password: %s (change it after signing in)\n", password)
	}
	return nil
}
