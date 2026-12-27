# Plan: Stripe module

Status: phases 1 to 4 are implemented and tested against a fake Stripe (2026-12-27). Not done: the sandbox runs under
"Testing", everything under "Before going live", and phase 5. How to set it up is in DEVELOPMENT.md.

The three decisions at the end were taken as proposed. What changed while building it:
- Refunds are kept inside the payment instead of a collection of their own. Reserving the amount and noting the refund is
  then one step that cannot stop halfway.
- The SDK pins API version `2026-12-16.endive`, which is newer than the one planned.
- `payoutLines` keeps the lines of each payout. Added routes: `GET /pay/{token}/pdf`, `POST /pay/{token}/refresh`,
  `POST /invoices/{id}/email`, `GET /payments/stripe/fees`.

## Goal

Clients pay ERP invoices online. Whatever then happens in Stripe (payment, refund, dispute, fee, payout) shows up in the
ERP without anyone typing it in.

The ERP stays the source of invoices, their numbers and VAT. Stripe only collects money: no Stripe Invoicing and no
Stripe Tax, because a second set of invoice numbers would conflict with the ERP's own.

## What exists

`internal/payments/stripe.go` and `internal/api/payments.go` already open a Stripe Checkout page for an invoice, complete
the payment from a signed webhook, refund, and cancel. Tests use a fake server; it was never tried with a real account.

Problems found while reading it:

| # | Problem | Effect |
|---|---------|--------|
| 1 | The address sent to the client is a Checkout Session, which lives at most 24 hours | Most invoice links are dead before the client pays |
| 2 | After paying, the client returns to `/payments/{id}`, a page that needs an ERP login | The client sees a login form instead of a confirmation |
| 3 | Refunds that fail later, and refunds made in the Stripe Dashboard, are ignored | The ERP shows wrong balances |
| 4 | Disputes are ignored | An invoice stays paid after the money was taken back |
| 5 | Fees and payouts are not read | A bank deposit cannot be matched to payments |
| 6 | If a webhook never arrives, nothing corrects it | A paid invoice stays open |
| 7 | UGX is sent as a zero-decimal currency, but Stripe expects two decimals | It would charge 1/100 of the amount |
| 8 | No API version is sent | Behaviour depends on the settings of the account |
| 9 | One key serves all tenants of an installation | With several companies, all money goes to one account |

## Design

```
Client ── /pay/{token} ──► ERP ── new Checkout Session ──► Stripe
                            ▲                                │
                            ├── webhook (signed) ◄───────────┤
                            └── hourly comparison ───────────┘
Payment · Refund · Dispute · Payout ──► invoice balance, reports, notifications
```

- **Location:** stays in the payment service. Stripe calls in `internal/payments`, rules in `internal/api/stripe_*.go`,
  pages in the `payments` plugin. No new service: it shares the data and the permissions.
- **Client:** replace the hand-written HTTP code with the official Go SDK (`stripe.Client`, pinned API version
  `2026-12-16.endive`) behind a small interface, so tests keep using a fake.
- **Payment page:** Stripe-hosted Checkout. Card details never touch the ERP. Payment methods are chosen in the Stripe
  Dashboard, never listed in code.
- **Events:** the webhook verifies the signature, stores the event under its unique ID and answers at once. A worker,
  built like `SendInvoices`, handles it with retries. Order is not guaranteed, so the worker fetches the current object from
  Stripe instead of trusting the event.
- **Safety net:** an hourly job compares open payments and recent refunds with Stripe and fixes what a lost webhook missed.

### Data

| Where | New |
|-------|-----|
| `Invoice` | `payToken` (random, revocable) |
| `Payment` | `fee`, `net`, `settlementCurrency`, `exchangeRate`, `payoutId`, `disputeStatus` |
| `Payment.refunds` | Stripe ID, amount, reason, status (`pending`, `succeeded`, `failed`), failure reason |
| `disputes` | Stripe ID, payment, amount, fee, reason, status, reply deadline |
| `payouts` | Stripe ID, amount, currency, arrival date, status, totals of payments, refunds, disputes and fees |
| `stripeEvents` | Event ID (unique), type, object ID, state, attempts, last error; removed after 90 days |

### Endpoints

