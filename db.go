package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
  id            BIGSERIAL PRIMARY KEY,
  email         TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL,
  password_hash TEXT,
  google_sub    TEXT UNIQUE,
  avatar_url    TEXT NOT NULL DEFAULT '',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS uploads (
  id            BIGSERIAL PRIMARY KEY,
  user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  book_title    TEXT NOT NULL,
  quiz_title    TEXT NOT NULL DEFAULT '',
  file_name     TEXT NOT NULL,
  file_path     TEXT NOT NULL,
  file_size     BIGINT NOT NULL,
  pages         INT NOT NULL DEFAULT 0,
  num_questions INT NOT NULL,
  status        TEXT NOT NULL CHECK (status IN ('processing','ready','failed')),
  error         TEXT NOT NULL DEFAULT '',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  ready_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS uploads_user ON uploads(user_id, created_at DESC);
CREATE TABLE IF NOT EXISTS questions (
  id          BIGSERIAL PRIMARY KEY,
  upload_id   BIGINT NOT NULL REFERENCES uploads(id) ON DELETE CASCADE,
  position    INT NOT NULL,
  prompt      TEXT NOT NULL,
  options     JSONB NOT NULL,
  answer      INT NOT NULL,
  explanation TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS questions_upload ON questions(upload_id, position);
CREATE TABLE IF NOT EXISTS attempts (
  id          BIGSERIAL PRIMARY KEY,
  upload_id   BIGINT NOT NULL REFERENCES uploads(id) ON DELETE CASCADE,
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  total       INT NOT NULL,
  correct     INT NOT NULL DEFAULT 0,
  answered    INT NOT NULL DEFAULT 0,
  started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS attempts_user ON attempts(user_id, started_at DESC);
CREATE TABLE IF NOT EXISTS answers (
  attempt_id  BIGINT NOT NULL REFERENCES attempts(id) ON DELETE CASCADE,
  question_id BIGINT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
  choice      INT NOT NULL,
  correct     BOOLEAN NOT NULL,
  PRIMARY KEY (attempt_id, question_id)
);

-- v2: one quiz per chapter; quizzes double as the durable generation queue
CREATE TABLE IF NOT EXISTS quizzes (
  id            BIGSERIAL PRIMARY KEY,
  upload_id     BIGINT NOT NULL REFERENCES uploads(id) ON DELETE CASCADE,
  position      INT NOT NULL,
  title         TEXT NOT NULL,
  auto_title    BOOLEAN NOT NULL DEFAULT false,
  page_from     INT NOT NULL,
  page_to       INT NOT NULL,
  source_text   TEXT NOT NULL,
  num_questions INT NOT NULL,
  status        TEXT NOT NULL CHECK (status IN ('queued','processing','ready','failed')),
  error         TEXT NOT NULL DEFAULT '',
  tries         INT NOT NULL DEFAULT 0,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  ready_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS quizzes_upload ON quizzes(upload_id, position);
CREATE INDEX IF NOT EXISTS quizzes_queue ON quizzes(status, id);
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS doc_type TEXT NOT NULL DEFAULT 'book';
-- answer times give active quiz time; rows from before this column stay NULL
ALTER TABLE answers ADD COLUMN IF NOT EXISTS answered_at TIMESTAMPTZ;
ALTER TABLE answers ALTER COLUMN answered_at SET DEFAULT now();
ALTER TABLE uploads DROP CONSTRAINT IF EXISTS uploads_status_check;
ALTER TABLE uploads ADD CONSTRAINT uploads_status_check CHECK (status IN ('splitting','processing','ready','failed'));
ALTER TABLE questions ADD COLUMN IF NOT EXISTS quiz_id BIGINT REFERENCES quizzes(id) ON DELETE CASCADE;
ALTER TABLE attempts ADD COLUMN IF NOT EXISTS quiz_id BIGINT REFERENCES quizzes(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS questions_quiz ON questions(quiz_id, position);
-- v1 whole-book quizzes: re-split those books into chapters
UPDATE uploads u SET status='splitting' WHERE status IN ('ready','processing') AND NOT EXISTS (SELECT 1 FROM quizzes q WHERE q.upload_id=u.id);
DELETE FROM attempts WHERE quiz_id IS NULL;
DELETE FROM questions WHERE quiz_id IS NULL;
`

func migrate(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, schema)
	return err
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, "Invalid request body.")
		return false
	}
	return true
}

// pathID parses the {id} route segment; 0 (never a real row) when it is not a number.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}
