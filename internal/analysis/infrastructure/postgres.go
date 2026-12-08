package infrastructure

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"time"
	"vishbuild/internal/analysis/domain"
)

//go:embed schema.sql
var schema string

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) (*Postgres, error) { _, e := db.Exec(schema); return &Postgres{db}, e }

func (p *Postgres) CreateAssignment(ctx context.Context, a domain.Assignment) error {
	_, e := p.db.ExecContext(ctx,
		"INSERT INTO assignments VALUES($1,$2,$3)",
		a.ID(), a.Name(), a.StrategyID())
	return e
}

func scanAssignment(row scanner) (domain.Assignment, error) {
	var id, name, strategy string
	e := row.Scan(&id, &name, &strategy)
	if e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			e = domain.ErrNotFound
		}
		return domain.Assignment{}, e
	}
	return domain.NewAssignment(id, name, strategy)
}

func (p *Postgres) Assignment(ctx context.Context, id string) (domain.Assignment, error) {
	return scanAssignment(p.db.QueryRowContext(ctx,
		"SELECT id,name,strategy_id FROM assignments WHERE id=$1",
		id))
}

func (p *Postgres) Assignments(ctx context.Context) ([]domain.Assignment, error) {
	rows, e := p.db.QueryContext(ctx,
		"SELECT id,name,strategy_id FROM assignments ORDER BY name,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()

	out := []domain.Assignment{}
	for rows.Next() {
		a, e := scanAssignment(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, a)
	}

	return out, rows.Err()
}

const cols = "id,submission_id,student_id,assignment_id,strategy_id,success,details,submitted_at,created_at"

type scanner interface{ Scan(...any) error }

func scan(row scanner) (domain.Report, error) {
	var id, submission, student, assignment, strategy string
	var success bool
	var submitted, created time.Time
	var b []byte
	var details []string

	if e := row.Scan(&id, &submission, &student, &assignment, &strategy,
		&success, &b, &submitted, &created); e != nil {
		return domain.Report{}, e
	}
	if e := json.Unmarshal(b, &details); e != nil {
		return domain.Report{}, e
	}

	return domain.RestoreReport(id, submission, student, assignment, strategy,
		success, details, submitted, created)
}

func (p *Postgres) FindReport(ctx context.Context, id string) (*domain.Report, error) {
	r, e := scan(p.db.QueryRowContext(ctx,
		"SELECT "+cols+" FROM reports WHERE submission_id=$1", id))
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	return &r, nil
}

func lock(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	if _, e := tx.ExecContext(ctx,
		"INSERT INTO analysis_operations(submission_id) VALUES($1) ON CONFLICT DO NOTHING",
		id); e != nil {
		return false, e
	}

	var cancelled bool
	e := tx.QueryRowContext(ctx,
		"SELECT cancelled FROM analysis_operations WHERE submission_id=$1 FOR UPDATE",
		id).Scan(&cancelled)
	return cancelled, e
}

func (p *Postgres) SaveIfActive(ctx context.Context, r domain.Report) (domain.Report, error) {
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return domain.Report{}, e
	}
	defer tx.Rollback()
	cancelled, e := lock(ctx, tx, r.SubmissionID())
	if e != nil {
		return domain.Report{}, e
	}
	if cancelled {
		return domain.Report{}, domain.ErrCancelled
	}

	b, e := json.Marshal(r.Details())
	if e != nil {
		return domain.Report{}, e
	}

	_, e = tx.ExecContext(ctx,
		"INSERT INTO reports("+cols+
			") VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(submission_id) DO NOTHING",
		r.ID(), r.SubmissionID(), r.StudentID(), r.AssignmentID(),
		r.StrategyID(), r.Success(), string(b), r.SubmittedAt(), r.CreatedAt())
	if e != nil {
		return domain.Report{}, e
	}

	saved, e := scan(tx.QueryRowContext(ctx,
		"SELECT "+cols+" FROM reports WHERE submission_id=$1",
		r.SubmissionID()))
	if e != nil {
		return domain.Report{}, e
	}

	if e = tx.Commit(); e != nil {
		return domain.Report{}, e
	}
	return saved, nil
}

func (p *Postgres) Cancel(ctx context.Context, id string) error {
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = lock(ctx, tx, id); e != nil {
		return e
	}

	if _, e = tx.ExecContext(ctx,
		"UPDATE analysis_operations SET cancelled=true WHERE submission_id=$1",
		id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx,
		"DELETE FROM reports WHERE submission_id=$1",
		id); e != nil {
		return e
	}

	return tx.Commit()
}

func (p *Postgres) Report(ctx context.Context, id string) (domain.Report, error) {
	r, e := scan(p.db.QueryRowContext(ctx,
		"SELECT "+cols+" FROM reports WHERE id=$1", id))
	if errors.Is(e, sql.ErrNoRows) {
		e = domain.ErrNotFound
	}
	return r, e
}

func (p *Postgres) Reports(ctx context.Context, a, student string, latest bool) ([]domain.Report,
	error) {
	q := "SELECT " + cols + " FROM reports WHERE assignment_id=$1 AND ($2='' OR student_id=$2) ORDER BY submitted_at DESC,submission_id DESC"
	if latest {
		q = "SELECT DISTINCT ON(student_id) " + cols + " FROM reports WHERE assignment_id=$1 AND ($2='' OR student_id=$2) ORDER BY student_id,submitted_at DESC,submission_id DESC"
	}

	rows, e := p.db.QueryContext(ctx, q, a, student)
	if e != nil {
		return nil, e
	}
	defer rows.Close()

	out := []domain.Report{}
	for rows.Next() {
		r, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}

	return out, rows.Err()
}
