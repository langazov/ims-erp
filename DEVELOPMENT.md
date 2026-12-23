# ERP System Development Environment

A complete local development environment for the ERP System microservices architecture.

## Quick Start

### Option A: Full Docker Compose Dev Stack (Backend + Frontend)

```bash
docker compose -f docker-compose.dev.yml up --build
```

This starts MongoDB, Redis, NATS, backend services, API Gateway, and frontend.

To stop:

```bash
docker compose -f docker-compose.dev.yml down
```

### Option B: Infrastructure + Local Services

### 1. Start Infrastructure (MongoDB, Redis, NATS)

```bash
docker-compose -f docker-compose.integration.yml up -d
```

### 2. Start All Backend Services

```bash
# Using the dev script (recommended)
./scripts/dev.sh start backend

# Or one service at a time:
./scripts/dev.sh start auth-service
```

### 3. Start Frontend

```bash
cd frontend
npm run dev
```

### 4. Login to the Application

Open http://localhost:5173/login and use the default admin credentials:

| Field | Value |
|-------|-------|
| Email | admin@erp.local |
| Password | Admin123! |
| Tenant ID | (leave empty - defaults to demo tenant) |

**Note:** The Tenant ID field can be left empty for the demo tenant. The demo tenant is automatically used if no tenant ID is provided.

## Default Admin Account

Create the first administrator once, after MongoDB has started. Set `ERP_ADMIN_PASSWORD` to choose the password:

```bash
./scripts/dev.sh seed
# or, for another database:
go run ./scripts/seed-admin -mongodb "mongodb://localhost:27017" -database erp_system
```

**Credentials:**
- **Email:** admin@erp.local
- **Password:** Admin123!
- **Tenant ID:** 00000000-0000-0000-0000-000000000001
- **Role:** admin (full system access)

## Available Commands

```bash
./scripts/dev.sh start                 # Start full environment (infra + backend + frontend)
./scripts/dev.sh stop                  # Stop full environment
./scripts/dev.sh restart               # Restart full environment
./scripts/dev.sh start infra           # Start infrastructure only
./scripts/dev.sh start backend         # Start all backend services
./scripts/dev.sh start frontend        # Start frontend only
./scripts/dev.sh start api-gateway     # Start a single backend service
./scripts/dev.sh stop order-service    # Stop a single backend service
./scripts/dev.sh status backend        # Check backend status
./scripts/dev.sh logs frontend         # View frontend logs
./scripts/dev.sh logs order-service    # View service logs
```

## Service Ports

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
| Payment Service | 8088 | Payments, refunds, Stripe webhook |
| Invoice Service | 8089 | Invoices and their PDFs |
| Analytics Service | 8090 | Dashboard, reports, activity, search, notifications |
| Document Service | 8091 | Files and their text |

## Infrastructure Ports

| Service | Port | Protocol |
|---------|------|----------|
| MongoDB | 27017 | TCP |
| Redis | 6379 | TCP |
| NATS | 4222 | TCP |

## API Endpoints

### Health Checks

```bash
curl http://localhost:8080/ready   # the gateway and the state of every service
curl http://localhost:8081/health  # one service; the same path on every port
```

### Calling the API

Everything except signing in needs an access token:

```bash
curl -X POST "http://localhost:8080/api/v1/auth/login?tenantId=00000000-0000-0000-0000-000000000001" \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@erp.local","password":"Admin123!"}'

curl http://localhost:8080/api/v1/clients -H "Authorization: Bearer <access token>"
```

### Frontend URLs

| Route | URL |
|-------|-----|
| Login | http://localhost:5173/login |
| Dashboard | http://localhost:5173/ |
| Clients | http://localhost:5173/clients |
| Products | http://localhost:5173/products |
| Inventory | http://localhost:5173/inventory |
| Orders | http://localhost:5173/orders |

## Configuration

Each service reads `cmd/<service>/<service>.yaml` when it is started in its folder, or the file
named by `ERP_CONFIG`. Environment variables override it: `ERP_MONGODB_URI`, `ERP_REDIS_ADDRESSES`,
`ERP_NATS_URLS`, `ERP_APP_PORT` and so on. `config.yaml.example` lists all settings.

- `ERP_AUTH_JWT_SECRET` is required and must be the same for all services. In production they
  refuse to start with the development value or with fewer than 32 characters.
- `ERP_SMTP_HOST` and the other `ERP_SMTP_*` values make password and invitation links go out by mail.
- `ERP_PAYMENTS_STRIPE_SECRET_KEY` and `ERP_PAYMENTS_STRIPE_WEBHOOK_SECRET` turn on online payments.
- `ERP_MINIO_ENDPOINT` stores documents in S3 or MinIO. Without it they are stored in MongoDB.
- `ERP_GATEWAY_<NAME>_URL` tells the gateway where a service is.

The text of PDFs and pictures is read with `pdftotext` and `tesseract` if they are installed.

## Tests

```bash
make test                          # unit tests
make test-integration              # also the API tests; needs MongoDB, Redis and NATS
cd frontend && npm test            # frontend unit tests
npm run test:smoke                 # every page in a browser, without a backend
npm run test:e2e -- workflow clients modules --project=chromium   # against the running services
```

## Troubleshooting

### Services not starting

1. Check if ports are already in use:
   ```bash
   lsof -i :8080
   ```

2. Check service logs:
   ```bash
   ./scripts/dev.sh logs
   ```

### MongoDB connection failed

Ensure MongoDB is running:
```bash
docker ps | grep mongo
```

### NATS connection issues

Ensure NATS is running on port 4222:
```bash
nats-server -p 4222 &
```

## Environment Variables

For frontend, create `frontend/.env`:

```env
VITE_API_URL=http://localhost:8080/api/v1
VITE_AUTH_ENABLED=true
```

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    Frontend (Svelte 5 SPA)                   │
│                      http://localhost:5173                   │
└─────────────────────────┬───────────────────────────────────┘
                          │
                          ▼
┌─────────────────────────────────────────────────────────────┐
│                    API Gateway                               │
│                      http://localhost:8080                   │
└─────────┬─────────┬─────────┬─────────┬─────────┬───────────┘
          │         │         │         │         │
          ▼         ▼         ▼         ▼         ▼
    ┌──────────┐┌──────────┐┌──────────┐┌──────────┐┌──────────┐
    │  Auth    ││  Client  ││Inventory ││ Product  ││  Order   │
    │ Service  ││ Service  ││ Service  ││ Service  ││ Service  │
    │ :8081    ││ :8082    ││ :8084    ││ :8085    ││ :8086    │
    └────┬─────┘└────┬─────┘└────┬─────┘└────┬─────┘└────┬─────┘
         │           │           │           │           │
         └───────────┴─────┬─────┴───────────┴───────────┘
                           │
         ┌─────────────────┼─────────────────┐
         │                 │                 │
         ▼                 ▼                 ▼
    ┌──────────┐    ┌──────────┐    ┌──────────┐
    │ MongoDB  │    │  Redis   │    │   NATS   │
    │ :27017   │    │  :6379   │    │  :4222   │
    └──────────┘    └──────────┘    └──────────┘
```
