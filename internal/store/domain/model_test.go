package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSubmissionAndArtifactInvariants(t *testing.T) {
	id := strings.Repeat("a", 32)
	at := time.Now()
	s, e := NewSubmission(id, " student ", " assignment ", id, at)
	if e != nil || s.StudentID() != "student" || s.AssignmentID() != "assignment" {
		t.Fatal(s, e)
	}

	if _, e = NewSubmission(id, " ", "assignment", id, at); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e = NewSubmission(id, "student", "assignment", id, time.Time{}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}

	if _, e = NewArtifact("../file", "x", 1); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e = NewArtifact(id, "x", -1); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if a, e := NewArtifact(id, "empty", 0); e != nil || a.Size() != 0 {
		t.Fatal(a, e)
	}
}
