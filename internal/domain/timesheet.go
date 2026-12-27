package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	// MaxDayMinutes is how much time a person can enter for one day.
	MaxDayMinutes = 24 * 60
	// HourUnitCode is the code of an hour on e-invoices (UN/ECE Recommendation 20).
	HourUnitCode = "HUR"
)

// Position is a job that is charged by the hour, e.g. "Senior Developer".
type Position struct {
	ID        uuid.UUID       `json:"id" bson:"_id"`
	TenantID  uuid.UUID       `json:"-" bson:"tenantId"`
	Name      string          `json:"name" bson:"name"`
	Key       string          `json:"-" bson:"key"`     // unique, the name in small letters
	Rate      decimal.Decimal `json:"rate" bson:"rate"` // suggested for new project members
	CreatedAt time.Time       `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt" bson:"updatedAt"`
	Version   int64           `json:"-" bson:"version"`
}

// ProjectStatus says whether time can be entered for a project.
type ProjectStatus string

const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusArchived ProjectStatus = "archived"
)

// ProjectBilling is what the client pays for.
type ProjectBilling string

const (
	BillingHourly ProjectBilling = "hourly" // approved time is invoiced
	BillingFixed  ProjectBilling = "fixed"  // an agreed price, usually an order; time only counts for statistics
)

// ProjectMember is a person in one position on a project. The same person can be on a
// project in several positions, each with its own rate.
type ProjectMember struct {
	UserID     uuid.UUID       `json:"userId" bson:"userId"`
	PositionID uuid.UUID       `json:"positionId" bson:"positionId"`
	Rate       decimal.Decimal `json:"rate" bson:"rate"` // per hour, in the currency of the project
}

// Project is work for a client on which people enter their time.
type Project struct {
	ID            uuid.UUID       `json:"id" bson:"_id"`
	TenantID      uuid.UUID       `json:"-" bson:"tenantId"`
	ClientID      uuid.UUID       `json:"clientId" bson:"clientId"`
	Name          string          `json:"name" bson:"name"`
	Description   string          `json:"description" bson:"description"`
	Status        ProjectStatus   `json:"status" bson:"status"`
	Billing       ProjectBilling  `json:"billing" bson:"billing"`
	Currency      string          `json:"currency" bson:"currency"`
	PurchaseOrder string          `json:"purchaseOrder" bson:"purchaseOrder"` // copied to its invoices
	Members       []ProjectMember `json:"members" bson:"members"`
	CreatedAt     time.Time       `json:"createdAt" bson:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt" bson:"updatedAt"`
	Version       int64           `json:"-" bson:"version"`
}

// Member returns a person's place on the project in one position.
func (p *Project) Member(userID, positionID uuid.UUID) (ProjectMember, bool) {
	i := slices.IndexFunc(p.Members, func(m ProjectMember) bool { return m.UserID == userID && m.PositionID == positionID })
	if i < 0 {
		return ProjectMember{}, false
	}
	return p.Members[i], true
}

// HasUser reports whether a person is on the project in any position.
func (p *Project) HasUser(userID uuid.UUID) bool {
	return slices.ContainsFunc(p.Members, func(m ProjectMember) bool { return m.UserID == userID })
}

// TimeStatus is the state of a time entry.
type TimeStatus string

// Time is entered as a draft, submitted by its owner, then approved or rejected.
const (
	TimeStatusDraft     TimeStatus = "draft"
	TimeStatusSubmitted TimeStatus = "submitted"
	TimeStatusApproved  TimeStatus = "approved"
	TimeStatusRejected  TimeStatus = "rejected"
)

// TimeEntry is the work of a person on one day.
type TimeEntry struct {
	ID           uuid.UUID       `bson:"_id"`
	TenantID     uuid.UUID       `bson:"tenantId"`
	ProjectID    uuid.UUID       `bson:"projectId"`
	UserID       uuid.UUID       `bson:"userId"`
	PositionID   uuid.UUID       `bson:"positionId"`
	Date         time.Time       `bson:"date"`
	Minutes      int             `bson:"minutes"`
	Description  string          `bson:"description"`
	Billable     bool            `bson:"billable"`
	Status       TimeStatus      `bson:"status"`
	RejectReason string          `bson:"rejectReason"`
	Rate         decimal.Decimal `bson:"rate"` // fixed on approval, like Currency
	Currency     string          `bson:"currency"`
	ApprovedBy   *uuid.UUID      `bson:"approvedBy"`
	ApprovedAt   *time.Time      `bson:"approvedAt"`
	InvoiceID    *uuid.UUID      `bson:"invoiceId"`
	InvoicedAt   *time.Time      `bson:"invoicedAt"`
	CreatedAt    time.Time       `bson:"createdAt"`
	UpdatedAt    time.Time       `bson:"updatedAt"`
	Version      int64           `bson:"version"`
}

