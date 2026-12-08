package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalid = errors.New("invalid assignment or submission")
var ErrNotFound = errors.New("assignment or report not found")
var ErrCancelled = errors.New("submission analysis cancelled")

type Assignment struct{ id, name, strategyID string }

func (a Assignment) ID() string         { return a.id }
func (a Assignment) Name() string       { return a.name }
func (a Assignment) StrategyID() string { return a.strategyID }

func NewAssignment(id, name, strategy string) (Assignment, error) {
	name = strings.TrimSpace(name)
	if id == "" || name == "" || strategy == "" {
		return Assignment{}, ErrInvalid
	}
	return Assignment{id, name, strategy}, nil
}

type Submission struct {
	id, studentID, assignmentID, artifactID string
	submittedAt                             time.Time
}

func (s Submission) ID() string             { return s.id }
func (s Submission) StudentID() string      { return s.studentID }
func (s Submission) AssignmentID() string   { return s.assignmentID }
func (s Submission) ArtifactID() string     { return s.artifactID }
func (s Submission) SubmittedAt() time.Time { return s.submittedAt }

func NewSubmission(id, student, assignment, artifact string, at time.Time) (Submission, error) {
	if id == "" ||
		strings.TrimSpace(student) == "" ||
		assignment == "" ||
		artifact == "" ||
		at.IsZero() {
		return Submission{}, ErrInvalid
	}
	return Submission{id, student, assignment, artifact, at}, nil
}

type Result struct {
	Success bool
	Details []string
}

type Report struct {
	id, submissionID, studentID, assignmentID, strategyID string
	success                                               bool
	details                                               []string
	submittedAt, createdAt                                time.Time
}

func (r Report) ID() string           { return r.id }
func (r Report) SubmissionID() string { return r.submissionID }
func (r Report) StudentID() string    { return r.studentID }
func (r Report) AssignmentID() string { return r.assignmentID }
func (r Report) StrategyID() string   { return r.strategyID }
func (r Report) Success() bool        { return r.success }

func (r Report) Details() []string      { return append([]string(nil), r.details...) }
func (r Report) SubmittedAt() time.Time { return r.submittedAt }
func (r Report) CreatedAt() time.Time   { return r.createdAt }

func NewReport(id string, s Submission, a Assignment, r Result, at time.Time) (Report, error) {
	if s.AssignmentID() != a.ID() {
		return Report{}, ErrInvalid
	}
	return RestoreReport(id, s.ID(), s.StudentID(), a.ID(), a.StrategyID(),
		r.Success, r.Details, s.SubmittedAt(), at)
}

func RestoreReport(id, submission, student, assignment, strategy string,
	success bool,
	details []string,
	submitted, created time.Time) (Report, error) {
	if id == "" ||
		submission == "" ||
		strings.TrimSpace(student) == "" ||
		assignment == "" ||
		strategy == "" ||
		submitted.IsZero() ||
		created.IsZero() ||
		len(details) == 0 {
		return Report{}, ErrInvalid
	}

	for _, detail := range details {
		if strings.TrimSpace(detail) == "" {
			return Report{}, ErrInvalid
		}
	}

	return Report{id, submission, student, assignment, strategy, success,
		append([]string(nil), details...), submitted, created}, nil
}

func (r Report) Status() string {
	if r.Success() {
		return "success"
	}
	return "failed"
}
