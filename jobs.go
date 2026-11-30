package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// Background work lives in Postgres, so a restart loses nothing:
//   uploads.status='splitting'  -> find chapters, store their text as queued quizzes
//   quizzes.status='queued'     -> one LLM call writes that chapter's questions
// Workers claim rows with FOR UPDATE SKIP LOCKED, so several workers (or later
// several servers) never take the same job.

func (a *App) wakeWorkers() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *App) startWorkers(ctx context.Context, n int) error {
	// this process is the only worker: anything marked in flight died with the last one
	if _, err := a.db.Exec(ctx, `UPDATE quizzes SET status='queued' WHERE status='processing'`); err != nil {
		return err
	}
	if _, err := a.db.Exec(ctx, `UPDATE uploads SET claimed_at=NULL WHERE status='splitting'`); err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		go func() {
			for ctx.Err() == nil {
				if a.splitOne(ctx) || a.generateOne(ctx) {
					continue
				}
				select {
				case <-ctx.Done():
				case <-a.wake:
				case <-time.After(5 * time.Second):
				}
			}
		}()
	}
	return nil
}

// ---- stage 1: split a book into chapters ----

func (a *App) splitOne(ctx context.Context) bool {
	var id int64
	var path, title string
	err := a.db.QueryRow(ctx, `UPDATE uploads SET claimed_at=now() WHERE id=(
		SELECT id FROM uploads WHERE status='splitting' AND claimed_at IS NULL ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id,file_path,book_title`).Scan(&id, &path, &title)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			log.Printf("claim split: %v", err)
		}
		return false
	}
	fail := func(msg string, err error) {
		log.Printf("upload %d: %s: %v", id, msg, err)
		a.db.Exec(context.Background(), `UPDATE uploads SET status='failed', error=$2 WHERE id=$1`, id, msg)
	}
	jctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	pages := pdfPages(jctx, path)
	if pages == 0 {
		fail("Could not read this PDF. It may be damaged or password-protected.", nil)
		return true
	}
	kind, secs, err := splitDocument(jctx, path, a.maxChars)
	if err != nil {
		if ctx.Err() != nil { // shutting down: leave it for the next start
			return true
		}
		fail("Could not read this PDF. It may be damaged or password-protected.", err)
		return true
	}
	if len(secs) == 0 {
		fail("No readable text found. This PDF looks scanned (pages are images). Use a PDF where you can select the text.", nil)
		return true
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		return true // claim stays; startup clears it
	}
	defer tx.Rollback(ctx)
	for i, s := range secs {
		if _, err := tx.Exec(ctx, `INSERT INTO quizzes(upload_id,position,title,auto_title,page_from,page_to,source_text,num_questions,status)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'queued')`, id, i, s.Title, s.Auto, s.From, s.To, s.Text, questionCount(s.Text)); err != nil {
			fail("Could not save the sections.", err)
			return true
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE uploads SET status='processing', pages=$2, doc_type=$3 WHERE id=$1`, id, pages, kind); err != nil || tx.Commit(ctx) != nil {
		fail("Could not save the sections.", err)
		return true
	}
	for range secs {
		a.wakeWorkers()
	}
	return true
}

// ---- stage 2: one LLM call per chapter ----

func (a *App) generateOne(ctx context.Context) bool {
	var id, uploadID int64
	var title, text, book, kind string
	var n, from, to int
	var auto bool
	err := a.db.QueryRow(ctx, `UPDATE quizzes z SET status='processing', tries=tries+1 WHERE id=(
		SELECT id FROM quizzes WHERE status='queued' ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING z.id,z.upload_id,z.title,z.source_text,z.num_questions,z.auto_title,z.page_from,z.page_to,
		(SELECT book_title FROM uploads WHERE id=z.upload_id),(SELECT doc_type FROM uploads WHERE id=z.upload_id)`).Scan(&id, &uploadID, &title, &text, &n, &auto, &from, &to, &book, &kind)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			log.Printf("claim quiz: %v", err)
		}
		return false
	}
	defer a.refreshUpload(uploadID)
	fail := func(msg string, err error) {
		log.Printf("quiz %d: %s: %v", id, msg, err)
		a.db.Exec(context.Background(), `UPDATE quizzes SET status='failed', error=$2 WHERE id=$1`, id, msg)
	}
	jctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	quiz, err := a.llm.GenerateQuiz(jctx, book, kind, title, text, n)
	if err != nil {
		if ctx.Err() != nil {
			return true // shutting down: startup re-queues it
		}
		fail("The quiz for this section could not be written. Retry it.", err)
		return true
	}
	if auto {
		title = fmt.Sprintf("%s (pp. %d–%d)", quiz.Title, from, to)
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail("Could not save the quiz.", err)
		return true
	}
	defer tx.Rollback(ctx)
	for i, q := range quiz.Questions {
		if _, err := tx.Exec(ctx, `INSERT INTO questions(upload_id,quiz_id,position,prompt,options,answer,explanation) VALUES($1,$2,$3,$4,$5,$6,$7)`,
			uploadID, id, i, q.Prompt, q.Options, q.Answer, q.Explanation); err != nil {
			fail("Could not save the quiz.", err)
			return true
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE quizzes SET status='ready', title=$2, ready_at=now() WHERE id=$1`, id, title); err != nil || tx.Commit(ctx) != nil {
		fail("Could not save the quiz.", err)
	}
	return true
}

// refreshUpload derives the book's status from its chapters.
func (a *App) refreshUpload(id int64) {
	_, err := a.db.Exec(context.Background(), `UPDATE uploads u SET
		status = CASE WHEN EXISTS (SELECT 1 FROM quizzes WHERE upload_id=u.id AND status IN ('queued','processing')) THEN 'processing'
		              WHEN EXISTS (SELECT 1 FROM quizzes WHERE upload_id=u.id AND status='ready') THEN 'ready'
		              ELSE 'failed' END,
		error = CASE WHEN EXISTS (SELECT 1 FROM quizzes WHERE upload_id=u.id AND status IN ('queued','processing','ready')) THEN ''
		             ELSE 'No section quiz could be written. Retry them from the document page.' END,
		ready_at = CASE WHEN EXISTS (SELECT 1 FROM quizzes WHERE upload_id=u.id AND status='ready') THEN coalesce(u.ready_at, now()) END
		WHERE id=$1`, id)
	if err != nil {
		log.Printf("refresh upload %d: %v", id, err)
	}
}
