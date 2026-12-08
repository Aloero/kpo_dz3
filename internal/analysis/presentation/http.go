package presentation

import (
	"errors"
	"net/http"
	"vishbuild/internal/analysis/application"
	"vishbuild/internal/analysis/domain"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
)

func NewHandler(s *application.Service) http.Handler {
	m := http.NewServeMux()

	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"status": "ok"})
	})

	m.HandleFunc("GET /strategies", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, s.Strategies())
	})

	m.HandleFunc("POST /assignments", func(w http.ResponseWriter, r *http.Request) {
		var q wire.CreateAssignment
		if e := httpx.Decode(w, r, &q); e != nil {
			httpx.Fail(w, e)
			return
		}

		a, e := s.CreateAssignment(r.Context(), q.Name, q.StrategyID)
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 201, assignment(a))
	})

	m.HandleFunc("GET /assignments", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Assignments(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		out := make([]wire.Assignment, 0, len(v))
		for _, a := range v {
			out = append(out, assignment(a))
		}
		httpx.JSON(w, 200, out)
	})

	m.HandleFunc("GET /assignments/{id}", func(w http.ResponseWriter, r *http.Request) {
		a, e := s.Assignment(r.Context(), r.PathValue("id"))
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, assignment(a))
	})

	m.HandleFunc("POST /analyses", func(w http.ResponseWriter, r *http.Request) {
		var q wire.AnalyzeRequest
		if e := httpx.Decode(w, r, &q); e != nil {
			httpx.Fail(w, e)
			return
		}

		v, e := s.Analyze(r.Context(), q.SubmissionID)
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, report(v))
	})

	m.HandleFunc("DELETE /analyses/{id}", func(w http.ResponseWriter, r *http.Request) {
		if e := s.Cancel(r.Context(), r.PathValue("id")); e != nil {
			fail(w, e)
			return
		}
		w.WriteHeader(204)
	})

	m.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Report(r.Context(), r.PathValue("id"))
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, report(v))
	})

	m.HandleFunc("GET /assignments/{id}/reports", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("view") != "" && q.Get("view") != "latest" && q.Get("view") != "history" {
			httpx.Fail(w, httpx.NewError(400, "invalid_view", "Use latest or history"))
			return
		}

		v, e := s.Reports(r.Context(), r.PathValue("id"),
			q.Get("student_id"), q.Get("view") != "history")
		if e != nil {
			fail(w, e)
			return
		}
		out := make([]wire.Report, 0, len(v))
		for _, x := range v {
			out = append(out, report(x))
		}
		httpx.JSON(w, 200, out)
	})

	return m
}

func assignment(a domain.Assignment) wire.Assignment {
	return wire.Assignment{ID: a.ID(), Name: a.Name(), StrategyID: a.StrategyID()}
}

func report(r domain.Report) wire.Report {
	return wire.Report{
		ID:           r.ID(),
		SubmissionID: r.SubmissionID(),
		StudentID:    r.StudentID(),
		AssignmentID: r.AssignmentID(),
		StrategyID:   r.StrategyID(),
		Success:      r.Success(),
		Status:       r.Status(),
		Details:      r.Details(),
		SubmittedAt:  r.SubmittedAt(),
		CreatedAt:    r.CreatedAt()}
}

func fail(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, domain.ErrInvalid):
		e = httpx.NewError(400, "invalid_request", "Invalid assignment name, strategy or submission")
	case errors.Is(e, domain.ErrNotFound):
		e = httpx.NewError(404, "not_found", "Assignment or report not found")
	case errors.Is(e, domain.ErrCancelled):
		e = httpx.NewError(409, "cancelled", "Analysis was cancelled")
	}
	httpx.Fail(w, e)
}
