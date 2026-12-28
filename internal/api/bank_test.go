package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type entry struct {
	day    int // of March 2026
	amount int
	text   string
}

// statement writes an MT940 file for the days after one until another.
func statement(iban string, from, to, opening int, entries ...entry) string {
	var b strings.Builder
	balance := func(tag string, day, amount int) {
		sign := "C"
		if amount < 0 {
			sign, amount = "D", -amount
		}
		fmt.Fprintf(&b, ":%s:%s2603%02dEUR%d,00\n", tag, sign, day, amount)
	}
	fmt.Fprintf(&b, ":20:X\n:25:%s\n:28C:%d/1\n", iban, to)
	balance("60F", from, opening)
	for _, e := range entries {
		sign, amount := "C", e.amount
		if amount < 0 {
			sign, amount = "D", -amount
		}
		fmt.Fprintf(&b, ":61:2603%02d03%02d%s%d,00NMSCNONREF//REF\n:86:244+00FT1+10+20%s+21+22+23+24+25+26+27+30+31%s+32Acme+33+40+50+60\n", e.day, e.day, sign, amount, e.text, otherIBAN)
		opening += e.amount
	}
	balance("62F", to, opening)
	return b.String()
}

func (c *caller) importStatement(file string, confirm bool) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	require.NoError(c.t, form.WriteField("confirm", fmt.Sprint(confirm)))
	part, err := form.CreateFormFile("file", "statement.sta")
	require.NoError(c.t, err)
	_, _ = part.Write([]byte(file))
	require.NoError(c.t, form.Close())
	request := httptest.NewRequest("POST", "/api/v1/bank/import", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+c.token)
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	return recorder
}

// imports expects a file to be accepted and returns how many transactions were new and known.
func (c *caller) imports(file string, confirm bool) [2]int {
	c.t.Helper()
	recorder := c.importStatement(file, confirm)
	require.Equal(c.t, 200, recorder.Code, recorder.Body)
	var result struct{ Added, Known int }
	require.NoError(c.t, json.Unmarshal(recorder.Body.Bytes(), &result))
	return [2]int{result.Added, result.Known}
}

func (c *caller) bankAccounts() []object {
	c.t.Helper()
	var list []object
	response := c.send("GET", "/bank/accounts", nil)
	require.Equal(c.t, 200, response.Code, response.Body)
	require.NoError(c.t, json.Unmarshal(response.Body.Bytes(), &list))
	return list
}

func TestBankImport(t *testing.T) {
	s := newSystem(t)
	c := s.admin()
	assert.Empty(t, c.bankAccounts())
	first := []entry{{1, 100, "INV-1"}, {2, 50, "same"}, {2, 50, "same"}, {2, -30, "rent"}}
	file := statement(firstIBAN, 0+1, 2, 1000, first...)

	refused := c.importStatement(file, false)
	assert.Equal(t, 409, refused.Code)
	assert.Contains(t, refused.Body.String(), "new account")
	assert.Empty(t, c.bankAccounts(), "nothing is stored before it is confirmed")
	assert.Equal(t, [2]int{4, 0}, c.imports(file, true), "equal transactions of a day are all real")
	assert.Equal(t, [2]int{0, 4}, c.imports(file, false), "again")

	overlap := statement(firstIBAN, 2, 4, 1100, first[1], first[2], first[3], entry{4, 7, "new"})
	assert.Equal(t, [2]int{1, 3}, c.imports(overlap, false))
	accounts := c.bankAccounts()
	require.Len(t, accounts, 1)
	assert.EqualValues(t, []interface{}{1177.0, 0.0, 5.0, "EUR"}, []interface{}{accounts[0]["balance"], accounts[0]["missing"], accounts[0]["lines"], accounts[0]["currency"]})
	assert.Contains(t, accounts[0]["balanceOn"], "2026-03-04")

	// One statement was left out
	assert.Equal(t, [2]int{1, 0}, c.imports(statement(firstIBAN, 6, 7, 1200, entry{7, 1, "later"}), false))
	assert.EqualValues(t, 23, c.bankAccounts()[0]["missing"])
	assert.Equal(t, [2]int{1, 0}, c.imports(statement(firstIBAN, 4, 6, 1177, entry{5, 23, "found"}), false))
	assert.EqualValues(t, 0, c.bankAccounts()[0]["missing"])

	lines := c.list("/bank/lines")
	require.Len(t, lines, 7)
	assert.Equal(t, "later", lines[0].(object)["text"], "newest first")
	assert.NotContains(t, lines[0], "raw")
	assert.Len(t, c.list("/bank/lines?direction=out"), 1)
	assert.Len(t, c.list("/bank/lines?direction=in&dateFrom=2026-03-02&dateTo=2026-03-04"), 3)
	assert.Len(t, c.list("/bank/lines?search=inv-1&accountId="+accounts[0]["id"].(string)), 1)
	assert.Empty(t, c.list("/bank/lines?accountId="+uuid.NewString()))
	assert.Equal(t, 400, c.send("GET", "/bank/lines?direction=up", nil).Code)

	other := s.as(uuid.New(), "admin", "*")
	assert.Empty(t, other.list("/bank/lines"), "another tenant")
	assert.Empty(t, other.bankAccounts())
	assert.NotContains(t, c.send("GET", "/activity", nil).Body.String(), firstIBAN, "only its end is shown to everyone")
}

