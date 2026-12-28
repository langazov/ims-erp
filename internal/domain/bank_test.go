package domain

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestCheckBankBalance(t *testing.T) {
	statement := func(from, to int, opening, closing int64) BankStatement {
		day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
		return BankStatement{From: day(from), To: day(to), Opening: decimal.NewFromInt(opening), Closing: decimal.NewFromInt(closing)}
	}
	first, second, third := statement(1, 2, 100, 150), statement(2, 3, 150, 130), statement(3, 4, 130, 200)
	for name, test := range map[string]struct {
		statements    []BankStatement
		sum           int64
		last, missing int64
	}{
		"none":                    {nil, 0, 0, 0},
		"complete, in any order":  {[]BankStatement{third, first, second}, 100, 200, 0},
		"one is missing":          {[]BankStatement{first, third}, 120, 200, -20},
		"overlapping":             {[]BankStatement{first, statement(1, 3, 100, 130)}, 30, 130, 0},
		"two parts of one day":    {[]BankStatement{statement(1, 1, 120, 90), statement(1, 1, 100, 120)}, -10, 90, 0},
		"first part of a day too": {[]BankStatement{statement(1, 2, 100, 170), statement(1, 2, 100, 150)}, 70, 170, 0},
	} {
		last, _, missing := CheckBankBalance(test.statements, decimal.NewFromInt(test.sum))
		assert.EqualValues(t, []int64{test.last, test.missing}, []int64{last.IntPart(), missing.IntPart()}, name)
	}
}