// Editable reports whether the entry can be changed or deleted.
func (e *TimeEntry) Editable() bool {
	return e.Status == TimeStatusDraft || e.Status == TimeStatusRejected
}

// Timer is the running clock of a person, who can have only one.
type Timer struct {
	ID          uuid.UUID `bson:"_id"` // becomes the ID of the time entry, so stopping twice adds one
	TenantID    uuid.UUID `bson:"tenantId"`
	UserID      uuid.UUID `bson:"userId"`
	ProjectID   uuid.UUID `bson:"projectId"`
	PositionID  uuid.UUID `bson:"positionId"`
	Description string    `bson:"description"`
	Billable    bool      `bson:"billable"`
	StartedAt   time.Time `bson:"startedAt"`
}

// Minutes returns the time since the start in full minutes, and at least one.
func (t *Timer) Minutes(at time.Time) int { return max(int(at.Sub(t.StartedAt)/time.Minute), 1) }

// TimeValue is the price of some minutes at an hourly rate, not rounded.
func TimeValue(minutes int, rate decimal.Decimal) decimal.Decimal {
	return rate.Mul(decimal.NewFromInt(int64(minutes))).Div(decimal.NewFromInt(60))
}

// TimeGrouping is how time entries are put together on an invoice.
type TimeGrouping string

const (
	GroupByPosition TimeGrouping = "position" // one line per project, position and rate
	GroupByPerson   TimeGrouping = "person"   // the same for each person
	GroupByEntry    TimeGrouping = "entry"    // one line per time entry
)

// IsValid reports whether the grouping exists.
func (g TimeGrouping) IsValid() bool {
	return g == GroupByPosition || g == GroupByPerson || g == GroupByEntry
}

// TimeNames holds the names that appear on invoice lines.
type TimeNames struct {
	Projects, Positions, Users map[uuid.UUID]string
}

// TimeInvoiceLines turns time entries into invoice lines. The hours of each line are
// rounded to two decimals, because the client must be able to check hours x rate = total.
func TimeInvoiceLines(entries []TimeEntry, groupBy TimeGrouping, names TimeNames, taxRate decimal.Decimal) []InvoiceLine {
	type group struct {
		first       TimeEntry
		minutes     int
		from, to    time.Time
		description string
	}
	groups := map[string]*group{}
	for _, entry := range entries {
		key := fmt.Sprint(entry.ProjectID, entry.PositionID, entry.Rate)
		switch groupBy {
		case GroupByPerson:
			key += entry.UserID.String()
		case GroupByEntry:
			key = entry.ID.String()
		}
		g, ok := groups[key]
		if !ok {
			g = &group{first: entry, from: entry.Date, to: entry.Date}
			groups[key] = g
		}
		g.minutes += entry.Minutes
		if entry.Date.Before(g.from) {
			g.from = entry.Date
		}
		if entry.Date.After(g.to) {
			g.to = entry.Date
		}
	}
	sorted := make([]*group, 0, len(groups))
	for _, g := range groups {
		parts := []string{names.Positions[g.first.PositionID]}
		if groupBy != GroupByPosition {
			parts = append(parts, names.Users[g.first.UserID])
		}
		period := g.from.Format(time.DateOnly)
		if !g.to.Equal(g.from) {
			period += " – " + g.to.Format(time.DateOnly)
		}
		parts = append(parts, period)
		if groupBy == GroupByEntry {
			parts = append(parts, g.first.Description)
		}
		parts = slices.DeleteFunc(parts, func(part string) bool { return part == "" })
		g.description = names.Projects[g.first.ProjectID] + ": " + strings.Join(parts, ", ")
		sorted = append(sorted, g)
	}
	slices.SortFunc(sorted, func(a, b *group) int {
		byDate := 0
		if groupBy == GroupByEntry {
			byDate = a.from.Compare(b.from)
		}
		return cmp.Or(cmp.Compare(names.Projects[a.first.ProjectID], names.Projects[b.first.ProjectID]), byDate,
			cmp.Compare(a.description, b.description), a.first.Rate.Cmp(b.first.Rate), cmp.Compare(a.first.ID.String(), b.first.ID.String()))
	})
	lines := make([]InvoiceLine, len(sorted))
	for i, g := range sorted {
		lines[i] = InvoiceLine{Description: g.description, Quantity: TimeValue(g.minutes, decimal.NewFromInt(1)).Round(2), UnitPrice: g.first.Rate,
			UnitCode: HourUnitCode, ProjectID: &g.first.ProjectID, TaxRate: taxRate, SortOrder: i + 1}
		if taxRate.IsPositive() {
			lines[i].VATCategory = VATStandard
		}
	}
	return lines
}
