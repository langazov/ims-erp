# IMS ERP System

A comprehensive Enterprise Resource Planning (ERP) system built with Go microservices architecture.

## Architecture Overview

```
Browser (Svelte 5 single-page app)
  └── API Gateway :8080
        ├── auth 8081            ├── warehouse 8087
        ├── client-query 8082    ├── payment 8088
        ├── client-command 8083  ├── invoice 8089
        ├── inventory 8084       ├── analytics 8090
        ├── product 8085         └── document 8091
        └── order 8086
              └── MongoDB · Redis · NATS
```

## Technology Stack

- **Backend**: Go 1.26
- **Frontend**: Svelte 5, Vite
- **Database**: MongoDB
- **Cache**: Redis (rate limiting, sessions)
- **Messaging**: NATS (an event for every change)
- **Monitoring**: health endpoints, OpenTelemetry tracing
- **API Gateway**: Reverse proxy with authentication
- **Configuration**: Viper with YAML support

## Services

| Service | Port | Description |
|---------|------|-------------|
| API Gateway | 8080 | Entry point for the frontend; forwards to the services |
| Auth Service | 8081 | Sign-in, users, roles |
| Client Query Service | 8082 | Reads clients |
| Client Command Service | 8083 | Changes clients |
| Inventory Service | 8084 | Stock, movements, adjustments, reservations |
| Product Service | 8085 | Products, categories, variants, pricing |
| Order Service | 8086 | Orders from creation to delivery |
| Warehouse Service | 8087 | Warehouses, locations, operations |
| Payment Service | 8088 | Payments and refunds; Stripe: payment links, disputes, payouts and fees; bank statements |
| Invoice Service | 8089 | Invoices, credit notes and EN 16931 e-invoices; suppliers, their bills and the purchase ledger; time tracking |
| Analytics Service | 8090 | Dashboard, reports, activity, search, notifications |
| Document Service | 8091 | Files and their text |

## Quick Start

### Prerequisites

- Go 1.26+
- Node.js 22+
- MongoDB 7+
- Redis 7+
- NATS 2.10+

```bash
./scripts/dev.sh start    # databases, all services and the frontend
./scripts/dev.sh seed     # the first administrator, once
```

Then open http://localhost:5173. `docker compose -f docker-compose.dev.yml up` runs everything in
containers instead. See [DEVELOPMENT.md](DEVELOPMENT.md) for settings, tests and the default account.

## API Documentation

### OpenAPI Spec

The complete API specification is available at:

- [OpenAPI 3.0 Specification](api/openapi.yaml)
- Swagger UI (when running docs service)

### Authentication

All protected endpoints require Bearer token authentication:

```http
Authorization: Bearer <your-jwt-token>
```

### Rate Limiting

- 1000 requests per minute per client address

## Project Structure

```
ims-erp/
├── api/                    # API specifications
│   └── openapi.yaml       # OpenAPI 3.0 spec
├── cmd/                    # Service entry points
│   ├── api-gateway/
│   ├── auth-service/
│   ├── client-command-service/
│   ├── client-query-service/
│   ├── invoice-service/
│   ├── payment-service/
│   ├── product-service/
│   ├── order-service/
│   └── inventory-service/
├── internal/               # Application logic
│   ├── api/               # Endpoints and business rules
│   ├── auth/              # Authentication
│   ├── gateway/           # API gateway
│   ├── httpapi/           # Router, permissions, errors
│   ├── payments/          # Stripe
│   ├── service/           # Starts and stops a service
│   ├── commands/          # Command handlers
│   ├── config/            # Configuration
│   ├── domain/            # Domain models
│   ├── events/            # Event handlers
│   ├── integration/       # Integration tests
│   ├── messaging/         # NATS messaging
│   ├── middleware/        # HTTP middleware
│   ├── queries/           # Query handlers
│   ├── rbac/              # Role-based access control
│   └── repository/        # Data access
├── pkg/                    # Shared libraries
│   ├── errors/
│   ├── logger/
│   ├── metrics/
│   └── tracer/
├── deployments/           # Kubernetes/Helm
├── scripts/              # Build scripts
├── Makefile
├── docker-compose.integration.yml
└── config.yaml.example
```

## Key Features

- **Time tracking:** timer and weekly timesheets, several positions and rates per person, approval, invoices from approved time and statistics per developer; a project brings together its orders, invoices, supplier bills and documents
- **English and Bulgarian:** pages, server messages, printed invoices and password emails; change the language on the sign-in page or under Settings

### Reads, Writes and Events
- Clients are read and changed by separate services
- Every change is recorded in the activity log and published to NATS

### Multi-Tenancy
- Tenant isolation at data level
- Tenant-scoped RBAC
- Tenant-specific configurations

### Monitoring
- OpenTelemetry distributed tracing
- `/health` and `/ready` on every service

### Security
- JWT-based authentication, or sign-in with IMS Authy, whose groups decide what people may do
- Separate permissions for approving, issuing, paying and refunding
- Refresh token rotation
- Rate limiting
- CORS support

## Development

### Adding a New Service

1. Create service directory in `cmd/`
2. Implement main.go with health endpoints
3. Add domain models in `internal/domain/`
4. Add command/query handlers if needed
5. Update API gateway routing
6. Add to docker-compose and Kubernetes manifests

### Running Tests

```bash
# Unit tests
make test

# Integration tests
docker-compose -f docker-compose.integration.yml up -d
make test-integration

# With coverage
make test-coverage
```

### Code Quality

```bash
# Format code
make fmt

# Run linter
make lint

# Run vet
make vet
```

## Deployment

### Kubernetes

```bash
# Deploy to Kubernetes
kubectl apply -f deployments/kubernetes/

# Or use Helm
helm install erp-system deployments/helm/erp-system/
```

### Docker

```bash
# Build images
make docker-build

# Push images
make docker-push
```

## License

MIT
