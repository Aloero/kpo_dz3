package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
	"vishbuild/internal/store/domain"
)

type Repository interface {
	Save(context.Context, domain.Submission, domain.Artifact,
		string, func() error) (domain.Submission, error)
	Submission(context.Context, string) (domain.Submission, error)
	Artifact(context.Context, string) (domain.Artifact, error)
	Cancel(context.Context, string, func(string) error) error
}

type FileStorage interface {
	Save(string, []byte) error
	Read(string) ([]byte, error)
	Delete(string) error
}

type Service struct {
	repo       Repository
	files      FileStorage
	operations operationLocks
}

func NewService(repo Repository, files FileStorage) *Service {
	return &Service{repo: repo, files: files}
}

func (s *Service) Save(ctx context.Context, id, student, assignment, name string,
	content []byte) (domain.Submission, error) {
	a, e := domain.NewArtifact(id, name, int64(len(content)))
	if e != nil {
		return domain.Submission{}, e
	}
	sub, e := domain.NewSubmission(id, student, assignment, a.ID(),
		time.Now().UTC().Truncate(time.Microsecond))
	if e != nil {
		return domain.Submission{}, e
	}

	metadata, e := json.Marshal([]string{
		sub.StudentID(),
		sub.AssignmentID(),
		a.OriginalName()})
	if e != nil {
		return domain.Submission{}, e
	}
	h := sha256.New()
	h.Write(metadata)
	h.Write(content)
	fingerprint := hex.EncodeToString(h.Sum(nil))

	if e = ctx.Err(); e != nil {
		return domain.Submission{}, e
	}
	opCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	release, e := s.operations.acquire(opCtx, id)
	if e != nil {
		return domain.Submission{}, e
	}
	defer release()

	return s.repo.Save(opCtx, sub, a, fingerprint,
		func() error { return s.files.Save(a.ID(), content) })
}

func (s *Service) Submission(ctx context.Context, id string) (domain.Submission, error) {
	return s.repo.Submission(ctx, id)
}

func (s *Service) File(ctx context.Context, id string) ([]byte, error) {
	a, e := s.repo.Artifact(ctx, id)
	if e != nil {
		return nil, e
	}
	return s.files.Read(a.ID())
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if !domain.ValidID(id) {
		return domain.ErrInvalid
	}

	opCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	release, e := s.operations.acquire(opCtx, id)
	if e != nil {
		return e
	}
	defer release()
	return s.repo.Cancel(opCtx, id, s.files.Delete)
}
