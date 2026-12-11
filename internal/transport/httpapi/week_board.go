package httpapi

import (
	"net/http"

	"taskbot/internal/domain/weekboard"
)

func (s *Server) weekBoardRoutes(handle func(string, apiHandler)) {
	handle("GET /api/v1/teams/{team}/week-board", s.weekBoard)
	handle("GET /api/v1/teams/{team}/week-board/template", s.weekTemplate)
	handle("PUT /api/v1/teams/{team}/week-board/template", s.saveWeekTemplate)
	handle("POST /api/v1/teams/{team}/week-board/{date}/work", s.updateWeekWork)
}

func (s *Server) weekBoard(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	board, start, current, err := s.Backlog.WeekBoard(r.Context(), tm, r.URL.Query().Get("date"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Board   *weekboard.Board `json:"board"`
		Start   string           `json:"start"`
		Current bool             `json:"current"`
	}{board, start, current})
	return nil
}

func (s *Server) weekTemplate(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.owner(r)
	if err != nil {
		return err
	}
	b, err := s.Backlog.WeekTemplate(r.Context(), tm)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}

func (s *Server) saveWeekTemplate(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.owner(r)
	if err != nil {
		return err
	}
	var input struct {
		Revision int64            `json:"revision"`
		Goals    []weekboard.Goal `json:"goals"`
	}
	if err := decode(r, &input); err != nil {
		return err
	}
	if err := s.Backlog.SaveWeekTemplate(r.Context(), tm, &weekboard.Board{Revision: input.Revision, Goals: input.Goals}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) updateWeekWork(w http.ResponseWriter, r *http.Request) error {
	tm, err := s.member(r)
	if err != nil {
		return err
	}
	var action weekboard.Action
	if err := decode(r, &action); err != nil {
		return err
	}
	if err := s.Backlog.UpdateWeekWork(r.Context(), tm, r.PathValue("date"), action); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
