package infrastructure

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"
	"vishbuild/internal/store/domain"
)

//go:embed schema.sql
var schema string

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) (*Postgres, error) { _, e := db.Exec(schema); return &Postgres{db}, e }

type scanner interface{ Scan(...any) error }

const subCols = "id,student_id,assignment_id,artifact_id,submitted_at"

func scanSubmission(row scanner) (domain.Submission, error) {
	var id, student, assignment, artifact string
	var at time.Time
	if e := row.Scan(&id, &student, &assignment, &artifact, &at); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			e = domain.ErrNotFound
		}
		return domain.Submission{}, e
	}
	return domain.NewSubmission(id, student, assignment, artifact, at)
}

func lock(ctx context.Context, tx *sql.Tx, id string) (artifact, fingerprint string,
	cancelled bool, e error) {
	if _, e = tx.ExecContext(ctx,
		"INSERT INTO store_operations(submission_id,artifact_id) VALUES($1,$1) ON CONFLICT DO NOTHING",
		id); e != nil {
		return
	}

	e = tx.QueryRowContext(ctx,
		"SELECT artifact_id,fingerprint,cancelled FROM store_operations WHERE submission_id=$1 FOR UPDATE",
		id).Scan(&artifact, &fingerprint, &cancelled)
	return
}

func (p *Postgres) Save(ctx context.Context, s domain.Submission, a domain.Artifact,
	fingerprint string, write func() error) (domain.Submission, error) {
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return domain.Submission{}, e
	}
	defer tx.Rollback()

	_, storedFingerprint, cancelled, e := lock(ctx, tx, s.ID())
	if e != nil {
		return domain.Submission{}, e
	}
	if cancelled {
		return domain.Submission{}, domain.ErrCancelled
	}

	existing, e := scanSubmission(tx.QueryRowContext(ctx,
		"SELECT "+subCols+" FROM submissions WHERE id=$1",
		s.ID()))
	if e == nil {
		if storedFingerprint != fingerprint {
			return domain.Submission{}, domain.ErrConflict
		}
		return existing, tx.Commit()
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.Submission{}, e
	}

	if e = write(); e != nil {
		return domain.Submission{}, e
	}
	if _, e = tx.ExecContext(ctx,
		"INSERT INTO artifacts(id,original_name,size) VALUES($1,$2,$3)",
		a.ID(), a.OriginalName(), a.Size()); e != nil {
		return domain.Submission{}, e
	}
	if _, e = tx.ExecContext(ctx,
		"INSERT INTO submissions("+subCols+") VALUES($1,$2,$3,$4,$5)",
		s.ID(), s.StudentID(), s.AssignmentID(), s.ArtifactID(), s.SubmittedAt()); e != nil {
		return domain.Submission{}, e
	}
	if _, e = tx.ExecContext(ctx,
		"UPDATE store_operations SET fingerprint=$2 WHERE submission_id=$1",
		s.ID(), fingerprint); e != nil {
		return domain.Submission{}, e
	}

	if e = tx.Commit(); e != nil {
		return domain.Submission{}, e
	}
	return s, nil
}

func (p *Postgres) Submission(ctx context.Context, id string) (domain.Submission, error) {
	return scanSubmission(p.db.QueryRowContext(ctx,
		"SELECT "+subCols+" FROM submissions WHERE id=$1", id))
}

func (p *Postgres) Artifact(ctx context.Context, id string) (domain.Artifact, error) {
	var name string
	var size int64
	e := p.db.QueryRowContext(ctx,
		"SELECT original_name,size FROM artifacts WHERE id=$1",
		id).Scan(&name, &size)
	if e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			e = domain.ErrNotFound
		}
		return domain.Artifact{}, e
	}
	return domain.NewArtifact(id, name, size)
}

func (p *Postgres) Cancel(ctx context.Context, id string, remove func(string) error) error {
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()

	aid, _, _, e := lock(ctx, tx, id)
	if e != nil {
		return e
	}

	if _, e = tx.ExecContext(ctx,
		"UPDATE store_operations SET cancelled=true WHERE submission_id=$1",
		id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx,
		"DELETE FROM submissions WHERE id=$1",
		id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx,
		"DELETE FROM artifacts WHERE id=$1",
		aid); e != nil {
		return e
	}

	if e = tx.Commit(); e != nil {
		return e
	}

	if e = remove(aid); e != nil {
		return fmt.Errorf("file cleanup failed: %w", e)
	}
	return nil
}
