package httpapi

import (
	"net/http"
	"time"

	"taskbot/internal/domain/item"
	"taskbot/internal/domain/task"
	"taskbot/internal/usecase/membership"
)

// ---- board DTOs (mirrored in web/src/api/types.ts)

type checkDTO struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type itemDTO struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description,omitempty"`
	Checklist    []checkDTO `json:"checklist"`
	Priority     string     `json:"priority"`
	Size         string     `json:"size,omitempty"`
	PickDays     int        `json:"pickDays"`
	DoneDays     int        `json:"doneDays"`
	PickBy       string     `json:"pickBy,omitempty"`  // last day to take it, while open
	DueDate      string     `json:"dueDate,omitempty"` // last day to finish, while assigned
	Points       int        `json:"points"`
	Awarded      *int       `json:"awarded,omitempty"`
	OnTime       *bool      `json:"onTime,omitempty"` // submitted work met its due date
	Status       string     `json:"status"`
	AssigneeID   string     `json:"assigneeId,omitempty"`
	AssigneeName string     `json:"assigneeName,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	DoneAt       *time.Time `json:"doneAt,omitempty"`
}

type boardMemberDTO struct {
	MembershipID string `json:"membershipId"`
	DisplayName  string `json:"displayName"`
}

type boardDTO struct {
	Items     []itemDTO        `json:"items"`
	Members   []boardMemberDTO `json:"members"`
	CanManage bool             `json:"canManage"` // the caller owns the team
	Me        string           `json:"me"`        // the caller's membership id
}

type itemReq struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Checklist   []string `json:"checklist"`
	Priority    string   `json:"priority"`
	Size        string   `json:"size"`
	PickDays    int      `json:"pickDays"`
	DoneDays    int      `json:"doneDays"`
	Points      int      `json:"points"`
	AssigneeID  string   `json:"assigneeId"`
}

func (r itemReq) fields() item.Fields {
	return item.Fields{Title: r.Title, Description: r.Description, Checklist: r.Checklist, Priority: r.Priority, Size: r.Size,
		PickDays: r.PickDays, DoneDays: r.DoneDays, Points: r.Points}
}

func (s *Server) boardView(r *http.Request, tm membership.TeamMember) (boardDTO, error) {
	b, err := s.Backlog.Board(r.Context(), tm)
	if err != nil {
		return boardDTO{}, err
	}
	names := map[string]string{}
	out := boardDTO{Items: make([]itemDTO, 0, len(b.Items)), Members: make([]boardMemberDTO, 0, len(b.Members)),
		CanManage: tm.Team.OwnerID == tm.Member.UserID, Me: tm.Member.ID}
	for _, m := range b.Members {
		names[m.ID] = m.DisplayName
		out.Members = append(out.Members, boardMemberDTO{MembershipID: m.ID, DisplayName: m.DisplayName})
	}
	for _, it := range b.Items {
		d := itemDTO{ID: it.ID, Title: it.Title, Description: it.Description, Checklist: make([]checkDTO, 0, len(it.Checklist)),
			Priority: it.Priority, Size: it.Size, Status: it.Status, AssigneeID: it.AssigneeID,
			PickDays: it.PickDays, DoneDays: it.DoneDays, PickBy: it.PickBy, DueDate: it.DueDate,
			Points: it.Points, Awarded: it.Awarded,
			AssigneeName: names[it.AssigneeID], CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt, StartedAt: it.StartedAt, DoneAt: it.DoneAt}
		submitted := it.DoneAt
		if it.Points > 0 {
			submitted = it.DeliveryTime()
		}
		if submitted != nil {
			d.OnTime = it.OnTime(tm.Team.LocalDate(*submitted))
		}
		for _, c := range it.Checklist {
			d.Checklist = append(d.Checklist, checkDTO{Text: c.Text, Done: c.Done})
		}
		out.Items = append(out.Items, d)
	}
	return out, nil
}

// respondBoard answers a board change with the whole fresh board.
func (s *Server) respondBoard(w http.ResponseWriter, r *http.Request, tm membership.TeamMember) error {
	b, err := s.boardView(r, tm)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}

func (s *Server) board(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	return s.respondBoard(w, r, tm)
}

func (s *Server) points(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	p, err := s.Backlog.Points(r.Context(), tm)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Start          string `json:"start"`
		End            string `json:"end"`
		Current        int    `json:"current"`
		Previous       int    `json:"previous"`
		BoardTotal     int    `json:"boardTotal"`
		WeekBoardTotal int    `json:"weekBoardTotal"`
		Total          int    `json:"total"`
	}{Start: p.Start, End: p.End, Current: p.Totals.Current, Previous: p.Totals.Previous,
		BoardTotal: p.Totals.Total, WeekBoardTotal: p.WeekBoardTotal, Total: p.Totals.Total + p.WeekBoardTotal})
	return nil
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	var req itemReq
	if err := decode(r, &req); err != nil {
		return err
	}
	if _, err := s.Backlog.Create(r.Context(), tm, req.fields(), req.AssigneeID); err != nil {
		return err
	}
	return s.respondBoard(w, r, tm)
}

func (s *Server) updateItem(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	var req itemReq
	if err := decode(r, &req); err != nil {
		return err
	}
	if _, err := s.Backlog.Update(r.Context(), tm, r.PathValue("item"), req.fields()); err != nil {
		return err
	}
	if _, err := s.Backlog.Assign(r.Context(), tm, r.PathValue("item"), req.AssigneeID); err != nil {
		return err
	}
	return s.respondBoard(w, r, tm)
}

// itemAction runs one board action that takes a small JSON body.
func (s *Server) itemAction(do func(r *http.Request, tm membership.TeamMember, id string, body map[string]any) error) apiHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tm, err := s.member(r)
		if err != nil {
			return err
		}
		body := map[string]any{}
		if err := decode(r, &body); err != nil {
			return err
		}
		if err := do(r, tm, r.PathValue("item"), body); err != nil {
			return err
		}
		return s.respondBoard(w, r, tm)
	}
}

func str(body map[string]any, key string) (string, bool) {
	v, ok := body[key].(string)
	return v, ok
}

func (s *Server) boardRoutes(handle func(string, apiHandler)) {
	handle("GET /api/v1/teams/{team}/board", s.board)
	handle("GET /api/v1/teams/{team}/points", s.points)
	handle("POST /api/v1/teams/{team}/items", s.createItem)
	handle("PUT /api/v1/teams/{team}/items/{item}", s.updateItem)
	handle("POST /api/v1/teams/{team}/items/{item}/assign", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, b map[string]any) error {
		to, ok := str(b, "assigneeId")
		if !ok {
			return errBadRequest
		}
		_, err := s.Backlog.Assign(r.Context(), tm, id, to)
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/pick", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, _ map[string]any) error {
		_, err := s.Backlog.Pick(r.Context(), tm, id)
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/release", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, _ map[string]any) error {
		_, err := s.Backlog.Release(r.Context(), tm, id)
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/move", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, b map[string]any) error {
		st, ok := str(b, "status")
		if !ok {
			return errBadRequest
		}
		_, err := s.Backlog.Move(r.Context(), tm, id, st)
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/check", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, b map[string]any) error {
		idx, ok1 := b["index"].(float64)
		done, ok2 := b["done"].(bool)
		if !ok1 || !ok2 || idx != float64(int(idx)) {
			return errBadRequest
		}
		_, err := s.Backlog.Check(r.Context(), tm, id, int(idx), done)
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/award", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, b map[string]any) error {
		if auto, _ := b["auto"].(bool); auto {
			return s.Backlog.Approve(r.Context(), tm, id)
		}
		n, ok := b["points"].(float64)
		if !ok || n != float64(int(n)) {
			return errBadRequest
		}
		_, err := s.Backlog.Award(r.Context(), tm, id, int(n))
		return err
	}))
	handle("POST /api/v1/teams/{team}/items/{item}/archive", s.itemAction(func(r *http.Request, tm membership.TeamMember, id string, _ map[string]any) error {
		return s.Backlog.Archive(r.Context(), tm, id)
	}))
	handle("POST /api/v1/teams/{team}/plan/items", s.addItemsToPlan)
}

// addItemsToPlan puts chosen board items into today's plan as tasks linked to them.
func (s *Server) addItemsToPlan(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	var req struct {
		ItemIDs []string `json:"itemIds"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if len(req.ItemIDs) == 0 || len(req.ItemIDs) > s.Cfg.Limits.MaxTasks {
		return errBadRequest
	}
	st, err := s.Cycle.State(r.Context(), tm.Team, tm.Member)
	if err != nil {
		return err
	}
	var have []task.Task
	if st.Plan != nil {
		have = st.Plan.Tasks
	}
	tasks, err := s.Backlog.PlanTasks(r.Context(), tm.Team, tm.Member, req.ItemIDs, have)
	if err != nil {
		return err
	}
	if len(tasks) > 0 {
		if _, err := s.Cycle.SubmitTasks(r.Context(), tm.Team, tm.Member, tasks, false); err != nil {
			return err
		}
	}
	return s.respondToday(w, r, tm)
}
