package presentation

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"vishbuild/docs"
	"vishbuild/internal/gateway/application"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
)

func NewHandler(o *application.Orchestrator) http.Handler {
	m := http.NewServeMux()

	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"status": "ok"})
	})

	m.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(docs.OpenAPI)
	})

	m.HandleFunc("GET /strategies", func(w http.ResponseWriter, r *http.Request) {
		v, e := o.Strategies(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, v)
	})

	m.HandleFunc("POST /assignments", func(w http.ResponseWriter, r *http.Request) {
		var q wire.CreateAssignment
		if e := httpx.Decode(w, r, &q); e != nil {
			httpx.Fail(w, e)
			return
		}

		v, e := o.CreateAssignment(r.Context(), q.Name, q.StrategyID)
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 201, assignment(v))
	})

	m.HandleFunc("GET /assignments", func(w http.ResponseWriter, r *http.Request) {
		v, e := o.Assignments(r.Context())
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
		v, e := o.Assignment(r.Context(), r.PathValue("id"))
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 200, assignment(v))
	})

	m.HandleFunc("POST /submissions", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, httpx.MaxFile+(1<<20))
		if e := r.ParseMultipartForm(1 << 20); e != nil {
			var limit *http.MaxBytesError
			if errors.As(e, &limit) || errors.Is(e, multipart.ErrMessageTooLarge) {
				httpx.Fail(w, httpx.NewError(413, "file_too_large", "Maximum file size is 16 MiB"))
			} else {
				httpx.Fail(w, httpx.NewError(400, "invalid_multipart",
					"Expected multipart/form-data, maximum file size 16 MiB"))
			}
			return
		}

		defer r.MultipartForm.RemoveAll()
		f, h, e := r.FormFile("file")
		if e != nil {
			httpx.Fail(w, httpx.NewError(400, "missing_file", "File is required"))
			return
		}

		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, httpx.MaxFile+1))
		if e != nil {
			httpx.Fail(w, httpx.NewError(400, "invalid_file", "Cannot read uploaded file"))
			return
		}
		if len(b) > httpx.MaxFile {
			httpx.Fail(w, httpx.NewError(413, "file_too_large", "Maximum file size is 16 MiB"))
			return
		}

		v, e := o.Submit(r.Context(), application.SubmitRequest{
			StudentID:    r.FormValue("student_id"),
			AssignmentID: r.FormValue("assignment_id"),
			FileName:     h.Filename,
			Content:      b})
		if e != nil {
			fail(w, e)
			return
		}
		httpx.JSON(w, 201, report(v))
	})

	m.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := o.Report(r.Context(), r.PathValue("id"))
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
		v, e := o.Reports(r.Context(), r.PathValue("id"),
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

func assignment(a application.Assignment) wire.Assignment {
	return wire.Assignment{ID: a.ID, Name: a.Name, StrategyID: a.StrategyID}
}

func report(r application.Report) wire.Report {
	return wire.Report{
		ID:           r.ID,
		SubmissionID: r.SubmissionID,
		StudentID:    r.StudentID,
		AssignmentID: r.AssignmentID,
		StrategyID:   r.StrategyID,
		Success:      r.Success,
		Status:       r.Status(),
		Details:      r.Details,
		SubmittedAt:  r.SubmittedAt,
		CreatedAt:    r.CreatedAt}
}

func fail(w http.ResponseWriter, e error) {
	var x *application.Failure
	if errors.As(e, &x) {
		message := x.Message
		if strings.TrimSpace(message) == "" {
			message = "Request failed"
		}
		httpx.Fail(w, &httpx.Error{
			Status:       failureStatus(x.Kind),
			Code:         x.Code,
			Message:      message,
			SubmissionID: x.SubmissionID})
		return
	}
	httpx.Fail(w, e)
}

func failureStatus(kind application.FailureKind) int {
	switch kind {
	case application.Invalid:
		return 400
	case application.NotFound:
		return 404
	case application.Conflict:
		return 409
	case application.TooLarge:
		return 413
	case application.Timeout:
		return 504
	case application.Throttled:
		return 429
	case application.Unavailable:
		return 503
	case application.Internal:
		return 500
	default:
		return 502
	}
}