| Route | Permission |
|-------|------------|
| `GET /pay/{token}`, `POST /pay/{token}/checkout` | public, rate limited |
| `POST /payments/webhooks/stripe` | public, signed (exists) |
| `POST`, `DELETE /invoices/{id}/pay-link` | `invoice:write` |
| `GET /payments/stripe/status`, `/payouts`, `/payouts/{id}`, `/disputes` | `payment:read` |
| `GET /payments/stripe/events`, `POST /payments/stripe/events/{id}/retry`, `POST /payments/stripe/sync` | `payment:delete` |

## Phases

Each phase can be released alone, with Go tests, page tests, Bulgarian texts and documentation.

### 1. Solid base
- SDK, pinned version, restricted API key, UGX fix, and an `integration_identifier` on sessions
- Event store, worker and hourly comparison
- Status card in Settings: connected or not, test or live mode, last event, failed events with "Try again"
- **Done when:** the same event sent twice, late or out of order gives the same result, and a payment whose webhook was
  dropped is found by the hourly job

### 2. Payment links
- Public page `/pay/{token}` in Bulgarian and English: seller, invoice number, amount due, PDF, "Pay". Nothing else about the
  client is shown. States: open, being processed, paid, no longer payable
- Each visit creates or reuses a session, so the link works as long as the invoice is open. Only one session per invoice is
  open at a time, and paying an invoice another way closes it
- "Copy payment link" on the invoice, the link on the PDF, and "Send by email" (the ERP has a mailer, but only for passwords)
- **Done when:** a client without an account pays an invoice a week after it was sent and sees a confirmation

### 3. Refunds and disputes
- Refunds become records with a status. A pending refund is reserved, and a failed one gives the amount back to the invoice
- Refunds made in the Stripe Dashboard are imported
- Disputes: notification with the deadline and a link to Stripe, where the evidence is submitted. A lost dispute makes
  the amount due again
- A refund does not replace a credit note. The ERP offers to create one when money is returned
- **Done when:** a failed refund, a Dashboard refund, and a won and a lost dispute each leave the right invoice balance

### 4. Fees and payouts
- Fee and net amount per payment, from Stripe's balance transactions
- Payouts page: each bank deposit with its payments, refunds, disputes and fees. The sum must equal the deposit, or a
  difference is shown. Stripe can only itemise automatic payouts
- The reconcile page uses this data, and shows each currency separately (today it always shows dollars)
- Stripe's monthly fee invoice is entered as a supplier bill in the existing Bills module; the page shows the total to
  compare it with
- **Done when:** every line of a sandbox payout is explained to the cent

### 5. Optional, after some use
- SEPA bank transfers: available to Bulgarian businesses in euro, cheaper for large invoices, but need a Stripe Customer per
  client and handling of partial payments
- Saved cards and automatic collection of recurring invoices
- One Stripe account per tenant (see question 1)

## Security
- Restricted key (`rk_`) with only what is needed: write Checkout Sessions and refunds; read payments, disputes,
  balance and payouts. Kept in the existing Kubernetes secret, never in the database, logs or browser
- Pay tokens have 256 random bits; unknown and revoked ones give the same answer
- The amount always comes from the invoice, never from the page. Live keys are refused outside production
- Two webhook secrets are accepted at once, because Stripe lets the old one overlap for up to 7 days when it is changed
- Refunds keep needing `payment:delete`, and every action goes to the activity log

## Testing
- Go: a fake Stripe for duplicates, wrong order, timeouts after Stripe already acted, wrong signatures and two clients
  paying at once
- Stripe sandbox: one full run per phase with test cards, 3-D Secure, failed payment, refund and dispute. Webhooks reach the
  local cluster through `stripe listen`
- Check in phase 3 that the dispute event names match the pinned API version

## Before going live
Verified Stripe account, bank account and automatic payouts, live restricted key, webhook on a public HTTPS address,
one small real payment with refund, and monitoring of failed events.

## Decisions
1. **One Stripe account or one per company?** Proposal: one per installation, and refuse other tenants. Per company
   needs encrypted keys in the database, so it should be decided before phase 1.
2. **When does a disputed invoice become unpaid?** Proposal: only when the dispute is lost; until then it is marked.
3. **Are payment links created for every sent invoice?** Proposal: yes when Stripe is on, with a switch in Settings.

For the accountant: whether online card payments need a fiscal receipt or registration under Bulgarian Regulation N-18
(Наредба Н-18), and how VAT on Stripe's fees is stated.