func TestBankImportAsksAboutTheSameInOtherWords(t *testing.T) {
	c := newSystem(t).admin()
	c.imports(statement(firstIBAN, 1, 2, 0, entry{2, 10, "one text"}, entry{2, 20, "x"}), true)
	changed := statement(firstIBAN, 1, 2, 0, entry{2, 10, "another text"}, entry{2, 20, "x"})
	response := c.importStatement(changed, false)
	assert.Equal(t, 409, response.Code)
	assert.Contains(t, response.Body.String(), "1 transactions have the same day and amount")
	assert.Len(t, c.list("/bank/lines"), 2)
	assert.Equal(t, [2]int{1, 1}, c.imports(changed, true))
	assert.EqualValues(t, -10, c.bankAccounts()[0]["missing"], "the balance shows that it was a mistake")
}

func TestBankImportRefusesDamagedFiles(t *testing.T) {
	c := newSystem(t).admin()
	good := statement(firstIBAN, 1, 2, 0, entry{2, 10, "a"})
	for _, file := range []string{"", "hello", strings.Replace(good, "EUR10,00", "EUR11,00", 1), good + strings.Replace(good, ":62F:", ":62X:", 1)} {
		assert.Equal(t, 400, c.importStatement(file, true).Code)
	}
	assert.Empty(t, c.bankAccounts())
}

func TestBankImportTwiceAtOnce(t *testing.T) {
	c := newSystem(t).admin()
	c.imports(statement(firstIBAN, 1, 1, 0), true)
	var entries []entry
	for i := range 300 {
		entries = append(entries, entry{2, i + 1, "x"})
	}
	file := statement(firstIBAN, 1, 2, 0, entries...)
	var wait sync.WaitGroup
	var mu sync.Mutex
	added := 0
	for range 4 {
		wait.Go(func() {
			response := c.importStatement(file, false)
			var result struct{ Added int }
			_ = json.Unmarshal(response.Body.Bytes(), &result)
			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, 200, response.Code)
			added += result.Added
		})
	}
	wait.Wait()
	assert.Equal(t, 300, added)
	account := c.bankAccounts()[0]
	assert.EqualValues(t, []interface{}{300.0, 0.0}, []interface{}{account["lines"], account["missing"]})
}

func TestBalancesAreNotForEveryone(t *testing.T) {
	s := newSystem(t)
	assert.Equal(t, 403, s.as(s.tenant, "viewer", "*:read").send("GET", "/bank/accounts", nil).Code)
	reader := s.as(s.tenant, "reader", "bank:view")
	assert.Equal(t, 200, reader.send("GET", "/bank/accounts", nil).Code)
	assert.Equal(t, 403, reader.importStatement(statement(firstIBAN, 1, 1, 0), true).Code)
}
