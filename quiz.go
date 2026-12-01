package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type AttemptView struct {
	ID         int64      `json:"id"`
	QuizID     int64      `json:"quizId"`
	UploadID   int64      `json:"uploadId"`
	BookTitle  string     `json:"bookTitle"`
	QuizTitle  string     `json:"quizTitle"`
	Total      int        `json:"total"`
	Correct    int        `json:"correct"`
	Answered   int        `json:"answered"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	ActiveSecs *int       `json:"activeSeconds"` // nil until finished
}

// idleCap: a gap between quiz steps longer than this counts as a break, not quiz time.
const idleCap = 300

// activeSecsSQL sums the gaps start -> each answer -> finish, each capped at idleCap,
// so leaving a quiz open overnight does not count. Attempts with answers recorded
// before answer times existed get min(clock time, idleCap per answered question).
var activeSecsSQL = fmt.Sprintf(`CASE WHEN a.finished_at IS NULL THEN NULL
	WHEN EXISTS (SELECT 1 FROM answers x WHERE x.attempt_id=a.id AND x.answered_at IS NULL)
	  THEN least(extract(epoch FROM a.finished_at-a.started_at), %[1]d*greatest(a.answered,1))::int
	ELSE (SELECT coalesce(sum(least(g, %[1]d)) FILTER (WHERE g IS NOT NULL),0)::int FROM (
	  SELECT extract(epoch FROM t - lag(t) OVER (ORDER BY t)) g FROM (
	    SELECT a.started_at t UNION ALL SELECT x.answered_at FROM answers x WHERE x.attempt_id=a.id UNION ALL SELECT a.finished_at) ts) gaps)
	END`, idleCap)

// QuestionView indexes options as displayed, which is shuffled per attempt.
type QuestionView struct {
	ID          int64    `json:"id"`
	Prompt      string   `json:"prompt"`
	Options     []string `json:"options"`
	Choice      *int     `json:"choice"`      // nil until answered
	Answer      *int     `json:"answer"`      // revealed only after answering
	Explanation string   `json:"explanation"` // revealed only after answering
}

var attemptCols = `a.id,a.quiz_id,a.upload_id,u.book_title,z.title,a.total,a.correct,a.answered,a.started_at,a.finished_at,` + activeSecsSQL

const attemptFrom = ` FROM attempts a JOIN quizzes z ON z.id=a.quiz_id JOIN uploads u ON u.id=a.upload_id`

func scanAttempt(row pgx.Row) (AttemptView, error) {
	var v AttemptView
	err := row.Scan(&v.ID, &v.QuizID, &v.UploadID, &v.BookTitle, &v.QuizTitle, &v.Total, &v.Correct, &v.Answered, &v.StartedAt, &v.FinishedAt, &v.ActiveSecs)
	return v, err
}

// handleStartAttempt resumes the unfinished attempt for this chapter quiz, or starts a new one.
func (a *App) handleStartAttempt(w http.ResponseWriter, r *http.Request, u *User) {
	ctx := r.Context()
	var uploadID int64
	var status string
	var total int
	err := a.db.QueryRow(ctx, `SELECT z.upload_id,z.status,(SELECT count(*) FROM questions WHERE quiz_id=z.id)
		FROM quizzes z JOIN uploads u ON u.id=z.upload_id WHERE z.id=$1 AND u.user_id=$2`, pathID(r), u.ID).Scan(&uploadID, &status, &total)
	if err != nil {
		writeErr(w, 404, "Quiz not found.")
		return
	}
	if status != "ready" || total == 0 {
		writeErr(w, 409, "This quiz is not ready yet.")
		return
	}
	var id int64
	err = a.db.QueryRow(ctx, `SELECT id FROM attempts WHERE quiz_id=$1 AND user_id=$2 AND finished_at IS NULL ORDER BY started_at DESC LIMIT 1`,
		pathID(r), u.ID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = a.db.QueryRow(ctx, `INSERT INTO attempts(upload_id,quiz_id,user_id,total) VALUES($1,$2,$3,$4) RETURNING id`,
			uploadID, pathID(r), u.ID, total).Scan(&id)
	}
	if err != nil {
		writeErr(w, 500, "Could not start the quiz.")
		return
	}
	writeJSON(w, 200, map[string]int64{"id": id})
}

func (a *App) handleListAttempts(w http.ResponseWriter, r *http.Request, u *User) {
	rows, err := a.db.Query(r.Context(), `SELECT `+attemptCols+attemptFrom+` WHERE a.user_id=$1 ORDER BY a.started_at DESC`, u.ID)
	if err != nil {
		writeErr(w, 500, "Could not load quiz history.")
		return
	}
	defer rows.Close()
	list := []AttemptView{}
	for rows.Next() {
		v, err := scanAttempt(rows)
		if err != nil {
			writeErr(w, 500, "Could not load quiz history.")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, 200, list)
}

func (a *App) handleGetAttempt(w http.ResponseWriter, r *http.Request, u *User) {
	ctx := r.Context()
	att, err := scanAttempt(a.db.QueryRow(ctx, `SELECT `+attemptCols+attemptFrom+` WHERE a.id=$1 AND a.user_id=$2`, pathID(r), u.ID))
	if err != nil {
		writeErr(w, 404, "Quiz attempt not found.")
		return
	}
	rows, err := a.db.Query(ctx, `SELECT q.id,q.prompt,q.options,q.answer,q.explanation,ans.choice
		FROM questions q LEFT JOIN answers ans ON ans.question_id=q.id AND ans.attempt_id=$1
		WHERE q.quiz_id=$2 ORDER BY q.position`, att.ID, att.QuizID)
	if err != nil {
		writeErr(w, 500, "Could not load the questions.")
		return
	}
	defer rows.Close()
	qs := []QuestionView{}
	for rows.Next() {
		var q QuestionView
		var answer int
		var stored []string
		var choice *int
		if err := rows.Scan(&q.ID, &q.Prompt, &stored, &answer, &q.Explanation, &choice); err != nil {
			writeErr(w, 500, "Could not load the questions.")
			return
		}
		order := optionOrder(att.ID, q.ID, len(stored))
		for _, s := range order {
			q.Options = append(q.Options, stored[s])
		}
		if choice != nil {
			c := displayIndex(order, *choice)
			q.Choice = &c
		}
		if choice != nil || att.FinishedAt != nil {
			ans := displayIndex(order, answer)
			q.Answer = &ans
		} else {
			q.Explanation = ""
		}
		qs = append(qs, q)
	}
	// an unfinished retake of the same quiz, so a review page can offer "Continue"
	var open *int64
	a.db.QueryRow(ctx, `SELECT id FROM attempts WHERE quiz_id=$1 AND user_id=$2 AND finished_at IS NULL AND id<>$3 ORDER BY started_at DESC LIMIT 1`,
		att.QuizID, u.ID, att.ID).Scan(&open)
	writeJSON(w, 200, map[string]any{"attempt": att, "questions": qs, "openAttempt": open})
}

func (a *App) handleAnswer(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		QuestionID int64 `json:"questionId"`
		Choice     int   `json:"choice"` // display position
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		writeErr(w, 500, "Could not save your answer.")
		return
	}
	defer tx.Rollback(ctx)
	var answer int
	var explanation string
	var options []string
	attemptID := pathID(r)
	// FOR UPDATE on the attempt serialises answers to it, keeping the counters exact
	err = tx.QueryRow(ctx, `SELECT q.answer,q.explanation,q.options FROM attempts a JOIN questions q ON q.quiz_id=a.quiz_id
		WHERE a.id=$1 AND a.user_id=$2 AND a.finished_at IS NULL AND q.id=$3 FOR UPDATE OF a`, attemptID, u.ID, in.QuestionID).Scan(&answer, &explanation, &options)
	if err != nil {
		writeErr(w, 404, "This question is not part of an open quiz.")
		return
	}
	if in.Choice < 0 || in.Choice >= len(options) {
		writeErr(w, 400, "Pick one of the options.")
		return
	}
	order := optionOrder(attemptID, in.QuestionID, len(options))
	stored := order[in.Choice]
	correct := stored == answer
	tag, err := tx.Exec(ctx, `INSERT INTO answers(attempt_id,question_id,choice,correct) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
		attemptID, in.QuestionID, stored, correct)
	if err != nil {
		writeErr(w, 500, "Could not save your answer.")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, 409, "You already answered this question.")
		return
	}
	inc := 0
	if correct {
		inc = 1
	}
	var nCorrect, nAnswered int
	if err := tx.QueryRow(ctx, `UPDATE attempts SET answered=answered+1, correct=correct+$2 WHERE id=$1 RETURNING correct,answered`,
		attemptID, inc).Scan(&nCorrect, &nAnswered); err != nil || tx.Commit(ctx) != nil {
		writeErr(w, 500, "Could not save your answer.")
		return
	}
	writeJSON(w, 200, map[string]any{"correct": correct, "answer": displayIndex(order, answer), "explanation": explanation, "score": nCorrect, "answered": nAnswered})
}

func (a *App) handleFinish(w http.ResponseWriter, r *http.Request, u *User) {
	ctx := r.Context()
	if _, err := a.db.Exec(ctx, `UPDATE attempts SET finished_at=now() WHERE id=$1 AND user_id=$2 AND finished_at IS NULL`, pathID(r), u.ID); err != nil {
		writeErr(w, 500, "Could not finish the quiz.")
		return
	}
	att, err := scanAttempt(a.db.QueryRow(ctx, `SELECT `+attemptCols+attemptFrom+` WHERE a.id=$1 AND a.user_id=$2`, pathID(r), u.ID))
	if err != nil {
		writeErr(w, 404, "Quiz attempt not found.")
		return
	}
	writeJSON(w, 200, att)
}
