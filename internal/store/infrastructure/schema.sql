CREATE TABLE IF NOT EXISTS artifacts (
  id text PRIMARY KEY,
  original_name text NOT NULL,
  size bigint NOT NULL CHECK(size>=0)
);

CREATE TABLE IF NOT EXISTS submissions (
  id text PRIMARY KEY,
  student_id text NOT NULL,
  assignment_id text NOT NULL,
  artifact_id text NOT NULL UNIQUE REFERENCES artifacts(id),
  submitted_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS submissions_assignment_student
  ON submissions(assignment_id,student_id,submitted_at);

CREATE TABLE IF NOT EXISTS store_operations (
  submission_id text PRIMARY KEY,
  artifact_id text NOT NULL,
  fingerprint text NOT NULL DEFAULT '',
  cancelled boolean NOT NULL DEFAULT false
);

INSERT INTO store_operations(submission_id,artifact_id)
  SELECT id,artifact_id FROM submissions ON CONFLICT DO NOTHING;
