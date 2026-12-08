CREATE TABLE IF NOT EXISTS assignments (
  id text PRIMARY KEY,
  name text NOT NULL,
  strategy_id text NOT NULL
);

CREATE TABLE IF NOT EXISTS analysis_operations (
  submission_id text PRIMARY KEY,
  cancelled boolean NOT NULL DEFAULT false
);

CREATE TABLE IF NOT EXISTS reports (
  id text PRIMARY KEY,
  submission_id text NOT NULL UNIQUE REFERENCES analysis_operations(submission_id),
  student_id text NOT NULL,
  assignment_id text NOT NULL REFERENCES assignments(id),
  strategy_id text NOT NULL,
  success boolean NOT NULL,
  details jsonb NOT NULL,
  submitted_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS reports_latest
  ON reports(assignment_id,student_id,submitted_at DESC,submission_id DESC);
