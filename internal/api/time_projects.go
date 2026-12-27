package api

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// manageTime is the permission to set up projects, invoice time, and see rates and
// everyone's time. With only time:write a person enters their own time.
const manageTime = auth.TimeManage

const maxMembers = 500

func positionVersion(p *domain.Position) *int64 { return &p.Version }
func projectVersion(p *domain.Project) *int64   { return &p.Version }

func managesTime(r *httpapi.Request) bool {
	return r.May(manageTime)
}

// seesAllTime also includes those who approve time but do not see rates.
func seesAllTime(r *httpapi.Request) bool { return managesTime(r) || r.May(auth.TimeApprove) }

// RegisterTime adds the time tracking endpoints.
func (a *API) RegisterTime(rt *httpapi.Router) {
	module := base + "/time"
	rt.Handle("GET "+module+"/people", "time:read", a.listPeople)
	rt.Handle("GET "+module+"/positions", "time:read", a.listPositions)
	rt.Handle("POST "+module+"/positions", manageTime, a.createPosition)
	rt.Handle("PATCH "+module+"/positions/{id}", manageTime, a.updatePosition)
	rt.Handle("DELETE "+module+"/positions/{id}", manageTime, a.deletePosition)

	rt.Handle("GET "+module+"/projects", "time:read", a.listProjects)
	rt.Handle("POST "+module+"/projects", manageTime, a.createProject)
	rt.Handle("GET "+module+"/projects/{id}", "time:read", a.getProject)
	rt.Handle("GET "+module+"/projects/{id}/summary", manageTime, a.projectSummary)
	rt.Handle("PATCH "+module+"/projects/{id}", manageTime, a.updateProject)
	rt.Handle("DELETE "+module+"/projects/{id}", manageTime, a.deleteProject)

	rt.Handle("GET "+module+"/entries", "time:read", a.listTimeEntries)
	rt.Handle("POST "+module+"/entries", "time:write", a.createTimeEntry)
	rt.Handle("POST "+module+"/entries/status", "time:write", a.changeTimeStatus)
	rt.Handle("PATCH "+module+"/entries/{id}", "time:write", a.updateTimeEntry)
	rt.Handle("DELETE "+module+"/entries/{id}", "time:write", a.deleteTimeEntry)

	rt.Handle("GET "+module+"/timer", "time:read", a.getTimer)
	rt.Handle("POST "+module+"/timer", "time:write", a.startTimer)
	rt.Handle("POST "+module+"/timer/stop", "time:write", a.stopTimer)
	rt.Handle("DELETE "+module+"/timer", "time:write", a.discardTimer)

	rt.Handle("GET "+module+"/unbilled", manageTime, a.unbilledTime)
	rt.Handle("POST "+module+"/invoices/preview", manageTime, a.previewTimeInvoice)
	rt.Handle("POST "+module+"/invoices", "invoice:write", a.invoiceTime)
	rt.Handle("POST "+module+"/invoices/{id}/release", manageTime, a.releaseTimeInvoice)
	rt.Handle("GET "+module+"/report", "time:read", a.timeReport)
}

type personView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// listPeople returns everyone who can be put on a project.
func (a *API) listPeople(r *httpapi.Request) (interface{}, error) {
	if !seesAllTime(r) {
		return nil, apperr.Forbidden("you do not have permission to do this")
	}
	people := []personView{}
	for page := 1; ; page++ {
		users, total, err := a.users.List(r.Context(), r.TenantID(), bson.M{"status": domain.UserStatusActive}, repository.ListOptions{Page: page, PageSize: 200})
		if err != nil {
			return nil, err
		}
		for i := range users {
			people = append(people, personView{users[i].ID, auth.DisplayName(&users[i])})
		}
		if len(users) == 0 || int64(len(people)) >= total {
			break
		}
	}
	slices.SortFunc(people, func(x, y personView) int { return cmp.Compare(x.Name, y.Name) })
	return people, nil
}

type positionView struct {
	ID   uuid.UUID        `json:"id"`
	Name string           `json:"name"`
	Rate *decimal.Decimal `json:"rate,omitempty"` // only for those who manage time
}

type positionInput struct {
	Name *string          `json:"name"`
	Rate *decimal.Decimal `json:"rate"`
}

