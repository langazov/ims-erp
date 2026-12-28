package api

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/bank"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const maxBankLines = 50_000 // in one file

// RegisterBank adds the endpoints for bank accounts.
func (a *API) RegisterBank(rt *httpapi.Router) {
	path := base + "/bank"
	rt.Handle("GET "+path+"/accounts", auth.BankView, a.listBankAccounts)
	rt.Handle("PATCH "+path+"/accounts/{id}", auth.BankMatch, a.updateBankAccount)
	rt.Handle("GET "+path+"/lines", auth.BankView, a.listBankLines)
	rt.Handle("GET "+path+"/lines/{id}/suggestions", auth.BankMatch, a.bankSuggestions)
	rt.Handle("POST "+path+"/lines/{id}/matches", auth.BankMatch, a.createBankMatch)
	rt.Handle("DELETE "+path+"/lines/{id}/matches/{matchId}", auth.BankMatch, a.deleteBankMatch)
	rt.Handle("POST "+path+"/import", auth.BankMatch, a.importBankFile)
}

type bankAccountView struct {
	domain.BankAccount
	Balance   decimal.Decimal `json:"balance"`
	BalanceOn time.Time       `json:"balanceOn"`
	Missing   decimal.Decimal `json:"missing"` // sum of the transactions that were not imported
	Lines     int64           `json:"lines"`
	OpenLines int64           `json:"openLines"` // not matched, or only in part
}

