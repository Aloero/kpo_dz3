package infrastructure

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"vishbuild/internal/gateway/application"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
)

type StoreHTTP struct {
	base string
	c    *http.Client
}

type AnalysisHTTP struct {
	base string
	c    *http.Client
}

func NewStoreHTTP(base string, c *http.Client) *StoreHTTP { return &StoreHTTP{httpx.Base(base), c} }

func NewAnalysisHTTP(base string, c *http.Client) *AnalysisHTTP {
	return &AnalysisHTTP{httpx.Base(base), c}
}

func convertError(service string, e error) error {
	if e == nil {
		return nil
	}

	var x *httpx.Error
	if errors.As(e, &x) {
		return &application.Failure{
			Kind:         failureKind(x.Status),
			Code:         x.Code,
			Message:      service + ": " + x.Message,
			SubmissionID: x.SubmissionID,
			Cause:        e}
	}

	return &application.Failure{
		Kind:    application.Upstream,
		Code:    "upstream_invalid_response",
		Message: service + ": invalid response",
		Cause:   e}
}

func (c *StoreHTTP) Save(ctx context.Context, q application.SubmitRequest) (application.Submission,
	error) {
	var v wire.Submission
	e := httpx.Do(ctx, c.c, "POST", c.base+"/submissions",
		wire.SubmitRequest{
			SubmissionID: q.SubmissionID,
			StudentID:    q.StudentID,
			AssignmentID: q.AssignmentID,
			FileName:     q.FileName,
			Content:      q.Content},
		&v)

	return application.Submission{
		ID:           v.ID,
		StudentID:    v.StudentID,
		AssignmentID: v.AssignmentID,
		ArtifactID:   v.ArtifactID,
		SubmittedAt:  v.SubmittedAt}, convertError("Store", e)
}

func (c *StoreHTTP) Delete(ctx context.Context, id string) error {
	return convertError("Store", httpx.Do(ctx, c.c, "DELETE",
		c.base+"/submissions/"+url.PathEscape(id), nil, nil))
}

func (c *AnalysisHTTP) do(ctx context.Context, method, path string, in, out any) error {
	return convertError("Analyze", httpx.Do(ctx, c.c, method, c.base+path, in, out))
}

func assignment(a wire.Assignment) application.Assignment {
	return application.Assignment{ID: a.ID, Name: a.Name, StrategyID: a.StrategyID}
}

func report(r wire.Report) application.Report {
	return application.Report{
		ID:           r.ID,
		SubmissionID: r.SubmissionID,
		StudentID:    r.StudentID,
		AssignmentID: r.AssignmentID,
		StrategyID:   r.StrategyID,
		Success:      r.Success,
		Details:      r.Details,
		SubmittedAt:  r.SubmittedAt,
		CreatedAt:    r.CreatedAt}
}

func (c *AnalysisHTTP) Assignment(ctx context.Context, id string) (application.Assignment, error) {
	var v wire.Assignment
	e := c.do(ctx, "GET", "/assignments/"+url.PathEscape(id), nil, &v)
	return assignment(v), e
}

func (c *AnalysisHTTP) Assignments(ctx context.Context) ([]application.Assignment, error) {
	var v []wire.Assignment
	e := c.do(ctx, "GET", "/assignments", nil, &v)

	out := make([]application.Assignment, 0, len(v))
	for _, a := range v {
		out = append(out, assignment(a))
	}

	return out, e
}

func (c *AnalysisHTTP) CreateAssignment(ctx context.Context, n, s string) (application.Assignment,
	error) {
	var v wire.Assignment
	e := c.do(ctx, "POST", "/assignments", wire.CreateAssignment{Name: n, StrategyID: s}, &v)
	return assignment(v), e
}

func (c *AnalysisHTTP) Strategies(ctx context.Context) ([]string, error) {
	var v []string
	e := c.do(ctx, "GET", "/strategies", nil, &v)
	return v, e
}

func (c *AnalysisHTTP) Analyze(ctx context.Context, id string) (application.Report, error) {
	var v wire.Report
	e := c.do(ctx, "POST", "/analyses", wire.AnalyzeRequest{SubmissionID: id}, &v)
	return report(v), e
}

func (c *AnalysisHTTP) Cancel(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/analyses/"+url.PathEscape(id), nil, nil)
}

func (c *AnalysisHTTP) Report(ctx context.Context, id string) (application.Report, error) {
	var v wire.Report
	e := c.do(ctx, "GET", "/reports/"+url.PathEscape(id), nil, &v)
	return report(v), e
}

func (c *AnalysisHTTP) Reports(ctx context.Context, id, student string,
	latest bool) ([]application.Report, error) {
	view := "latest"
	if !latest {
		view = "history"
	}

	q := url.Values{"view": {view}, "student_id": {student}}
	var v []wire.Report
	e := c.do(ctx, "GET", "/assignments/"+url.PathEscape(id)+"/reports?"+q.Encode(), nil, &v)

	out := make([]application.Report, 0, len(v))
	for _, r := range v {
		out = append(out, report(r))
	}

	return out, e
}

func failureKind(status int) application.FailureKind {
	switch status {
	case 400, 422:
		return application.Invalid
	case 404:
		return application.NotFound
	case 409:
		return application.Conflict
	case 413:
		return application.TooLarge
	case 408, 504:
		return application.Timeout
	case 429:
		return application.Throttled
	case 503:
		return application.Unavailable
	case 500:
		return application.Internal
	default:
		return application.Upstream
	}
}