func (in *positionInput) apply(p *domain.Position) error {
	set(&p.Name, in.Name)
	set(&p.Rate, in.Rate)
	p.Name = strings.TrimSpace(p.Name)
	if err := cmp.Or(checkText("name", p.Name, true), checkAmount("hourly rate", p.Rate)); err != nil {
		return err
	}
	p.Rate = p.Rate.Round(2)
	p.Key, p.UpdatedAt = strings.ToLower(strings.Join(strings.Fields(p.Name), " ")), now()
	return nil
}

func newPositionView(p domain.Position, manager bool) positionView {
	view := positionView{ID: p.ID, Name: p.Name}
	if manager {
		view.Rate = &p.Rate
	}
	return view
}

func positionExists(err error) error {
	if apperr.Is(err, apperr.CodeAlreadyExists) {
		return apperr.AlreadyExists("a position with this name already exists")
	}
	return err
}

func (a *API) listPositions(r *httpapi.Request) (interface{}, error) {
	positions, err := a.positions.Find(r.Context(), r.TenantID(), bson.M{})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(positions, func(x, y domain.Position) int { return cmp.Compare(x.Key, y.Key) })
	return mapSlice(positions, func(p domain.Position) positionView { return newPositionView(p, managesTime(r)) }), nil
}

func (a *API) createPosition(r *httpapi.Request) (interface{}, error) {
	var in positionInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	position := &domain.Position{ID: uuid.New(), TenantID: r.Tenant, CreatedAt: now()}
	if err := in.apply(position); err != nil {
		return nil, err
	}
	if err := a.positions.Insert(r.Context(), position); err != nil {
		return nil, positionExists(err)
	}
	a.record(r, "position", "created", position.ID, position.Name)
	return httpapi.Created(newPositionView(*position, true)), nil
}

func (a *API) updatePosition(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in positionInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	position, err := mutate(r.Context(), a.positions, r.TenantID(), id, positionVersion, in.apply)
	if err != nil {
		return nil, positionExists(err)
	}
	a.record(r, "position", "updated", position.ID, position.Name)
	return newPositionView(*position, true), nil
}

func (a *API) deletePosition(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	position, err := a.positions.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	projects, err := a.projects.Count(r.Context(), r.TenantID(), bson.M{"members.positionId": id})
	if err != nil {
		return nil, err
	}
	entries, err := a.timeEntries.Count(r.Context(), r.TenantID(), bson.M{"positionId": id})
	if err != nil {
		return nil, err
	}
	if projects+entries > 0 {
		return nil, apperr.Conflict("this position is used in projects or time entries and cannot be deleted")
	}
	if err := a.positions.Delete(r.Context(), r.TenantID(), id, nil); err != nil {
		return nil, err
	}
	a.record(r, "position", "deleted", position.ID, position.Name)
	return nil, nil
}

type memberView struct {
	UserID       uuid.UUID        `json:"userId"`
	UserName     string           `json:"userName"`
	PositionID   uuid.UUID        `json:"positionId"`
	PositionName string           `json:"positionName"`
	Rate         *decimal.Decimal `json:"rate,omitempty"`
}

type projectView struct {
	domain.Project
	ClientName string       `json:"clientName"`
	Members    []memberView `json:"members"`
}

type projectInput struct {
	ClientID      *uuid.UUID             `json:"clientId"`
	Name          *string                `json:"name"`
	Description   *string                `json:"description"`
	Status        *domain.ProjectStatus  `json:"status"`
	Billing       *domain.ProjectBilling `json:"billing"`
	Currency      *string                `json:"currency"`
	PurchaseOrder *string                `json:"purchaseOrder"`
	Members       *[]struct {
		UserID     uuid.UUID        `json:"userId"`
		PositionID uuid.UUID        `json:"positionId"`
		Rate       *decimal.Decimal `json:"rate"`
	} `json:"members"`
}

func (a *API) positionNames(ctx context.Context, tenantID string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return names(ctx, a.positions, tenantID, ids, func(p domain.Position) (uuid.UUID, string) { return p.ID, p.Name })
}

