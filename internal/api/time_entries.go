package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const maxStatusChanges = 500

func timeVersion(e *domain.TimeEntry) *int64 { return &e.Version }

type timeEntryView struct {
	ID            uuid.UUID         `json:"id"`
	ProjectID     uuid.UUID         `json:"projectId"`
	ProjectName   string            `json:"projectName"`
	UserID        uuid.UUID         `json:"userId"`
	UserName      string            `json:"userName"`
	PositionID    uuid.UUID         `json:"positionId"`
	PositionName  string            `json:"positionName"`
	Date          string            `json:"date"`
	Minutes       int               `json:"minutes"`
	Description   string            `json:"description"`
	Billable      bool              `json:"billable"`
	Status        domain.TimeStatus `json:"status"`
	RejectReason  string            `json:"rejectReason"`
	Invoiced      bool              `json:"invoiced"`
	InvoiceID     *uuid.UUID        `json:"invoiceId,omitempty"` // like the rest only for those who manage time
	InvoiceNumber string            `json:"invoiceNumber,omitempty"`
	Rate          *decimal.Decimal  `json:"rate,omitempty"`
	Currency      string            `json:"currency,omitempty"`
}

type timeEntryInput struct {
	ProjectID   *uuid.UUID `json:"projectId"`
	UserID      *uuid.UUID `json:"userId"` // only someone who manages time can enter it for others
	PositionID  *uuid.UUID `json:"positionId"`
	Date        *string    `json:"date"`
	Minutes     *int       `json:"minutes"`
	Description *string    `json:"description"`
	Billable    *bool      `json:"billable"`
}

// timeNames looks up the names of projects, positions and people.
func (a *API) timeNames(ctx context.Context, tenantID string, projects, positions, users []uuid.UUID) (domain.TimeNames, error) {
	var result domain.TimeNames
	var err error
	if result.Projects, err = names(ctx, a.projects, tenantID, projects, func(p domain.Project) (uuid.UUID, string) { return p.ID, p.Name }); err != nil {
		return result, err
	}
	if result.Positions, err = a.positionNames(ctx, tenantID, positions); err != nil {
		return result, err
	}
	result.Users, err = a.userNames(ctx, tenantID, users)
	return result, err
}

func (a *API) namesOfEntries(ctx context.Context, tenantID string, entries []domain.TimeEntry) (domain.TimeNames, error) {
	var projects, positions, users []uuid.UUID
	for _, entry := range entries {
		projects, positions, users = append(projects, entry.ProjectID), append(positions, entry.PositionID), append(users, entry.UserID)
	}
	return a.timeNames(ctx, tenantID, projects, positions, users)
}

func (a *API) timeEntryViews(r *httpapi.Request, entries []domain.TimeEntry) ([]timeEntryView, error) {
	manager := managesTime(r)
	known, err := a.namesOfEntries(r.Context(), r.TenantID(), entries)
	if err != nil {
		return nil, err
	}
	invoices := map[uuid.UUID]string{}
	if manager {
		var ids []uuid.UUID
		for _, entry := range entries {
			if entry.InvoiceID != nil {
				ids = append(ids, *entry.InvoiceID)
			}
		}
		if invoices, err = names(r.Context(), a.invoices, r.TenantID(), ids, func(i domain.Invoice) (uuid.UUID, string) { return i.ID, i.InvoiceNumber }); err != nil {
			return nil, err
		}
	}
	return mapSlice(entries, func(e domain.TimeEntry) timeEntryView {
		view := timeEntryView{ID: e.ID, ProjectID: e.ProjectID, ProjectName: known.Projects[e.ProjectID], UserID: e.UserID, UserName: known.Users[e.UserID],
			PositionID: e.PositionID, PositionName: known.Positions[e.PositionID], Date: e.Date.Format(time.DateOnly), Minutes: e.Minutes,
			Description: e.Description, Billable: e.Billable, Status: e.Status, RejectReason: e.RejectReason, Invoiced: e.InvoiceID != nil}
		if manager && e.Status == domain.TimeStatusApproved {
			view.Rate, view.Currency = &e.Rate, e.Currency
			if e.InvoiceID != nil {
				view.InvoiceID, view.InvoiceNumber = e.InvoiceID, invoices[*e.InvoiceID]
			}
		}
		return view
	}), nil
}

