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

## Invoicing in the EU

Fill in **Settings > Company details** before sending the first invoice. For a seller in the EU:

- A draft gets its final number when it is sent, so a series has no gaps. An invoice that was sent cannot be changed or cancelled, only credited with a credit note.
- Sending is refused until the details that Article 226 of the VAT Directive requires are there. Items without VAT need a reason, such as reverse charge.
- `GET /api/v1/invoices/{id}/xml` returns the e-invoice as UBL 2.1 that follows EN 16931. It uses the Peppol BIS Billing 3.0 profile if both parties have a Peppol address and the invoice has a buyer reference or purchase order.
- Changing the company details needs the `company:write` permission, which only administrators have by default.

To check the e-invoices against the [official rules](https://github.com/ConnectingEurope/eInvoicing-EN16931), set `ERP_TEST_XML` to a folder when running the tests of `internal/api`. They write one file per VAT category there.

### Bills from suppliers

A bill is typed in, uploaded as a UBL 2.1 e-invoice, or received from a provider. It is then approved or rejected, and
marked as paid. The system does not make bank transfers.

- E-invoices are checked against the main EN 16931 rules on required content and sums, not against every rule. What is
  wrong, and a bank account that is new for the supplier, must be confirmed on approval. The original file is kept.
- Approving, paying and changing the bank account of a supplier need `purchase:delete`, which managers have by default.
- The purchase ledger lists the approved bills of a month. It is not the file that the tax authority expects, and it does
  not work out VAT that you must charge yourself (reverse charge and purchases from other EU countries).

### Bank accounts

Under **Bank**, statements in MT940 format are imported from the online banking of UBB. The endpoints are under
`/api/v1/bank`, in the payment service. What comes next is in `docs/bank-plan.md`.

- Files may overlap and can be imported again. A transaction is recognised by its day and everything the bank wrote about it.
- Use the same export settings each time. The bank describes a transaction differently in its two formats, so the import
  asks if new transactions look like known ones.
- A file whose transactions do not lead from its opening to its closing balance is refused. An account shows how much is
  missing between its first and its last statement.
- An account in leva and in euro is listed as two accounts.
- A transaction is matched with invoices, payments that were entered before, bills, Stripe payouts or a category. It can
  have several matches, and what they do not explain stays open. Matching an invoice books a payment on the day of the bank;
  matching a bill marks it as paid. An entered payment is only linked, so it is not booked twice.
- Undoing a match cancels the payment it has booked, and the invoice is due again. A bill returns to approved if the match
  had marked it as paid. A match whose payment was refunded cannot be undone.
- Automatic matching is switched on per account, is off at first and only affects transactions imported afterwards. It books
  an incoming transfer if the invoice number, the amount due and the currency agree and no other record could be meant. A
  number without its leading zeros only counts if the client paid from that IBAN before. If a payment is tried and fails, the
  transaction stays open for a person.
  Stripe payouts are linked the same way if the text names Stripe and only one payout has the amount.
- `bank:view` shows balances and transactions, `bank:match` imports and matches. Matching invoices and payments also needs
  `payment:write`, and matching bills `purchase:pay`. Managers have all of them by default, other roles do not see the
  bank at all.

### Time tracking

People enter time on projects, by hand or with a timer, and submit it for approval. Approved time is invoiced to the
client of the project. The endpoints are under `/api/v1/time`, in the invoice service.

- A position, such as "Senior Developer", has a suggested hourly rate. A project lists its team as person, position and
  rate, so one person can work in several positions at different rates.
- `time:write` lets people enter their own time. `time:delete`, which managers have by default, is for projects,
  approval, invoices, rates and the time of others. Without it the API sends no rates and no one else's time.
- The rate and currency of an entry are fixed when it is approved. Later changes to the project do not affect it.
- An invoice claims its entries before it is saved, so time cannot be invoiced twice. Deleting or cancelling the draft
  frees them. After a full credit note they are freed under **Invoicing**, as credited time is not always billed again.
- The hours of each invoice line are rounded to two decimals, so an invoice can differ from the statistics by cents.

**Projects and the rest of the ERP**

- `projectId` on an order, a supplier bill and each invoice line, because one invoice can charge several projects.
  Documents use their `entityType` "project" and `entityId`. The lists of orders, invoices and bills filter by `projectId`.
- `PUT /orders/{id}/project`, `/invoices/{id}/project` and `/bills/{id}/project` change the link at any time, as it is not
  printed. Orders and invoices only go on projects of their client. An order takes its invoice along and an invoice its
  credit notes. An invoice made from time stays with the projects of that time.
- The `billing` of a project is `hourly` or `fixed`. The time of a fixed-price project is never invoiced, because its order
  or agreed price is. This prevents charging the same work twice.
- `GET /time/projects/{id}/summary` adds up orders, invoices less credit notes, approved bills and time, without VAT and per
  currency. It needs `time:delete`, and shows orders, invoices and bills only to those who may read them.
- A project with orders, invoices, bills or documents cannot be deleted, only archived.

### E-invoice provider

Each provider, such as a Peppol access point, has its own API. The invoice service speaks this plain form, so a provider
needs a small adapter in between, or its own version of `internal/einvoice/provider.go`.

**Sending.** When an invoice or credit note is issued, and both sides have a Peppol address, the service sends within
half a minute `POST $ERP_EINVOICING_URL` with the UBL document as body and these headers: `Authorization: Bearer <API key>`,
`X-Sender` and `X-Receiver` (`scheme:number`), `X-Document-Number`, and `Idempotency-Key`, which stays the same when a
message is repeated. Any 2xx status means accepted; the body may be `{"id": "..."}`. 400, 404, 409 and 422 are final,
with the reason in `{"message": "..."}`. Anything else is tried up to 10 times.

**Receiving.** The provider sends `POST /api/v1/bills/incoming` with the UBL document as body and the header
`X-Signature: t=<unix time>,v1=<hex HMAC-SHA256 of "<time>.<body>" with the webhook secret>`. The Peppol address of the
buyer in the document decides which company gets the bill. Repeating a message changes nothing.

## Languages

The system is in English and Bulgarian. A browser set to Bulgarian starts in Bulgarian; the choice made
on the sign-in page or under Settings is kept in that browser.

- **Pages:** write the English text in `t('Delete {0}?', name)` from `$lib/i18n` and add the Bulgarian one to
  `frontend/src/lib/i18n/bg.ts`. Use `plural` for counts, `value` or `label` for statuses (with the gender of
  the noun: `'m'`, `'f'` or `'n'`) and `locale` for dates and numbers. If one English word needs two Bulgarian
  ones, add a hint that is not shown: `t('Receipt##document')`.
- **Server messages** stay in English in the Go code. Their Bulgarian text is in `server` in the same file.
  A message without one is shown in English.
- **Invoice PDF and password emails** follow the `Accept-Language` header, see `internal/lang`. Their texts are in
  `internal/api/invoice_pdf.go` and `internal/auth/mailer.go`.

`npm test` fails if a text of a page or an error of the server has no Bulgarian version, and
`npm run test:smoke` opens every page in Bulgarian and looks for English words.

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
| Payment Service | 8088 | Payments and refunds; Stripe: payment links, disputes, payouts and fees; bank statements |
| Invoice Service | 8089 | Invoices, suppliers, bills and the purchase ledger; time tracking |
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
- `ERP_SMTP_HOST` and the other `ERP_SMTP_*` values make password and invitation links and invoices go out by mail.
- `ERP_PAYMENTS_STRIPE_SECRET_KEY` and `ERP_PAYMENTS_STRIPE_WEBHOOK_SECRET` turn on online payments, see below. The
  payment and the invoice service need the same values.
- `ERP_EINVOICING_URL`, `ERP_EINVOICING_API_KEY` and `ERP_EINVOICING_WEBHOOK_SECRET` of the invoice service connect an
  e-invoice provider, see below.
- `ERP_MINIO_ENDPOINT` stores documents in S3 or MinIO. Without it they are stored in MongoDB.
- `ERP_GATEWAY_<NAME>_URL` tells the gateway where a service is.

The text of PDFs and pictures is read with `pdftotext` and `tesseract` if they are installed.

## Online payments with Stripe

One Stripe account serves one company of an installation, `ERP_PAYMENTS_STRIPE_TENANT_ID` (the default company if it is
not set). Others are not offered online payments. Live keys are refused unless `ERP_APP_ENVIRONMENT` is `production`.

1. Create a restricted key (`rk_test_…`, in a sandbox first). It needs write access to Checkout Sessions and to Charges and
   Refunds, and read access to Payment Intents, Disputes, Balance and Balance Transactions, and Payouts.
2. Set `ERP_PAYMENTS_STRIPE_SECRET_KEY`. Settings → Online payments shows whether it works after "Compare now".
3. Add a webhook endpoint `https://<your address>/api/v1/payments/webhooks/stripe` with API version `2026-12-16.endive`
   and these events, and put its secret into `ERP_PAYMENTS_STRIPE_WEBHOOK_SECRET`:
   - `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.async_payment_failed`,
     `checkout.session.expired`
   - `refund.created`, `refund.updated`, `refund.failed`
   - `charge.dispute.created`, `charge.dispute.updated`, `charge.dispute.closed`
   - `payout.created`, `payout.updated`, `payout.paid`, `payout.failed`, `payout.canceled`, `payout.reconciliation_completed`

   For a local installation run `stripe listen --forward-to localhost:8080/api/v1/payments/webhooks/stripe` instead; it
   prints the secret. While a secret is being replaced, set both, separated by a comma.
4. Choose the payment methods in Stripe's Dashboard. The code does not list them.

The webhook only stores that something happened. A worker of the payment service asks Stripe for the current state every 3
seconds, so repeated, late or reordered messages do no harm. An hourly comparison finds what a lost message missed.
Messages that keep failing appear in Settings with "Try again".

A refund returns money but does not change the invoice: create a credit note as well, or the amount is due again. The
invoice of a disputed payment stays paid until the dispute is lost.

## Permissions

Every route names the permission it needs, for example `invoice:issue`. `internal/auth/permissions.go` lists them all, and
`api/routes.json` shows which route needs which. In the browser, `src/lib/router/permissions.ts` lists what each page needs;
the menu, links and quick create follow it, and buttons name theirs with `needs`. After adding a route or a permission run
`UPDATE_ROUTES=1 go test ./internal/api -run ListIsCurrent`.

Access tokens last 15 minutes, so a changed role takes effect within that time.

## Signing in with IMS Authy

People can sign in with their IMS Authy account. Groups there decide what they may do in the ERP: a group carries scopes
such as `erp:invoice:issue`, and each scope is one permission. One IMS Authy tenant belongs to one ERP tenant. The IMS Authy
server must have `GROUP_SCOPES_ENABLED` switched on, or a group gives nothing.

1. `scripts/authy-setup.sh --redirect-uri https://<your address>/api/v1/auth/authy/callback` shows which scopes, groups and
   client it would create. Add `--apply` to create them. It uses `authyctl`, never removes anything, and can be repeated
   after an update. Name the server with `--context` and the tenant with `--tenant`.
2. Set these for the auth service. In the chart they are `config.authy`, except the first two, which go into the secret:

| Variable | Meaning |
|----------|---------|
| `ERP_AUTHY_CLIENT_ID`, `ERP_AUTHY_CLIENT_SECRET` | From the file that the script wrote |
| `ERP_AUTHY_MODE` | `local` (default): ERP passwords only. `both`: either. `authy`: IMS Authy only |
| `ERP_AUTHY_ISSUER` | `https://<server>/tenant/<tenant ID>` |
| `ERP_AUTHY_EMERGENCY_USER` | Email of the administrator who keeps an ERP password in mode `authy` |
| `ERP_AUTHY_TENANT_ID` | The ERP tenant, if it is not the default one |
| `ERP_AUTHY_CONSOLE_URL` | Address of the IMS Authy dashboard, for a link |
| `ERP_AUTHY_REDIRECT_URL` | Only if the API is not under the public address |

3. In mode `both`, Users → Move to IMS Authy lists who has not signed in with it yet and suggests a group. In this mode an
   ERP password still works, with the old role. Removing someone's groups locks them out only in mode `authy`.
4. Then set the mode to `authy`. The emergency administrator signs in at `/login?emergency`, for when IMS Authy is down.
   Every such sign-in is recorded. To go back, set the mode to `both`.

The first sign-in links to the ERP user with the same email if IMS Authy has verified it. Otherwise an administrator confirms
the link on the user's page. Without a match a user is created, but only for someone who has an `erp:` scope.

Each refresh of an ERP session also asks IMS Authy, so removed groups and disabled accounts take effect within 15 minutes.
While IMS Authy is down, people can work until their token ends, and then wait. If its answer gets lost, they sign in again.

On the local cluster, put the `config.authy` settings into `deployments/local/values.yaml.local`, which git ignores, and the
client ID and secret into the secret `erp-system-secrets`. `scripts/deploy-local.sh` then keeps them at every rebuild.

## Tests

```bash
make test                          # unit tests
make test-integration              # also the API tests; needs MongoDB, Redis and NATS
cd frontend && npm test            # frontend unit tests
npm run test:smoke                 # every page in a browser, without a backend
npm run test:layout                # nothing is cut off, on four window sizes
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
