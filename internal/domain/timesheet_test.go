package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTimeInvoiceLines(t *testing.T) {
	web, app := uuid.New(), uuid.New()
	developer, lead := uuid.New(), uuid.New()
	ann, bob := uuid.New(), uuid.New()
	names := TimeNames{
		Projects:  map[uuid.UUID]string{web: "Web", app: "App"},
		Positions: map[uuid.UUID]string{developer: "Developer", lead: "Lead"},
		Users:     map[uuid.UUID]string{ann: "Ann", bob: "Bob"},
	}
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }
	entry := func(project, user, position uuid.UUID, d, minutes int, rate int64, text string) TimeEntry {
		return TimeEntry{ID: uuid.New(), ProjectID: project, UserID: user, PositionID: position, Date: day(d), Minutes: minutes, Rate: decimal.NewFromInt(rate), Description: text}
	}
	entries := []TimeEntry{
		entry(web, ann, developer, 5, 50, 60, "Search"),
		entry(web, ann, developer, 2, 50, 60, "Login"),
		entry(web, bob, developer, 3, 60, 60, ""),
		entry(web, ann, lead, 3, 30, 90, "Planning"),
		entry(web, bob, developer, 4, 60, 70, "After the raise"),
		entry(app, ann, developer, 1, 1, 60, "Call"),
	}
	type line struct{ description, hours, rate string }
	tests := []struct {
		groupBy TimeGrouping
		want    []line
	}{
		{GroupByPosition, []line{
			{"App: Developer, 2026-03-01", "0.02", "60"},
			{"Web: Developer, 2026-03-02 – 2026-03-05", "2.67", "60"},
			{"Web: Developer, 2026-03-04", "1", "70"},
			{"Web: Lead, 2026-03-03", "0.5", "90"},
		}},
		{GroupByPerson, []line{
			{"App: Developer, Ann, 2026-03-01", "0.02", "60"},
			{"Web: Developer, Ann, 2026-03-02 – 2026-03-05", "1.67", "60"},
			{"Web: Developer, Bob, 2026-03-03", "1", "60"},
			{"Web: Developer, Bob, 2026-03-04", "1", "70"},
			{"Web: Lead, Ann, 2026-03-03", "0.5", "90"},
		}},
		{GroupByEntry, []line{
			{"App: Developer, Ann, 2026-03-01, Call", "0.02", "60"},
			{"Web: Developer, Ann, 2026-03-02, Login", "0.83", "60"},
			{"Web: Developer, Bob, 2026-03-03", "1", "60"},
			{"Web: Lead, Ann, 2026-03-03, Planning", "0.5", "90"},
			{"Web: Developer, Bob, 2026-03-04, After the raise", "1", "70"},
			{"Web: Developer, Ann, 2026-03-05, Search", "0.83", "60"},
		}},
	}
	for _, tt := range tests {
		t.Run(string(tt.groupBy), func(t *testing.T) {
			require.True(t, tt.groupBy.IsValid())
			var got []line
			for i, l := range TimeInvoiceLines(entries, tt.groupBy, names, decimal.NewFromInt(20)) {
				got = append(got, line{l.Description, l.Quantity.String(), l.UnitPrice.String()})
				assert.Equal(t, i+1, l.SortOrder)
				assert.Equal(t, HourUnitCode, l.UnitCode)
				assert.Equal(t, VATStandard, l.VATCategory)
			}
			assert.Equal(t, tt.want, got)
		})
	}
	assert.False(t, TimeGrouping("week").IsValid())
	assert.Empty(t, TimeInvoiceLines(nil, GroupByPosition, names, decimal.Zero))
	assert.Empty(t, TimeInvoiceLines(entries[:1], GroupByPosition, names, decimal.Zero)[0].VATCategory, "chosen on the invoice")
}

func TestProject_Member(t *testing.T) {
	user, developer, lead := uuid.New(), uuid.New(), uuid.New()
	project := Project{Members: []ProjectMember{{user, developer, decimal.NewFromInt(50)}, {user, lead, decimal.NewFromInt(80)}}}
	member, ok := project.Member(user, lead)
	assert.True(t, ok)
	assert.Equal(t, "80", member.Rate.String())
	_, ok = project.Member(uuid.New(), lead)
	assert.False(t, ok)
	assert.True(t, project.HasUser(user))
	assert.False(t, project.HasUser(developer))
}

func TestTimer_Minutes(t *testing.T) {
	start := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	timer := Timer{StartedAt: start}
	assert.Equal(t, 1, timer.Minutes(start.Add(5*time.Second)))
	assert.Equal(t, 1, timer.Minutes(start.Add(-time.Hour)))
	assert.Equal(t, 90, timer.Minutes(start.Add(90*time.Minute+59*time.Second)))
}

func TestTimeEntry_Editable(t *testing.T) {
	for status, want := range map[TimeStatus]bool{TimeStatusDraft: true, TimeStatusRejected: true, TimeStatusSubmitted: false, TimeStatusApproved: false} {
		assert.Equal(t, want, (&TimeEntry{Status: status}).Editable(), status)
	}
}