// updateBankAccount switches automatic matching. It only affects later imports, so that
// switching it on does not book the whole past at once.
func (a *API) updateBankAccount(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		AutoMatch *bool `json:"autoMatch"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.AutoMatch == nil {
		return a.bankAccounts.Get(r.Context(), r.TenantID(), id)
	}
	if *in.AutoMatch {
		if err := mayMatch(r, domain.BankMatchInvoice); err != nil {
			return nil, err
		}
	}
	if _, err := a.bankAccounts.Get(r.Context(), r.TenantID(), id); err != nil {
		return nil, err
	}
	account, err := a.bankAccounts.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": id}, bson.M{"$set": bson.M{"autoMatch": *in.AutoMatch}})
	if err != nil {
		return nil, err
	}
	action := map[bool]string{true: "auto_match_on", false: "auto_match_off"}[account.AutoMatch]
	a.record(r, "bank", action, account.ID, shortIBAN(account.IBAN))
	return account, nil
}

func (a *API) listBankAccounts(r *httpapi.Request) (interface{}, error) {
	ctx, tenantID := r.Context(), r.TenantID()
	accounts, err := a.bankAccounts.Find(ctx, tenantID, bson.M{})
	if err != nil {
		return nil, err
	}
	statements, err := a.statements.Find(ctx, tenantID, bson.M{})
	if err != nil {
		return nil, err
	}
	var sums []struct {
		AccountID uuid.UUID       `bson:"_id"`
		Sum       decimal.Decimal `bson:"sum"`
		Count     int64           `bson:"count"`
		Done      int64           `bson:"done"`
	}
	if err := a.bankLines.Aggregate(ctx, tenantID, []bson.M{{"$group": bson.M{"_id": "$accountId", "sum": bson.M{"$sum": "$amount"}, "count": bson.M{"$sum": 1},
		"done": bson.M{"$sum": bson.M{"$cond": bson.A{"$done", 1, 0}}}}}}, &sums); err != nil {
		return nil, err
	}
	return mapSlice(accounts, func(account domain.BankAccount) bankAccountView {
		view := bankAccountView{BankAccount: account}
		sum := decimal.Zero
		for _, row := range sums {
			if row.AccountID == account.ID {
				sum, view.Lines, view.OpenLines = row.Sum, row.Count, row.Count-row.Done
			}
		}
		own := slices.DeleteFunc(slices.Clone(statements), func(s domain.BankStatement) bool { return s.AccountID != account.ID })
		view.Balance, view.BalanceOn, view.Missing = domain.CheckBankBalance(own, sum)
		return view
	}), nil
}

func (a *API) listBankLines(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "name", "text", "reference", "iban")
	if account := r.Query("accountId"); account != "" {
		filter["accountId"] = account
	}
	switch direction := r.Query("direction"); direction {
	case "":
	case "in":
		filter["amount"] = bson.M{"$gt": decimal.Zero}
	case "out":
		filter["amount"] = bson.M{"$lt": decimal.Zero}
	default:
		return nil, apperr.InvalidArgument("direction is not valid")
	}
	switch state := r.Query("state"); state {
	case "":
	case "open":
		filter["done"] = bson.M{"$ne": true}
	case "done":
		filter["done"] = true
	default:
		return nil, apperr.InvalidArgument("state is not valid")
	}
	if err := dateRange(r, filter, "bookedOn"); err != nil {
		return nil, err
	}
	options := r.ListOptions(map[string]string{"bookedOn": "bookedOn", "amount": "amount"})
	options.SortBy = cmp.Or(options.SortBy, "bookedOn")
	page, err := a.bankLines.List(r.Context(), r.TenantID(), filter, options)
	if err != nil {
		return nil, err
	}
	return convertPage(page, newBankLineView), nil
}

type bankImport struct {
	Added int `json:"added"`
	Known int `json:"known"` // were there already
}

// importBankFile stores the transactions of a statement file. Those that are known are
// left alone, so files may overlap and can be imported again.
func (a *API) importBankFile(r *httpapi.Request) (interface{}, error) {
	data, err := readUpload(r)
	if err != nil {
		return nil, err
	}
	statements, err := bank.ReadMT940(data)
	if err != nil {
		return nil, err
	}
	count := 0
	for _, s := range statements {
		count += len(s.Entries)
	}
	if count > maxBankLines {
		return nil, apperr.InvalidArgument("the file has more than %d transactions, export a shorter period", maxBankLines)
	}

	// Look at everything first, so that nothing is stored if a question is open
	var parts []*accountImport
	var warnings []string
	for _, group := range byAccount(statements) {
		part, err := a.prepareBankImport(r.Context(), r.Tenant, group)
		if err != nil {
			return nil, err
		}
		parts, warnings = append(parts, part), append(warnings, part.warnings...)
	}
	if len(warnings) > 0 && r.FormValue("confirm") != "true" {
		return nil, apperr.Conflict("check and confirm the warnings first: %s", strings.Join(warnings, "\n"))
	}
	result := bankImport{}
	for _, part := range parts {
		added, err := a.saveBankImport(r.Context(), part)
		if err != nil {
			return nil, err
		}
		result.Added += added
		result.Known += part.total - added
		a.record(r, "bank", "imported", part.account.ID, shortIBAN(part.account.IBAN), fmt.Sprintf("%d transactions", added))
	}
	return result, nil
}

// shortIBAN is for places that more people can see than the account.
func shortIBAN(iban string) string { return "…" + iban[max(0, len(iban)-4):] }

func byAccount(statements []bank.Statement) [][]bank.Statement {
	var groups [][]bank.Statement
	for _, s := range statements {
		i := slices.IndexFunc(groups, func(g []bank.Statement) bool { return g[0].IBAN == s.IBAN && g[0].Currency == s.Currency })
		if i < 0 {
			groups = append(groups, []bank.Statement{s})
		} else {
			groups[i] = append(groups[i], s)
		}
	}
	return groups
}

// accountImport is what a file brings for one account.
type accountImport struct {
	account    *domain.BankAccount
	isNew      bool
	statements []bank.Statement
	lines      []domain.BankLine // not known yet
	total      int
	warnings   []string
}

func (a *API) prepareBankImport(ctx context.Context, tenant uuid.UUID, statements []bank.Statement) (*accountImport, error) {
	first := statements[0]
	part := &accountImport{statements: statements}
	account, err := a.bankAccounts.FindOne(ctx, tenant.String(), bson.M{"iban": first.IBAN, "currency": first.Currency})
	if apperr.Is(err, apperr.CodeNotFound) {
		account = &domain.BankAccount{ID: uuid.New(), TenantID: tenant, IBAN: first.IBAN, Currency: first.Currency, CreatedAt: now()}
		part.isNew = true
		part.warnings = append(part.warnings, fmt.Sprintf("%s in %s is a new account. Make sure that it belongs to your company.", first.IBAN, first.Currency))
	} else if err != nil {
		return nil, err
	}
	part.account = account

	lines := bankLines(tenant, account, statements)
	part.total = len(lines)
	if len(lines) == 0 {
		return part, nil
	}
	from, to := lines[0].BookedOn, lines[0].BookedOn
	inFile := map[string]bool{}
	for _, line := range lines {
		inFile[line.Key] = true
		if line.BookedOn.Before(from) {
			from = line.BookedOn
		}
		if line.BookedOn.After(to) {
			to = line.BookedOn
		}
	}
	known, err := a.bankLines.Find(ctx, tenant.String(), bson.M{"accountId": account.ID, "bookedOn": bson.M{"$gte": from, "$lte": to}})
	if err != nil {
		return nil, err
	}
	// The bank can describe one transaction in two ways, depending on the settings of the
	// export. It would then be stored twice, so ask about those that look alike.
	stored, others := map[string]bool{}, map[string]int{}
	likeness := func(l domain.BankLine) string { return l.BookedOn.Format(time.DateOnly) + l.Amount.String() }
	for _, line := range known {
		stored[line.Key] = true
		if !inFile[line.Key] {
			others[likeness(line)]++
		}
	}
	alike := 0
	for _, line := range lines {
		if stored[line.Key] {
			continue
		}
		part.lines = append(part.lines, line)
		if others[likeness(line)] > 0 {
			others[likeness(line)]--
			alike++
		}
	}
	if alike > 0 {
		part.warnings = append(part.warnings, fmt.Sprintf("%d transactions have the same day and amount as known ones, but another text. If the file was exported with other settings, they would be there twice.", alike))
	}
	return part, nil
}

// bankLines converts the entries of a file. Equal ones are counted within a statement;
// a statement that is in the file twice does not double its transactions.
func bankLines(tenant uuid.UUID, account *domain.BankAccount, statements []bank.Statement) []domain.BankLine {
	lines, seen := []domain.BankLine{}, map[string]bool{}
	for _, s := range statements {
		position := map[string]int{}
		for _, e := range s.Entries {
			same := e.BookedOn.Format(time.DateOnly) + e.Raw
			position[same]++
			key := domain.BankLineKey(e.BookedOn, e.Raw, position[same])
			if seen[key] {
				continue
			}
			seen[key] = true
			lines = append(lines, domain.BankLine{ID: uuid.Must(uuid.NewV7()), // rises, which keeps the order of the bank
				TenantID: tenant, AccountID: account.ID, Key: key, BookedOn: e.BookedOn, ValueOn: e.ValueOn, Amount: e.Amount, Currency: s.Currency,
				Code: e.Code, Reference: e.Reference, Name: e.Name, IBAN: e.IBAN, BIC: e.BIC, Text: e.Text, Raw: e.Raw,
				Matches: []domain.BankMatch{}, AutoMatch: account.AutoMatch, CreatedAt: now()})
		}
	}
	return lines
}

// saveBankImport can be repeated if it stops halfway.
func (a *API) saveBankImport(ctx context.Context, part *accountImport) (int, error) {
	tenantID := part.account.TenantID.String()
	if part.isNew {
		if err := a.bankAccounts.Insert(ctx, part.account); apperr.Is(err, apperr.CodeAlreadyExists) {
			return 0, apperr.Conflict("this account is just being imported by someone else, try again")
		} else if err != nil {
			return 0, err
		}
	}
	added, err := a.bankLines.InsertNew(ctx, part.lines)
	if err != nil {
		return 0, err
	}
	for _, s := range part.statements {
		_, err := a.statements.Save(ctx, tenantID,
			bson.M{"accountId": part.account.ID, "number": s.Number, "from": s.From, "to": s.To, "opening": s.Opening, "closing": s.Closing},
			bson.M{"updatedAt": now()}, bson.M{"_id": uuid.New(), "createdAt": now()})
		if err != nil {
			return 0, err
		}
	}
	return added, nil
}
