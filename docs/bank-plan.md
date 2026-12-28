# Plan: bank module (UBB)

Status: phases 1 and 2 are implemented (2026-12-28), but not tried with a real file from UBB. The rest is a proposal.
Phase 2 is done when a real month was explained with it, which is still to be shown.

What changed while building phase 2:

- The IBANs of clients are read from the matches themselves instead of a separate collection, so undoing a match also
  forgets the IBAN
- Suggestions need `bank:match`, because they show clients, invoices and bills
- Matching also needs the right to change the record: `payment:write` or `purchase:pay`
- Stripe payouts are linked by amount and day. They are only automatic if the text of the transfer names Stripe

What changed while building phase 1:
- A transaction is always recognised by a hash of its day, the bank's text and its position among equal ones. The bank's
  reference is not unique: a fee can have the one of its transfer.
- `bank_statements` keeps the balances of each file. An account shows the sum that is missing between them.
- The permissions `pay` and `connect` are added with the phases that use them.
- The key of a synced line must be the same as that of an imported one, or phase 3 stores everything twice. This is open.

## Goal

Transfers from clients settle their invoices, and approved bills are paid from the ERP, without anyone typing in bank
statements. Every line on the bank account is explained by an invoice, a bill, a Stripe payout or a note.

Every payment is still signed by a person in UBB Online. The ERP cannot move money by itself.

## What the bank offers

UBB has two APIs. The one for us is **UBB Integration via API**, for business clients and their own accounts. The PSD2 API
on developer.ubb.bg is for licensed providers; its documents are used below only as a hint.

**v2** is the "Technical Document on UBB Integration via API", version 2.0 of 2026-08-01, read in full. It describes the rules
but has **no addresses, fields, state codes or error codes**; the bank has to supply those. The version from 2022 is still
online and outdated. **PSD2** marks facts from search extracts of the PSD2 rules of 2026, which may differ for us.

| Topic | Fact | Source | Effect on the design |
|-------|------|--------|----------------------|
| Certificate | A QWAC certificate for the organisation is required. The bank checks its public part, then issues client ID and secret | v2 | Buy it first; nothing works without it |
| Certificate | A new certificate means a new client ID and secret | v2 | Renewal is planned work, with a reminder |
| Token | Client ID and secret, valid 60 minutes | v2 | Keep it in memory, renew early |
| Consent | Signed within 24 hours or deleted, valid 180 days | v2 | Reminders before it ends |
| Consent | The person who signs chooses the accounts and the kinds of information at the bank | v2 | Read afterwards what was really allowed |
| Consent | One active per client, cannot be changed | v2 | Adding an account means a new consent. No second system can have its own |
| Transactions | Periods of at least one day, pages of up to 1,000 | v2 | Read whole days, drop what is already known |
| Transactions | At most 15 pages "per day per account", but no limit on the number of requests | v2 | Unclear: pages we may fetch in a day, or pages that one day can have. Assume the first until the bank answers |
| Payments | In euro: within UBB, SEPA, SEPA Instant, TARGET. Other currencies: SWIFT. To the budget: all but Instant and SWIFT | v2 | SEPA first |
| Payments | Signed at the bank within 24 hours. Further signatures are given in UBB Online | v2 | An order can be partly signed, or expire |
| Payments | States `RCVD`, `ACCP`, `ACSC`, `RJCT` | PSD2 | See "Paying bills" |
| Bulk | 2 to 200 payments of one type, within UBB or SEPA only | v2 | Group the bills by type |
| Bulk | One error, or the debit account among the receivers, and nothing is paid | v2 | Check before sending; the bills succeed or fail together |
| Bulk | The first transfer has the same reference number as the whole bulk | v2 | Do not take that number for a duplicate |

## What exists

| Part | Now | Needed |
|------|-----|--------|
| `Payment` with method `bank_transfer` | Typed in by hand | Created from a bank line |
| `finishPayment`, `settleInvoice` | Settle an invoice, also if overpaid | Used as they are |
| `Bill.Pay` | Only notes that a bill was paid, always in full | Called when the bank has paid |
| IBAN of a supplier | Confirmed on approval of a bill | The only IBAN that may be paid |
| `Payout` | Knows what Stripe sent to the bank | Matched to its bank line |
| `/payments/reconcile` | Lists payments by day, without bank data | Gets a link to the bank page |

