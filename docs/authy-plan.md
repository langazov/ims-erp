# Plan: IMS Authy sign-in, groups and scopes

Status (2026-12-27): phases 1 to 3 and the report for phase 4 are implemented, and tested with a local IMS Authy as a person
of each group. Not done: phase 4, the switch, and phase 5, limits on records. Nothing was changed on the live IMS Authy
server. How to set it up is in `DEVELOPMENT.md`; phase 2 is in the `ims_authy` repository, branch `feat/group-scopes`.

## Goal

People sign in to the ERP with their IMS Authy account. An administrator puts them in groups in IMS Authy, and the groups
decide which ERP modules they see and what they may do there.

- **Scope = one permission**, for example `erp:invoice:read`
- **Group = one role**, for example "ERP Accountant", which carries scopes
- **The ERP checks scopes only.** Group names are shown to people, never used for a decision, so renaming a group is harmless

## What exists

**ERP.** Every route already names the permission it needs (`internal/httpapi`): 13 modules with `read`, `write` and
`delete`. A user has one role: `admin`, `manager`, `user`, `viewer` or a custom one. The ERP signs its own tokens.

**IMS Authy.** OpenID Connect with code + PKCE, separate tenants, custom scopes, groups, 2FA, passkeys, a sign-in log and
the `authyctl` tool. Go example: `ims_authy/examples/go`.

Problems found while reading both:

| # | Where | Problem | Effect |
|---|-------|---------|--------|
| 1 | Authy | Tokens carry the scopes stored on the user. The scopes of the user's groups are not used | Putting someone in a group gives them nothing |
| 2 | Authy | Membership is stored twice, on the user and on the group. On the live server "Administrators" lists 0 members, although at least one user has that group | It is unclear who is in a group |
| 3 | Authy | A refresh can only remove scopes, never add them | A new right appears only after signing out and in |
| 4 | ERP | `delete` also means refund, approve, pay and manage; `write` also means issue an invoice and approve a stock correction | Whoever enters a stock correction can approve it; whoever approves a bill can mark it paid |
| 5 | ERP | The menu shows every module to everyone, and most pages do not check permissions | People open pages that only show an error |
| 6 | ERP | The browser keeps the permissions it got at sign-in | Changed rights are not reflected on screen |
| 7 | ERP | One refresh token per user | Signing in on a second device ends the session on the first |

## Design

```
Browser ── /auth/authy/login ──► ERP auth-service ──► IMS Authy (password, passkey, 2FA)
   ▲                                   │  ◄── code ──────┘
   │                                   ├── checks the ID token, reads the granted scopes
   └──── ERP token (permissions) ◄─────┘   erp:invoice:read → invoice:read
```

- **The ERP keeps issuing its own short tokens.** auth-service exchanges Authy's code and turns the scopes into ERP
  permissions. The gateway and the other services stay unchanged, and Authy's tokens never reach the browser.
- **Client:** confidential, code + PKCE, with `state` and `nonce`. Libraries: `coreos/go-oidc` and `x/oauth2`.
- **Refresh:** each ERP refresh also refreshes at Authy, which checks the account, groups and scopes again. The ERP token
  lasts 15 minutes, so that is the longest a removed right or disabled account keeps working. `auth-service.yaml` says one
  hour today and must be aligned.
- **Refresh tokens:** Authy accepts each one once and ends all of the user's ERP sessions if one is used twice. The ERP
  therefore keeps it encrypted in Redis, per session, behind a lock.
- **If Authy is down:** current tokens work until they expire, then refreshing answers 503 and the user stays on the page.
- **Company:** one ERP tenant belongs to one Authy tenant (issuer). An unknown issuer is refused.
- **Three modes:** `local` (as today, default), `both` (for the switch) and `authy`. In `authy` mode one local emergency
  administrator remains, off the normal sign-in page and recorded in the activity log.

### Users

- The ERP keeps its own user record, because invoices, time entries and the activity log refer to it. New fields:
  `authyIssuer` and `authySubject`, unique together.
- First sign-in links to an existing ERP user with the same email only if Authy has verified that email. Otherwise an
  administrator links them. If there is no such user, one is created.
- Someone without any ERP scope gets a clear "no access to the ERP" page, and no account is created.
- For Authy users, name, email, password and role are read-only in the ERP. The Users page shows their groups and links to
  Authy. Custom ERP roles remain for local users only.

### Scopes

`erp:<module>:<action>`. The prefix keeps them apart from Authy's own scopes, such as `write:users`.

The permissions in use today become scopes, plus these, which are split off:

| New permission | Until now part of | Allows |
|----------------|-------------------|--------|
| `invoice:issue` | `invoice:write` | Issue and send, after which an invoice is final |
| `invoice:credit` | `invoice:write` | Credit notes |
| `payment:refund` | `payment:delete` | Refunds |
| `payment:stripe` | `payment:delete` | Stripe events and synchronisation |
| `purchase:approve` | `purchase:delete` | Approve or reject bills, change a supplier's bank details |
| `purchase:pay` | `purchase:delete` | Mark bills as paid |
| `time:approve` | `time:delete` | See and approve everyone's time |
| `time:manage` | `time:delete` | Projects, positions, rates and billing |
| `inventory:approve` | `inventory:write` | Approve stock corrections |
| `client:credit` | `client:write` | Change credit limits |
| `product:cost` | `product:read` | See cost prices and margins |

