package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type fakeStore struct {
	StoreClient
	saves, deletes int
	deleteErr      error
	id             string
	saveErr        error
}

func (f *fakeStore) Save(_ context.Context, q SubmitRequest) (Submission, error) {
	f.saves++
	f.id = q.SubmissionID
	return Submission{ID: q.SubmissionID}, f.saveErr
}

func (f *fakeStore) Delete(context.Context, string) error { f.deletes++; return f.deleteErr }

type fakeAnalysis struct {
	AnalysisClient
	attempts, cancels              int
	validations, validateFailUntil int
	validateErr, cancelErr         error
	failUntil                      int
	success                        bool
}

func (f *fakeAnalysis) Assignment(context.Context, string) (Assignment, error) {
	f.validations++
	if f.validations <= f.validateFailUntil {
		return Assignment{}, &Failure{Kind: Unavailable, Code: "temporary_validation_failure"}
	}
	return Assignment{ID: "a"}, f.validateErr
}

func (f *fakeAnalysis) Analyze(_ context.Context, id string) (Report, error) {
	f.attempts++
	if f.attempts <= f.failUntil {
		return Report{}, &Failure{Kind: Unavailable, Code: "unavailable", Message: "temporary error"}
	}
	return Report{ID: "r", SubmissionID: id, Success: f.success}, nil
}

func (f *fakeAnalysis) Cancel(context.Context, string) error { f.cancels++; return f.cancelErr }

var req = SubmitRequest{StudentID: "s", AssignmentID: "a", FileName: "x"}

func TestSubmitRedIsReport(t *testing.T) {
	s := &fakeStore{}
	a := &fakeAnalysis{}
	r, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	if e != nil || r.Success || a.cancels != 0 || s.deletes != 0 {
		t.Fatalf("r=%#v err=%v", r, e)
	}
}

func TestRetry(t *testing.T) {
	s := &fakeStore{}
	a := &fakeAnalysis{failUntil: 2, success: true}
	r, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	if e != nil || !r.Success || s.saves != 1 || a.attempts != 3 || s.deletes != 0 {
		t.Fatalf("r=%#v err=%v store=%#v analyze=%#v", r, e, s, a)
	}
}

func TestCompensation(t *testing.T) {
	s := &fakeStore{}
	a := &fakeAnalysis{failUntil: 3}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	var f *Failure
	if !errors.As(e, &f) ||
		f.Code != "submission_cancelled" ||
		a.attempts != 3 ||
		a.cancels != 1 ||
		s.deletes != 1 {
		t.Fatalf("err=%v store=%#v analyze=%#v", e, s, a)
	}
}

func TestIncompleteCompensation(t *testing.T) {
	s := &fakeStore{deleteErr: errors.New("down")}
	a := &fakeAnalysis{failUntil: 3}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	var f *Failure
	if !errors.As(e, &f) ||
		f.Code != "compensation_incomplete" ||
		f.SubmissionID != s.id {
		t.Fatal(e)
	}
}

func TestAssignmentFirst(t *testing.T) {
	s := &fakeStore{}
	a := &fakeAnalysis{validateErr: &Failure{Kind: NotFound, Code: "not_found"}}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	if e == nil || s.saves != 0 || a.attempts != 0 || a.validations != 1 {
		t.Fatalf("err=%v", e)
	}
}

func TestStoreResponseLost(t *testing.T) {
	s := &fakeStore{saveErr: &Failure{Kind: Unavailable, Code: "lost"}}
	a := &fakeAnalysis{}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	var f *Failure
	if !errors.As(e, &f) ||
		f.Code != "submission_cancelled" ||
		f.SubmissionID != s.id ||
		s.id == "" ||
		s.saves != 3 ||
		s.deletes != 1 ||
		a.attempts != 0 ||
		a.cancels != 0 {
		t.Fatalf("err=%v store=%#v analyze=%#v", e, s, a)
	}
}

func TestDoNotDeleteWhenAnalysisCancellationUnconfirmed(t *testing.T) {
	s := &fakeStore{}
	a := &fakeAnalysis{failUntil: 3, cancelErr: &Failure{Kind: Unavailable, Code: "down"}}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	var f *Failure
	if !errors.As(e, &f) ||
		f.Code != "compensation_incomplete" ||
		a.cancels != 3 ||
		s.deletes != 0 {
		t.Fatalf("err=%v store=%#v analyze=%#v", e, s, a)
	}
}

func TestConflictDoesNotDeleteOtherSubmission(t *testing.T) {
	s := &fakeStore{saveErr: &Failure{Kind: Conflict, Code: "submission_conflict"}}
	a := &fakeAnalysis{}
	_, e := NewOrchestrator(s, a).Submit(context.Background(), req)
	var f *Failure
	if !errors.As(e, &f) ||
		f.Kind != Conflict ||
		s.saves != 1 ||
		s.deletes != 0 ||
		a.attempts != 0 {
		t.Fatalf("err=%v store=%#v analyze=%#v", e, s, a)
	}
}

func TestAssignmentValidationRetries(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &fakeStore{}
			a := &fakeAnalysis{validateFailUntil: n, success: true}
			r, e := NewOrchestrator(s, a).Submit(context.Background(), req)
			if n == 3 {
				if e == nil || s.saves != 0 || a.attempts != 0 || a.validations != 3 {
					t.Fatalf("err=%v store=%#v analysis=%#v", e, s, a)
				}
			} else if e != nil || !r.Success || s.saves != 1 || a.validations != n+1 {
				t.Fatalf("report=%v err=%v store=%#v analysis=%#v", r, e, s, a)
			}
		})
	}
}
