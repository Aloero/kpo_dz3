package presentation

import (
	"errors"
	"net/http"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
	"vishbuild/internal/store/application"
	"vishbuild/internal/store/domain"
)

func NewHandler(s *application.Service) http.Handler {
	m := http.NewServeMux()

	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"status": "ok"})
	})

	m.HandleFunc("POST /submissions", func(w http.ResponseWriter, r *http.Request) {
		var q wire.SubmitRequest
		if e := httpx.Decode(w, r, &q); e != nil {
			httpx.Fail(w, e)
			return
		}
		if len(q.Content) > httpx.MaxFile {
			httpx.Fail(w, httpx.NewError(413, "file_too_large", "Maximum file size is 16 MiB"))
			return
		}

		v, e := s.Save(r.Context(),
			q.SubmissionID, q.StudentID, q.AssignmentID, q.FileName, q.Content)
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 201, toWire(v))
	})

	m.HandleFunc("GET /submissions/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Submission(r.Context(), r.PathValue("id"))
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, toWire(v))
	})

	m.HandleFunc("GET /artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, e := s.File(r.Context(), r.PathValue("id"))
		if e != nil {
			fail(w, e)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b)
	})

	m.HandleFunc("DELETE /submissions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if e := s.Delete(r.Context(), r.PathValue("id")); e != nil {
			fail(w, e)
			return
		}
		w.WriteHeader(204)
	})

	return m
}

func toWire(s domain.Submission) wire.Submission {
	return wire.Submission{
		ID:           s.ID(),
		StudentID:    s.StudentID(),
		AssignmentID: s.AssignmentID(),
		ArtifactID:   s.ArtifactID(),
		SubmittedAt:  s.SubmittedAt()}
}

func fail(w http.ResponseWriter, e error) {
	if errors.Is(e, domain.ErrInvalid) {
		e = httpx.NewError(400, "invalid_submission",
			"Valid submission ID, student, assignment and file name are required")
	} else if errors.Is(e, domain.ErrCancelled) {
		e = httpx.NewError(409, "cancelled", "Submission was cancelled")
	} else if errors.Is(e, domain.ErrConflict) {
		e = httpx.NewError(409, "submission_conflict",
			"Submission ID already used for different data")
	} else if errors.Is(e, domain.ErrNotFound) {
		e = httpx.NewError(404, "not_found", "Submission or artifact not found")
	}
	httpx.Fail(w, e)
}
