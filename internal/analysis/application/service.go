package application

import (
	"context"
	"fmt"
	"sort"
	"time"
	"vishbuild/internal/analysis/domain"
)

type Repository interface {
	CreateAssignment(context.Context, domain.Assignment) error
	Assignment(context.Context, string) (domain.Assignment, error)
	Assignments(context.Context) ([]domain.Assignment, error)
	FindReport(context.Context, string) (*domain.Report, error)
	SaveIfActive(context.Context, domain.Report) (domain.Report, error)
	Cancel(context.Context, string) error
	Report(context.Context, string) (domain.Report, error)
	Reports(context.Context, string, string, bool) ([]domain.Report, error)
}

type StoreClient interface {
	Submission(context.Context, string) (domain.Submission, error)
	File(context.Context, string) ([]byte, error)
}

type IDGenerator func() (string, error)

type Registry struct {
	strategies map[string]domain.BuildStrategy
}

func NewRegistry(strategies []domain.BuildStrategy) (*Registry, error) {
	r := &Registry{map[string]domain.BuildStrategy{}}
	for _, s := range strategies {
		if s.ID() == "" || r.strategies[s.ID()] != nil {
			return nil, fmt.Errorf("invalid or duplicate strategy %q", s.ID())
		}
		r.strategies[s.ID()] = s
	}
	return r, nil
}

func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.strategies))
	for k := range r.strategies {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

type Service struct {
	repo     Repository
	store    StoreClient
	registry *Registry
	id       IDGenerator
}

func NewService(repo Repository, store StoreClient, registry *Registry, id IDGenerator) *Service {
	return &Service{repo, store, registry, id}
}

func (s *Service) Strategies() []string { return s.registry.IDs() }

func (s *Service) CreateAssignment(ctx context.Context, name, strategy string) (domain.Assignment,
	error) {
	if s.registry.strategies[strategy] == nil {
		return domain.Assignment{}, domain.ErrInvalid
	}
	id, e := s.id()
	if e != nil {
		return domain.Assignment{}, e
	}
	a, e := domain.NewAssignment(id, name, strategy)
	if e != nil {
		return a, e
	}
	return a, s.repo.CreateAssignment(ctx, a)
}

func (s *Service) Assignment(ctx context.Context, id string) (domain.Assignment, error) {
	return s.repo.Assignment(ctx, id)
}

func (s *Service) Assignments(ctx context.Context) ([]domain.Assignment, error) {
	return s.repo.Assignments(ctx)
}

func (s *Service) Analyze(ctx context.Context, submissionID string) (domain.Report, error) {
	if submissionID == "" {
		return domain.Report{}, domain.ErrInvalid
	}

	old, e := s.repo.FindReport(ctx, submissionID)
	if e != nil {
		return domain.Report{}, e
	}
	if old != nil {
		return *old, nil
	}

	sub, e := s.store.Submission(ctx, submissionID)
	if e != nil {
		return domain.Report{}, e
	}

	a, e := s.repo.Assignment(ctx, sub.AssignmentID())
	if e != nil {
		return domain.Report{}, e
	}

	strategy := s.registry.strategies[a.StrategyID()]
	if strategy == nil {
		return domain.Report{}, fmt.Errorf("strategy %q not registered", a.StrategyID())
	}

	b, e := s.store.File(ctx, sub.ArtifactID())
	if e != nil {
		return domain.Report{}, e
	}

	id, e := s.id()
	if e != nil {
		return domain.Report{}, e
	}

	report, e := domain.NewReport(id, sub, a, strategy.Analyze(b), time.Now().UTC())
	if e != nil {
		return report, e
	}

	return s.repo.SaveIfActive(ctx, report)
}

func (s *Service) Cancel(ctx context.Context, id string) error { return s.repo.Cancel(ctx, id) }

func (s *Service) Report(ctx context.Context, id string) (domain.Report, error) {
	return s.repo.Report(ctx, id)
}

func (s *Service) Reports(ctx context.Context, assignment, student string,
	latest bool) ([]domain.Report, error) {
	if _, e := s.repo.Assignment(ctx, assignment); e != nil {
		return nil, e
	}
	return s.repo.Reports(ctx, assignment, student, latest)
}
