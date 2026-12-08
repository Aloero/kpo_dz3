package domain

import (
	"errors"
	"testing"
	"time"
)

func TestAssignmentAndReportInvariants(t *testing.T) {
	at := time.Now()
	a, e := NewAssignment("a", " homework ", "basic")
	if e != nil || a.Name() != "homework" {
		t.Fatal(a, e)
	}

	sub, e := NewSubmission("s", "student", "a", "file", at)
	if e != nil {
		t.Fatal(e)
	}

	details := []string{"checked"}
	r, e := NewReport("r", sub, a, Result{true, details}, at)
	if e != nil {
		t.Fatal(e)
	}

	details[0] = "changed"
	r.Details()[0] = "changed again"
	if r.Details()[0] != "checked" || r.Status() != "success" {
		t.Fatal("report mutation leaked")
	}

	other, _ := NewAssignment("other", "homework", "basic")
	if _, e = NewReport("r", sub, other, Result{true, details}, at); !errors.Is(e, ErrInvalid) {
		t.Fatal("accepted mismatched assignment", e)
	}
	if _, e = NewReport("r", sub, a, Result{}, at); !errors.Is(e, ErrInvalid) {
		t.Fatal("accepted missing details", e)
	}
	if _, e = NewAssignment("a", "  ", "basic"); !errors.Is(e, ErrInvalid) {
		t.Fatal("accepted empty name", e)
	}
}