func (a *API) timeEntryView(r *httpapi.Request, entry *domain.TimeEntry) (*timeEntryView, error) {
	views, err := a.timeEntryViews(r, []domain.TimeEntry{*entry})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// timeFilter reads the filters that lists and reports share. Without the permission to
// manage or approve time only a person's own entries match.
func timeFilter(r *httpapi.Request) (bson.M, error) {
	filter := bson.M{}
	for _, field := range []string{"projectId", "userId", "positionId", "status"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if !seesAllTime(r) {
		filter["userId"] = r.User
	}
	return filter, dateRange(r, filter, "date")
}

func (a *API) listTimeEntries(r *httpapi.Request) (interface{}, error) {
	filter, err := timeFilter(r)
	if err != nil {
		return nil, err
	}
	options := r.ListOptions(map[string]string{"date": "date"})
	options.SortBy = "date"
	page, err := a.timeEntries.List(r.Context(), r.TenantID(), filter, options)
	if err != nil {
		return nil, err
	}
	views, err := a.timeEntryViews(r, page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.TimeEntry) timeEntryView { index++; return views[index-1] }), nil
}

// openProject returns a project on which a person can enter time in a position.
func (a *API) openProject(ctx context.Context, tenantID string, projectID, userID, positionID uuid.UUID) (*domain.Project, error) {
	project, err := a.projects.Get(ctx, tenantID, projectID.String())
	if err != nil {
		return nil, err
	}
	if _, ok := project.Member(userID, positionID); !ok {
		return nil, apperr.Conflict("this person is not on the project in this position")
	}
	if project.Status != domain.ProjectStatusActive {
		return nil, apperr.Conflict("the project is archived, no time can be entered")
	}
	return project, nil
}

func (in *timeEntryInput) apply(e *domain.TimeEntry) error {
	set(&e.ProjectID, in.ProjectID)
	set(&e.UserID, in.UserID)
	set(&e.PositionID, in.PositionID)
	set(&e.Minutes, in.Minutes)
	set(&e.Description, in.Description)
	set(&e.Billable, in.Billable)
	e.Description = strings.TrimSpace(e.Description)
	if in.Date != nil {
		date, err := parseDate("date", *in.Date)
		if err != nil {
			return err
		}
		if date == nil {
			return apperr.InvalidArgument("%s is required", "date")
		}
		e.Date = date.Truncate(24 * time.Hour)
	}
	if e.Date.After(today().AddDate(0, 0, 1)) { // it can already be tomorrow where the person is
		return apperr.InvalidArgument("time cannot be entered for a day in the future")
	}
	if e.Minutes < 1 || e.Minutes > domain.MaxDayMinutes {
		return apperr.InvalidArgument("enter a time between 1 minute and 24 hours")
	}
	e.UpdatedAt = now()
	return checkText("description", e.Description, false)
}

// checkTimeEntry checks an entry against its project and the other entries of the day.
func (a *API) checkTimeEntry(r *httpapi.Request, e *domain.TimeEntry) error {
	if e.UserID != r.User && !managesTime(r) {
		return apperr.Forbidden("you can only enter your own time")
	}
	if _, err := a.openProject(r.Context(), r.TenantID(), e.ProjectID, e.UserID, e.PositionID); err != nil {
		return err
	}
	others, err := a.timeEntries.Find(r.Context(), r.TenantID(), bson.M{"userId": e.UserID, "date": e.Date, "_id": bson.M{"$ne": e.ID}})
	if err != nil {
		return err
	}
	total := e.Minutes
	for _, other := range others {
		total += other.Minutes
	}
	if total > domain.MaxDayMinutes {
		return apperr.Conflict("the time of this day would be more than 24 hours")
	}
	return nil
}

func (a *API) createTimeEntry(r *httpapi.Request) (interface{}, error) {
	var in timeEntryInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.ProjectID == nil || in.PositionID == nil || in.Date == nil {
		return nil, apperr.InvalidArgument("project, position and date are required")
	}
	entry := &domain.TimeEntry{ID: uuid.New(), TenantID: r.Tenant, UserID: r.User, Billable: true, Status: domain.TimeStatusDraft, CreatedAt: now()}
	if err := in.apply(entry); err != nil {
		return nil, err
	}
	if err := a.checkTimeEntry(r, entry); err != nil {
		return nil, err
	}
	if err := a.timeEntries.Insert(r.Context(), entry); err != nil {
		return nil, err
	}
	view, err := a.timeEntryView(r, entry)
	return httpapi.Created(view), err
}

// mayChangeTime hides the entries of others from people who do not manage time.
func mayChangeTime(r *httpapi.Request, e *domain.TimeEntry) error {
	if e.UserID != r.User && !managesTime(r) {
		return apperr.NotFound("time entry not found")
	}
	if !e.Editable() {
		return apperr.Conflict("time that was submitted or approved cannot be changed")
	}
	return nil
}

func (a *API) updateTimeEntry(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in timeEntryInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	entry, err := mutate(r.Context(), a.timeEntries, r.TenantID(), id, timeVersion, func(e *domain.TimeEntry) error {
		if err := mayChangeTime(r, e); err != nil {
			return err
		}
		if err := in.apply(e); err != nil {
			return err
		}
		return a.checkTimeEntry(r, e)
	})
	if err != nil {
		return nil, err
	}
	return a.timeEntryView(r, entry)
}

func (a *API) deleteTimeEntry(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	entry, err := a.timeEntries.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	if err := mayChangeTime(r, entry); err != nil {
		return nil, err
	}
	return nil, a.timeEntries.Delete(r.Context(), r.TenantID(), id, bson.M{"version": entry.Version})
}

// timeSteps lists the ways an entry can change its status.
var timeSteps = map[string]struct {
	from    []domain.TimeStatus
	to      domain.TimeStatus
	approve bool
}{
	"submit":   {[]domain.TimeStatus{domain.TimeStatusDraft, domain.TimeStatusRejected}, domain.TimeStatusSubmitted, false},
	"withdraw": {[]domain.TimeStatus{domain.TimeStatusSubmitted}, domain.TimeStatusDraft, false},
	"approve":  {[]domain.TimeStatus{domain.TimeStatusSubmitted}, domain.TimeStatusApproved, true},
	"reject":   {[]domain.TimeStatus{domain.TimeStatusSubmitted}, domain.TimeStatusRejected, true},
	"reopen":   {[]domain.TimeStatus{domain.TimeStatusApproved}, domain.TimeStatusSubmitted, true},
}

// changeTimeStatus submits, withdraws, approves, rejects or reopens several entries.
// Entries that are not in the right state any more are left out of the count.
func (a *API) changeTimeStatus(r *httpapi.Request) (interface{}, error) {
	var in struct {
		IDs    []uuid.UUID `json:"ids"`
		Action string      `json:"action"`
		Reason string      `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	step, ok := timeSteps[in.Action]
	if !ok {
		return nil, apperr.InvalidArgument("action is not valid")
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxStatusChanges {
		return nil, apperr.InvalidArgument("choose between 1 and %d time entries", maxStatusChanges)
	}
	if step.approve && !r.May(auth.TimeApprove) {
		return nil, apperr.Forbidden("you do not have permission to do this")
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkText("reason", in.Reason, in.Action == "reject"); err != nil {
		return nil, err
	}
	filter := bson.M{"_id": bson.M{"$in": in.IDs}, "status": bson.M{"$in": step.from}, "invoiceId": nil}
	if !seesAllTime(r) {
		filter["userId"] = r.User
	}
	change := bson.M{"status": step.to, "rejectReason": in.Reason, "updatedAt": now()}
	var changed int64
	var err error
	if in.Action == "approve" {
		changed, err = a.approveTime(r, filter, change)
	} else {
		if in.Action != "reject" {
			change["rejectReason"] = ""
		}
		if in.Action == "reopen" {
			change["rate"], change["currency"], change["approvedBy"], change["approvedAt"] = decimal.Zero, "", nil, nil
		}
		changed, err = a.timeEntries.UpdateMany(r.Context(), r.TenantID(), filter, bson.M{"$set": change, "$inc": bson.M{"version": 1}})
	}
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, apperr.Conflict("these time entries were changed in the meantime, reload the page")
	}
	if done := map[string]string{"approve": "approved", "reject": "rejected", "reopen": "reopened"}[in.Action]; done != "" {
		a.record(r, "time", done, uuid.Nil, fmt.Sprintf("%d time entries", changed))
	}
	return map[string]int64{"changed": changed}, nil
}

// approveTime fixes the rate of each entry, so that later changes to the project do not
// change what was approved.
func (a *API) approveTime(r *httpapi.Request, filter, change bson.M) (int64, error) {
	ctx, tenantID := r.Context(), r.TenantID()
	entries, err := a.timeEntries.Find(ctx, tenantID, filter)
	if err != nil {
		return 0, err
	}
	type place struct{ project, user, position uuid.UUID }
	rates, currencies := map[place]decimal.Decimal{}, map[uuid.UUID]string{}
	projects := map[uuid.UUID]*domain.Project{}
	for _, entry := range entries {
		project, loaded := projects[entry.ProjectID]
		if !loaded {
			if project, err = a.projects.Get(ctx, tenantID, entry.ProjectID.String()); err != nil {
				return 0, err
			}
			projects[entry.ProjectID], currencies[entry.ProjectID] = project, project.Currency
		}
		member, ok := project.Member(entry.UserID, entry.PositionID)
		if !ok {
			return 0, apperr.Conflict("this person is not on the project in this position")
		}
		rates[place{entry.ProjectID, entry.UserID, entry.PositionID}] = member.Rate
	}
	var changed int64
	for where, rate := range rates {
		update := merge(change, bson.M{"rate": rate, "currency": currencies[where.project], "approvedBy": r.User, "approvedAt": now()})
		count, err := a.timeEntries.UpdateMany(ctx, tenantID, merge(filter, bson.M{"projectId": where.project, "userId": where.user, "positionId": where.position}),
			bson.M{"$set": update, "$inc": bson.M{"version": 1}})
		if err != nil {
			return changed, err
		}
		changed += count
	}
	return changed, nil
}

type timerView struct {
	ProjectID   uuid.UUID `json:"projectId"`
	PositionID  uuid.UUID `json:"positionId"`
	Description string    `json:"description"`
	Billable    bool      `json:"billable"`
	StartedAt   time.Time `json:"startedAt"`
	Seconds     int64     `json:"seconds"` // since the start, as the clock of the browser can be wrong
}

func newTimerView(t *domain.Timer) timerView {
	return timerView{t.ProjectID, t.PositionID, t.Description, t.Billable, t.StartedAt, int64(now().Sub(t.StartedAt) / time.Second)}
}

func (a *API) timer(r *httpapi.Request) (*domain.Timer, error) {
	return a.timers.FindOne(r.Context(), r.TenantID(), bson.M{"userId": r.User})
}

// getTimer returns the running timer, or nothing.
func (a *API) getTimer(r *httpapi.Request) (interface{}, error) {
	timer, err := a.timer(r)
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return newTimerView(timer), nil
}

func (a *API) startTimer(r *httpapi.Request) (interface{}, error) {
	var in timeEntryInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.ProjectID == nil || in.PositionID == nil {
		return nil, apperr.InvalidArgument("project and position are required")
	}
	timer := &domain.Timer{ID: uuid.New(), TenantID: r.Tenant, UserID: r.User, ProjectID: *in.ProjectID, PositionID: *in.PositionID, Billable: true, StartedAt: now()}
	set(&timer.Description, in.Description)
	set(&timer.Billable, in.Billable)
	timer.Description = strings.TrimSpace(timer.Description)
	if err := checkText("description", timer.Description, false); err != nil {
		return nil, err
	}
	if _, err := a.openProject(r.Context(), r.TenantID(), timer.ProjectID, r.User, timer.PositionID); err != nil {
		return nil, err
	}
	if err := a.timers.Insert(r.Context(), timer); err != nil {
		if apperr.Is(err, apperr.CodeAlreadyExists) {
			return nil, apperr.Conflict("a timer is already running, stop it first")
		}
		return nil, err
	}
	return httpapi.Created(newTimerView(timer)), nil
}

// stopTimer turns the timer into a time entry on the day that the browser sends.
func (a *API) stopTimer(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Date        string  `json:"date"`
		Description *string `json:"description"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	timer, err := a.timer(r)
	if err != nil {
		return nil, err
	}
	minutes := timer.Minutes(now())
	if minutes > domain.MaxDayMinutes {
		return nil, apperr.Conflict("the timer ran for more than 24 hours, discard it and enter the time yourself")
	}
	entry := &domain.TimeEntry{ID: timer.ID, TenantID: r.Tenant, UserID: r.User, ProjectID: timer.ProjectID, PositionID: timer.PositionID,
		Description: timer.Description, Billable: timer.Billable, Status: domain.TimeStatusDraft, CreatedAt: now()}
	change := timeEntryInput{Date: &in.Date, Minutes: &minutes, Description: in.Description}
	if err := change.apply(entry); err != nil {
		return nil, err
	}
	if err := a.checkTimeEntry(r, entry); err != nil {
		return nil, err
	}
	if err := a.timeEntries.Insert(r.Context(), entry); err != nil && !apperr.Is(err, apperr.CodeAlreadyExists) {
		return nil, err
	}
	if err := a.timers.Delete(r.Context(), r.TenantID(), timer.ID.String(), nil); err != nil && !apperr.Is(err, apperr.CodeNotFound) {
		return nil, err
	}
	view, err := a.timeEntryView(r, entry)
	return httpapi.Created(view), err
}

func (a *API) discardTimer(r *httpapi.Request) (interface{}, error) {
	timer, err := a.timer(r)
	if err != nil {
		return nil, err
	}
	return nil, a.timers.Delete(r.Context(), r.TenantID(), timer.ID.String(), nil)
}
