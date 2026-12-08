package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

type Submission struct {
	ID, StudentID, AssignmentID, ArtifactID string
	SubmittedAt                             time.Time
}

type SubmitRequest struct {
	SubmissionID                      string
	StudentID, AssignmentID, FileName string
	Content                           []byte
}

type Assignment struct{ ID, Name, StrategyID string }

type Report struct {
	ID, SubmissionID, StudentID, AssignmentID, StrategyID string
	Success                                               bool
	Details                                               []string
	SubmittedAt, CreatedAt                                time.Time
}

func (r Report) Status() string {
	if r.Success {
		return "success"
	}
	return "failed"
}

type FailureKind string

const (
	Invalid     FailureKind = "invalid"
	NotFound    FailureKind = "not_found"
	Conflict    FailureKind = "conflict"
	TooLarge    FailureKind = "too_large"
	Timeout     FailureKind = "timeout"
	Throttled   FailureKind = "throttled"
	Unavailable FailureKind = "unavailable"
	Upstream    FailureKind = "upstream"
	Internal    FailureKind = "internal"
)

type Failure struct {
	Kind                        FailureKind
	Code, Message, SubmissionID string
	Cause                       error
}

func (e *Failure) Error() string { return e.Code + ": " + e.Message }

func (e *Failure) Unwrap() error { return e.Cause }

type StoreClient interface {
	Save(context.Context, SubmitRequest) (Submission, error)
	Delete(context.Context, string) error
}

type AnalysisClient interface {
	Assignment(context.Context, string) (Assignment, error)
	Assignments(context.Context) ([]Assignment, error)
	CreateAssignment(context.Context, string, string) (Assignment, error)
	Strategies(context.Context) ([]string, error)
	Analyze(context.Context, string) (Report, error)
	Cancel(context.Context, string) error
	Report(context.Context, string) (Report, error)
	Reports(context.Context, string, string, bool) ([]Report, error)
}

type Orchestrator struct {
	store    StoreClient
	analysis AnalysisClient
}

func NewOrchestrator(store StoreClient, analysis AnalysisClient) *Orchestrator {
	return &Orchestrator{store, analysis}
}

func (o *Orchestrator) Submit(ctx context.Context, q SubmitRequest) (Report, error) {
	q.StudentID = strings.TrimSpace(q.StudentID)
	q.AssignmentID = strings.TrimSpace(q.AssignmentID)
	if q.StudentID == "" || q.AssignmentID == "" || strings.TrimSpace(q.FileName) == "" {
		return Report{}, &Failure{
			Kind:    Invalid,
			Code:    "invalid_submission",
			Message: "Student, assignment and file name are required"}
	}

	if err := retry(ctx, func(c context.Context) error {
		a, err := o.analysis.Assignment(c, q.AssignmentID)
		if err == nil && a.ID != q.AssignmentID {
			return &Failure{
				Kind:    Upstream,
				Code:    "invalid_assignment_response",
				Message: "Analyze returned an unexpected assignment ID"}
		}
		return err
	}); err != nil {
		return Report{}, err
	}

	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Report{}, err
	}
	q.SubmissionID = hex.EncodeToString(id[:])

	var saved Submission
	err := retry(ctx, func(c context.Context) error {
		var e error
		saved, e = o.store.Save(c, q)
		if e == nil && saved.ID != q.SubmissionID {
			return &Failure{
				Kind:    Upstream,
				Code:    "invalid_store_response",
				Message: "Store returned an unexpected submission ID"}
		}
		return e
	})
	if err != nil {
		var failure *Failure
		if errors.As(err, &failure) && failure.Code == "submission_conflict" {
			return Report{}, err
		}
		return Report{}, o.compensate(ctx, q.SubmissionID, err, false)
	}

	var report Report
	err = retry(ctx, func(c context.Context) error {
		var e error
		report, e = o.analysis.Analyze(c, saved.ID)
		if e == nil && report.SubmissionID != saved.ID {
			return &Failure{
				Kind:    Upstream,
				Code:    "invalid_analysis_response",
				Message: "Analyze returned an unexpected submission ID"}
		}
		return e
	})
	if err == nil {
		return report, nil
	}
	return Report{}, o.compensate(ctx, saved.ID, err, true)
}

const (
	MaxAttempts         = 3
	RetryBaseDelay      = 200 * time.Millisecond
	CompensationTimeout = 80 * time.Second
)

func retry(ctx context.Context, call func(context.Context) error) error {
	var err error
	for i := 0; i < MaxAttempts; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = call(ctx)
		if err == nil || !retryable(err) || i == MaxAttempts-1 {
			return err
		}
		timer := time.NewTimer(time.Duration(i+1) * RetryBaseDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}

func (o *Orchestrator) compensate(ctx context.Context, id string, original error,
	analysisStarted bool) error {
	cleanup := func(call func(context.Context) error) error {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), CompensationTimeout)
		defer cancel()
		return retry(c, call)
	}

	var cleanupErr error
	if analysisStarted {
		cleanupErr = cleanup(func(c context.Context) error { return o.analysis.Cancel(c, id) })
	}
	if cleanupErr == nil {
		cleanupErr = cleanup(func(c context.Context) error { return o.store.Delete(c, id) })
	}

	if cleanupErr != nil {
		log.Printf("compensation incomplete submission=%s cleanup=%v original=%v",
			id, cleanupErr, original)
		return &Failure{
			Kind:         Unavailable,
			Code:         "compensation_incomplete",
			Message:      "Submission failed; cancellation could not be fully confirmed",
			SubmissionID: id,
			Cause:        errors.Join(original, cleanupErr)}
	}
	log.Printf("submission %s compensated: %v", id, original)
	return &Failure{
		Kind:         Unavailable,
		Code:         "submission_cancelled",
		Message:      "Submission failed and was cancelled. Upload again",
		SubmissionID: id,
		Cause:        original}
}

func retryable(err error) bool {
	var f *Failure
	if errors.As(err, &f) {
		return f.Kind == Timeout ||
			f.Kind == Throttled ||
			f.Kind == Unavailable ||
			f.Kind == Upstream ||
			f.Kind == Internal
	}
	return !errors.Is(err, context.Canceled)
}

func (o *Orchestrator) Assignment(ctx context.Context, id string) (Assignment, error) {
	return o.analysis.Assignment(ctx, id)
}

func (o *Orchestrator) Assignments(ctx context.Context) ([]Assignment, error) {
	return o.analysis.Assignments(ctx)
}

func (o *Orchestrator) CreateAssignment(ctx context.Context, n, s string) (Assignment, error) {
	return o.analysis.CreateAssignment(ctx, n, s)
}

func (o *Orchestrator) Strategies(ctx context.Context) ([]string, error) {
	return o.analysis.Strategies(ctx)
}

func (o *Orchestrator) Report(ctx context.Context, id string) (Report, error) {
	return o.analysis.Report(ctx, id)
}

func (o *Orchestrator) Reports(ctx context.Context, id, student string,
	latest bool) ([]Report, error) {
	if id == "" {
		return nil, fmt.Errorf("missing assignment ID")
	}
	return o.analysis.Reports(ctx, id, student, latest)
}
