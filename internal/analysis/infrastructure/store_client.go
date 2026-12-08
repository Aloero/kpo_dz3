package infrastructure

import (
	"context"
	"net/http"
	"net/url"
	"vishbuild/internal/analysis/domain"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
)

type StoreHTTP struct {
	base string
	http *http.Client
}

func NewStoreHTTP(base string, c *http.Client) *StoreHTTP { return &StoreHTTP{httpx.Base(base), c} }

func (c *StoreHTTP) Submission(ctx context.Context, id string) (domain.Submission, error) {
	var v wire.Submission
	e := httpx.Do(ctx, c.http, "GET", c.base+"/submissions/"+url.PathEscape(id), nil, &v)
	if e != nil {
		return domain.Submission{}, e
	}

	if v.ID != id {
		return domain.Submission{}, httpx.NewError(502, "invalid_store_response",
			"Store returned an unexpected submission ID")
	}

	return domain.NewSubmission(v.ID, v.StudentID, v.AssignmentID, v.ArtifactID, v.SubmittedAt)
}

func (c *StoreHTTP) File(ctx context.Context, id string) ([]byte, error) {
	var b []byte
	e := httpx.Do(ctx, c.http, "GET",
		c.base+"/artifacts/"+url.PathEscape(id), nil, &b)
	return b, e
}