// projectViews adds names. Only those who manage time see rates. Someone who does not
// approve time either sees just their own places on the project.
func (a *API) projectViews(r *httpapi.Request, projects []domain.Project) ([]projectView, error) {
	manager, everyone := managesTime(r), seesAllTime(r)
	var clientIDs, userIDs, positionIDs []uuid.UUID
	for _, project := range projects {
		clientIDs = append(clientIDs, project.ClientID)
		for _, member := range project.Members {
			userIDs, positionIDs = append(userIDs, member.UserID), append(positionIDs, member.PositionID)
		}
	}
	clients, err := a.clientNames(r.Context(), r.TenantID(), clientIDs)
	if err != nil {
		return nil, err
	}
	users, err := a.userNames(r.Context(), r.TenantID(), userIDs)
	if err != nil {
		return nil, err
	}
	positions, err := a.positionNames(r.Context(), r.TenantID(), positionIDs)
	if err != nil {
		return nil, err
	}
	return mapSlice(projects, func(p domain.Project) projectView {
		p.Billing = cmp.Or(p.Billing, domain.BillingHourly)
		view := projectView{Project: p, ClientName: clients[p.ClientID], Members: []memberView{}}
		for _, member := range p.Members {
			if !everyone && member.UserID != r.User {
				continue
			}
			one := memberView{UserID: member.UserID, UserName: users[member.UserID], PositionID: member.PositionID, PositionName: positions[member.PositionID]}
			if manager {
				one.Rate = &member.Rate
			}
			view.Members = append(view.Members, one)
		}
		return view
	}), nil
}

func (a *API) projectView(r *httpapi.Request, project *domain.Project) (*projectView, error) {
	views, err := a.projectViews(r, []domain.Project{*project})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listProjects(r *httpapi.Request) (interface{}, error) {
	filter, err := a.clientSearch(r.Context(), r.TenantID(), r.Query("search"), "name")
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"status", "clientId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if !seesAllTime(r) {
		filter["members.userId"] = r.User
	}
	page, err := a.projects.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{"name": "name", "status": "status", "createdAt": "createdAt"}))
	if err != nil {
		return nil, err
	}
	views, err := a.projectViews(r, page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Project) projectView { index++; return views[index-1] }), nil
}

func (a *API) getProject(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	project, err := a.projects.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	if !seesAllTime(r) && !project.HasUser(r.User) {
		return nil, apperr.NotFound("project not found")
	}
	return a.projectView(r, project)
}

func (in *projectInput) apply(p *domain.Project) error {
	set(&p.ClientID, in.ClientID)
	set(&p.Name, in.Name)
	set(&p.Description, in.Description)
	set(&p.Status, in.Status)
	set(&p.Billing, in.Billing)
	p.Billing = cmp.Or(p.Billing, domain.BillingHourly) // projects from before there was a choice
	set(&p.Currency, in.Currency)
	set(&p.PurchaseOrder, in.PurchaseOrder)
	p.Name, p.Description, p.PurchaseOrder = strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), strings.TrimSpace(p.PurchaseOrder)
	p.Currency = strings.ToUpper(p.Currency)
	if err := cmp.Or(checkText("name", p.Name, true), checkText("description", p.Description, false), checkText("purchase order", p.PurchaseOrder, false)); err != nil {
		return err
	}
	if p.Status != domain.ProjectStatusActive && p.Status != domain.ProjectStatusArchived {
		return apperr.InvalidArgument("status is not valid")
	}
	if p.Billing != domain.BillingHourly && p.Billing != domain.BillingFixed {
		return apperr.InvalidArgument("billing is not valid")
	}
	if !currencyCode.MatchString(p.Currency) {
		return apperr.InvalidArgument("currency is not valid")
	}
	p.UpdatedAt = now()
	return nil
}

// members checks the people of a project. Someone who was already on it may stay even
// if their account is not active any more.
func (a *API) members(r *httpapi.Request, in *projectInput, before []domain.ProjectMember) ([]domain.ProjectMember, error) {
	if len(*in.Members) > maxMembers {
		return nil, apperr.InvalidArgument("a project can have at most %d members", maxMembers)
	}
	old := domain.Project{Members: before}
	result := domain.Project{Members: []domain.ProjectMember{}}
	for _, member := range *in.Members {
		if _, repeated := result.Member(member.UserID, member.PositionID); repeated {
			return nil, apperr.InvalidArgument("a person is on the project twice in the same position")
		}
		if member.Rate == nil {
			return nil, apperr.InvalidArgument("%s is required", "hourly rate")
		}
		if err := checkAmount("hourly rate", *member.Rate); err != nil {
			return nil, err
		}
		if _, known := old.Member(member.UserID, member.PositionID); !known {
			user, err := a.users.FindByID(r.Context(), r.TenantID(), member.UserID.String())
			if err != nil {
				return nil, err
			}
			if user == nil || user.Status != domain.UserStatusActive {
				return nil, apperr.InvalidArgument("choose an active user for each member")
			}
			if _, err := a.positions.Get(r.Context(), r.TenantID(), member.PositionID.String()); err != nil {
				return nil, err
			}
		}
		result.Members = append(result.Members, domain.ProjectMember{UserID: member.UserID, PositionID: member.PositionID, Rate: member.Rate.Round(2)})
	}
	return result.Members, nil
}