## Design

```
UBB API ──► sync ──┐
                   ├──► bank lines ──► matching ──► payment · bill · payout · note
MT940 file ────────┘
Approved bills ──► payment order ──► UBB ──► signature in UBB Online ──► state ──► bill paid
```

- **Location:** the payment service. Calls to the bank in `internal/bank`, rules in `internal/api/bank_*.go`, pages in a new
  plugin `bank`. No new service, for the same reason as with Stripe: it shares the data.
- **Client:** a small interface (`Accounts`, `Balances`, `Transactions`, `CreateConsent`, `Consent`, `DeleteConsent`,
  `SendPayment`, `PaymentState`), so tests use a fake and another bank can be added.
- **MT940 import:** UBB also publishes its MT940 statement format. Importing such files feeds the same bank lines. It
  lets matching be built and used before the bank grants access, and is the way out when a consent has ended.
- **One company per installation**, `ERP_BANK_UBB_TENANT_ID`, as with Stripe.

### Sync

- Every two hours from 06:00 to 22:00, that is 9 calls per account. The other 6 pages are for "Refresh now" and for days
  with more than 1,000 lines. A counter per account and day in the database stops before the limit. If the bank confirms
  that repeated requests do not count, it can run hourly and the counter is not needed.
- Each run reads from three days before the last complete one, so late bookings are found.
- `Every` runs in each copy of the service, so a run first takes a lease in the database. Otherwise two copies would use up
  the pages.
- A line is stored once, under a unique index on account and bank reference. If the bank gives no stable reference, a hash
  of date, amount, IBAN, text **and position among equal lines** is used: two equal transfers on one day are both real.
- Opening balance plus lines must equal the closing balance. If not, the day is shown as incomplete.

### Matching

| Bank line | Suggested match | Booked without asking |
|-----------|-----------------|-----------------------|
| Incoming | Invoice number in the text, amount, IBAN of the client | Only if number, amount due and currency agree, and only one invoice fits |
| Incoming, from Stripe | Payout with the same amount and a close date | Same rule |
| Outgoing | Payment order sent from the ERP; else a bill by IBAN, amount and number | Only for payment orders |
| Fees, tax, salaries, own transfers | Category and note | Never |

- With continuous numbering, invoice `0000000123` is often written as `123`, which can be anything. Without the leading zeros
  a number only counts if the client's IBAN is known too.
- A confirmed match remembers the IBAN of the client.
- A transfer that someone already typed in is **linked** to its bank line, never booked a second time.
- One line can pay several invoices, and several lines one invoice. What is left over stays visible as open.
- A match can be undone. This needs a new way to reverse a completed bank payment.

### Paying bills

| Bank | Order in the ERP | Bill |
|------|------------------|------|
| not sent yet | `draft` | approved, locked for other payments |
| no answer | `unknown` | locked |
| `RCVD` | `waiting for signature`, also while a further signature is missing | locked |
| `ACCP` | `signed` | locked |
| `ACSC` | `paid` | paid, with the date from the bank |
| `RJCT`, or 24 hours without signature | `rejected`, `expired` | free again |

- The order is saved with its own reference before it is sent. **If the answer is lost, it is never sent again
  automatically.** It becomes `unknown` until its state is found at the bank or a person decides.
- Amount and IBAN always come from the approved bill. An IBAN that differs from the confirmed one of the supplier is refused.
- A unique index allows one open order per bill.

### Data

| Collection | Content |
|------------|---------|
| `bank_accounts` | IBAN, currency, name, balance and its time, last complete day, pages used today |
| `bank_consents` | Bank ID, state, accounts, signing link, end date |
| `bank_lines` | Account, bank reference, dates, amount, currency, other party and IBAN, text, source, state, matches |
| `bank_orders` | Bills, amount, debit account, reference, bank ID, state, history, who created it |

### Permissions

A new module `bank` with `view`, `match`, `pay` and `connect`.

- It is `view` and not `read` on purpose: the roles `user` and `viewer` have `*:read` and would see all balances.
- `connect` is for administrators only. `businessPermissions` must leave it out, or managers get it.
- `pay` prepares orders. Signing rights stay with the bank.