`erp:admin` means everything, including permissions added later.

A new permission does not follow silently from an old one, or the split would be useless. Instead the built-in roles get
the new permissions, and a migration adds them to existing custom roles, so nobody loses access.

### Groups

| Group | View | Work with | Also |
|-------|------|-----------|------|
| ERP Administrators | all | all | `erp:admin` |
| ERP Managers | all | all business modules | all approvals, refunds, cost prices |
| ERP Accountants | clients, orders, projects, reports | invoices, payments, bills, documents | issue, credit, refund, pay bills |
| ERP Purchasing | products, stock | bills, suppliers, documents | cost prices |
| ERP Sales | products, stock, invoices | clients, orders, documents, draft invoices | – |
| ERP Warehouse | products, orders | stock, warehouses | – |
| ERP Project Managers | clients, orders, invoices | projects, time | approve time |
| ERP Employees | projects | own time | – |
| ERP Auditors | everything | – | – |

Nobody except managers and administrators can both approve and pay a bill. Someone may be in several groups and gets the
sum. Other combinations are new groups in Authy, without programming.

## Phases

Phase 1 is useful alone. Phase 2 does not depend on it, and phase 3 needs both.

### 1. Finer permissions in the ERP
- Split the permissions as above, with the migration of roles; hide cost prices in the API itself, not only on the page
- One map from page to permission: the menu, quick create, search and the address bar all use it. Buttons follow the same check
- The browser reads its permissions again after each refresh; one refresh token per session
- **Done when:** a test signs in with each role and calls every route, and gets exactly the expected answers; no visible
  page or button ends in "no permission"

### 2. Groups give rights (`ims_authy` repository)
- One source of membership, already planned in `ims_authy/docs/SCIM_PLAN.md` §9, including the merge of both copies
- Rights = the user's own scopes + the scopes of their groups, used everywhere a token is issued, refreshed or checked
- Remember the requested scopes with the session, so a refresh can also add a right
- **Risk:** this affects every application that uses Authy. Someone listed in "Administrators" but without admin scopes
  would become an administrator. First a read-only report shows who would gain what; you approve it before the switch
- **Done when:** adding someone to a group gives them its rights at the next refresh, and removing them takes the rights away

### 3. Sign-in through IMS Authy
- Endpoints `GET /auth/authy/login`, `GET /auth/authy/callback`, `POST /auth/authy/session` (swaps a one-time code for the
  ERP tokens, so no token appears in an address), and refresh and sign-out for Authy sessions
- "Sign in with IMS Authy" button, linking of users, read-only fields, Bulgarian texts
- `scripts/authy-setup.sh`: creates the scopes, groups and client with `authyctl`. It can be repeated, shows what it would
  change first, and never deletes. A test compares its list with the ERP's permissions
- **Done when:** a person in each group signs in to the local ERP and sees only their modules; a disabled account is out
  within 15 minutes

### 4. Switch over
- Mode `both`. A report lists ERP users without an Authy account and their current role, with a suggested group
- Move people group by group, then mode `authy`. The way back is setting the mode to `both`; local passwords are kept until
  you decide to delete them
- **Done when:** everyone has signed in through Authy, and the emergency administrator has been tried once

### 5. Optional: limits on records
Scopes decide *what* someone may do, not *on which records*. If needed: only certain warehouses, only own clients and
orders. This is stored in the ERP and checked in its queries; as scopes it would need one per warehouse. Time tracking
already limits employees to their own entries.

## Security
- Checked on every sign-in: signature (ES256), issuer, audience, expiry, `nonce`, `state`, and that the browser which
  started is the one that returns
- The client secret is kept in the existing Kubernetes secret. The ERP never requests Authy's own `admin` scopes, so an ERP
  administrator is not an Authy administrator
- Unknown `erp:` scopes are ignored. No scopes means no access
- Sign-ins, first links and changed permissions go to the ERP activity log

## Testing
- Go: a fake Authy for wrong signatures, issuers and nonces, reused codes, two refreshes at once, a lost answer, an outage,
  removed groups and disabled accounts
- Browser: the existing page tests, run once per group
- A local Authy with its own database. The live server is used only for the last check, in a tenant you choose

## Limits
- One account, but not yet single sign-on: Authy asks for the password or passkey at each application. Signing out of the
  ERP does not sign you out elsewhere. Both would need work in Authy
- Authy does not tell the ERP whether 2FA was used. It can be required for a whole Authy tenant
- If Authy's answer to a refresh is lost, that user has to sign in again

## Decisions
1. **May Authy itself be changed (phase 2)?** Proposal: yes. Without it, a script would have to copy group scopes to every
   user after each change, and a forgotten run leaves removed rights in place.
2. **Which Authy tenant do the ERP users belong to?** Proposal: "Internet Market Solutions" for your own company, and a
   separate tenant for each other company.
3. **Do local passwords disappear?** Proposal: yes after the switch, except for the emergency administrator.
4. **Are the groups above right for your company?** They are easy to change later; the split permissions are not.