func (a *API) createProject(r *httpapi.Request) (interface{}, error) {
	var in projectInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.ClientID == nil {
		return nil, apperr.InvalidArgument("client is required")
	}
	if _, err := a.activeClient(r.Context(), r.TenantID(), *in.ClientID); err != nil {
		return nil, err
	}
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	project := &domain.Project{ID: uuid.New(), TenantID: r.Tenant, Status: domain.ProjectStatusActive, Billing: domain.BillingHourly, Currency: newCompanyView(company).Currency,
		Members: []domain.ProjectMember{}, CreatedAt: now()}
	if err := in.apply(project); err != nil {
		return nil, err
	}
	if in.Members != nil {
		if project.Members, err = a.members(r, &in, nil); err != nil {
			return nil, err
		}
	}
	if err := a.projects.Insert(r.Context(), project); err != nil {
		return nil, err
	}
	a.record(r, "project", "created", project.ID, project.Name)
	view, err := a.projectView(r, project)
	return httpapi.Created(view), err
}

func (a *API) updateProject(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in projectInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	project, err := mutate(r.Context(), a.projects, r.TenantID(), id, projectVersion, func(p *domain.Project) error {
		before := *p
		if err := in.apply(p); err != nil {
			return err
		}
		if p.ClientID != before.ClientID {
			if _, err := a.activeClient(r.Context(), r.TenantID(), p.ClientID); err != nil {
				return err
			}
			used, err := a.projectUse(r.Context(), r.TenantID(), id, false)
			if err != nil {
				return err
			}
			if used > 0 {
				return apperr.Conflict("the client cannot be changed, the project has orders or invoices")
			}
		}
		if p.ClientID != before.ClientID || p.Currency != before.Currency {
			approved, err := a.timeEntries.Count(r.Context(), r.TenantID(), bson.M{"projectId": id, "status": domain.TimeStatusApproved})
			if err != nil {
				return err
			}
			if approved > 0 {
				return apperr.Conflict("the client and currency cannot be changed after time was approved")
			}
		}
		if in.Members == nil {
			return nil
		}
		members, err := a.members(r, &in, before.Members)
		if err != nil {
			return err
		}
		p.Members = members
		for _, member := range before.Members {
			if _, stays := p.Member(member.UserID, member.PositionID); stays {
				continue
			}
			open, err := a.timeEntries.Count(r.Context(), r.TenantID(), bson.M{"projectId": id, "userId": member.UserID, "positionId": member.PositionID,
				"status": bson.M{"$ne": domain.TimeStatusApproved}})
			if err != nil {
				return err
			}
			if open > 0 {
				return apperr.Conflict("a member with time that is not approved cannot be removed")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "project", "updated", project.ID, project.Name)
	return a.projectView(r, project)
}

func (a *API) deleteProject(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	project, err := a.projects.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	entries, err := a.timeEntries.Count(r.Context(), r.TenantID(), bson.M{"projectId": id})
	if err != nil {
		return nil, err
	}
	if entries > 0 {
		return nil, apperr.Conflict("this project has time entries, archive it instead")
	}
	used, err := a.projectUse(r.Context(), r.TenantID(), id, true)
	if err != nil {
		return nil, err
	}
	if used > 0 {
		return nil, apperr.Conflict("this project has orders, invoices, bills or documents, archive it instead")
	}
	if err := a.projects.Delete(r.Context(), r.TenantID(), id, bson.M{"version": project.Version}); err != nil {
		return nil, err
	}
	a.record(r, "project", "deleted", project.ID, project.Name)
	return nil, nil
}