### Endpoints

| Route | Permission |
|-------|------------|
| `GET /bank/accounts`, `GET /bank/lines` | `bank:view` |
| `GET /bank/lines/{id}/suggestions`, `POST /bank/lines/{id}/matches`, `DELETE /bank/lines/{id}/matches/{matchId}`, `PATCH /bank/accounts/{id}`, `POST /bank/import`, `POST /bank/sync` | `bank:match` |
| `GET /bank/orders` | `bank:view` |
| `POST /bank/orders`, `POST /bank/orders/{id}/send`, `DELETE /bank/orders/{id}` | `bank:pay` |
| `GET /bank/status` | `bank:view` |
| `POST`, `DELETE /bank/consent` | `bank:connect` |

## Phases

Each phase can be released alone, with Go tests, page tests, Bulgarian texts and documentation. Phases 1 and 2 do not need
the bank's API, so they can start while phase 0 waits for answers.

### 0. Access and facts
- Send the questions below to UBB, and get the description of the endpoints
- Order the QWAC certificate, after asking the bank which issuers it accepts
- Apply with the request form. It needs an agreement for UBB Online that includes the accounts
- Make the first calls by hand: token, consent, one day of transactions
- **Done when:** real answers, with personal data removed, are saved as test data

### 1. Bank lines from files
- Data, permissions, MT940 import, and the pages Accounts and Transactions
- **Done when:** importing the same or an overlapping file twice adds nothing, and the balances agree

### 2. Matching
- Suggestions, automatic booking, splitting, undo, Stripe payouts, and export of open lines
- Automatic booking starts switched off. It is switched on after its suggestions were right for a month
- **Done when:** every line of a real month is explained, and no invoice was settled twice

### 3. Connection to UBB
- Token, consent with the signing link, sync, "Refresh now", and a status card in Settings
- Notices 30, 14, 7 and 1 days before the consent or the certificate ends, and when a sync has failed for a day
- **Done when:** a week of synced lines equals the bank's statement, with two copies of the service running

### 4. Paying bills
- One bill at a time first: choose, check, send, open the signing page, follow the state
- **Done when:** paid, rejected, unsigned and lost-answer orders each leave the bill in the right state, and one small real
  payment went through

### 5. Optional
- Bulk payments, taxes and other payments to the budget, refunds to clients, a cash forecast from due dates, a second bank

## Security
- Client ID, secret and certificate key live in the Kubernetes secret, never in the database, logs or browser
- Bank texts and IBANs are personal data: not in logs, and in the activity log only the last four digits
- The signing link is only opened if it points to a known address of the bank
- Production access is refused unless `ERP_APP_ENVIRONMENT` is `production`
- Every match, undo, order and consent goes to the activity log

## Testing
- Go: a fake bank for repeated and equal lines, several pages, used-up pages, an ended consent, a token that ends during a
  sync, a lost answer to a payment, and two copies syncing at once
- Real MT940 files with changed names, including Cyrillic text
- A test connection to UBB before production, which the bank recommends

## Questions for UBB
1. Where is the description of the endpoints, fields, states and errors for this service? Is it the same as for PSD2?
2. Which issuers of QWAC certificates do you accept? Must the certificate also be used for the connection itself (mutual
   TLS)? How do we test the connection, as the technical document recommends?
3. What do activation, months and payments cost?
4. Does every transaction have a reference that never changes? Are pending ones included?
5. Are the 15 pages per day and account a limit on what we fetch in a day, or on the size of one day's list? Do repeated
   requests and partly filled pages count?
6. How far back can transactions be read?
7. Is there a return address after signing, or do we have to ask for the state?
8. Can we send our own reference with a payment, and find the payment by it?
9. Is there a list of allowed IP addresses?

## Decisions
1. **Which company and accounts?** Does another system, such as IMS Accounting, need the same accounts? With one consent
   per client, only one system can hold the connection. Proposal: the ERP holds it.
2. **Start with MT940 files?** Proposal: yes. The work is needed anyway and does not wait for the bank.
3. **When is a bill paid?** Proposal: at `ACSC`. The bank line is linked later and confirms it.
4. **Who may prepare payments?** Proposal: someone other than the person who approved the bill, with a switch for small
   companies.
