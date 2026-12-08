package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var ErrInvalid = errors.New("invalid submission")
var ErrNotFound = errors.New("submission or artifact not found")
var ErrCancelled = errors.New("submission cancelled")
var ErrConflict = errors.New("submission identifier already used for different content")

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

type Artifact struct {
	id, originalName string
	size             int64
}

func (a Artifact) ID() string           { return a.id }
func (a Artifact) OriginalName() string { return a.originalName }
func (a Artifact) Size() int64          { return a.size }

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
	student, assignment = strings.TrimSpace(student), strings.TrimSpace(assignment)
	if !ValidID(id) ||
		student == "" ||
		assignment == "" ||
		!ValidID(artifact) ||
		at.IsZero() {
		return Submission{}, ErrInvalid
	}
	return Submission{id, student, assignment, artifact, at}, nil
}

func NewArtifact(id, name string, size int64) (Artifact, error) {
	if !ValidID(id) || strings.TrimSpace(name) == "" || size < 0 {
		return Artifact{}, ErrInvalid
	}
	return Artifact{id, name, size}, nil
}
