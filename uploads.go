package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxUpload = 50 << 20

type UploadView struct {
	ID             int64      `json:"id"`
	BookTitle      string     `json:"bookTitle"`
	DocType        string     `json:"docType"` // book | paper | report
	FileName       string     `json:"fileName"`
	FileSize       int64      `json:"fileSize"`
	Pages          int        `json:"pages"`
	Status         string     `json:"status"` // processing | ready | failed
	Error          string     `json:"error"`
	CreatedAt      time.Time  `json:"createdAt"`
	ReadyAt        *time.Time `json:"readyAt"`
	Chapters       int        `json:"chapters"`
	ChaptersReady  int        `json:"chaptersReady"`
	ChaptersFailed int        `json:"chaptersFailed"`
	NumQuestions   int        `json:"numQuestions"`
	Taken          int        `json:"timesTaken"`
}

type ChapterView struct {
	ID           int64  `json:"id"`
	Position     int    `json:"position"`
	Title        string `json:"title"`
	PageFrom     int    `json:"pageFrom"`
	PageTo       int    `json:"pageTo"`
	NumQuestions int    `json:"numQuestions"`
	Status       string `json:"status"` // queued | processing | ready | failed
	Error        string `json:"error"`
	Taken        int    `json:"timesTaken"`
	BestScore    *int   `json:"bestScore"`
	LastScore    *int   `json:"lastScore"`
	OpenAttempt  *int64 `json:"openAttempt"` // unfinished attempt to continue
	LastAttempt  *int64 `json:"lastAttempt"` // latest finished attempt, for review
}

// splitting is an internal stage; the UI only knows processing/ready/failed
const uploadSelect = `SELECT u.id,u.book_title,u.doc_type,u.file_name,u.file_size,u.pages,
	CASE WHEN u.status='splitting' THEN 'processing' ELSE u.status END,u.error,u.created_at,u.ready_at,
	(SELECT count(*) FROM quizzes z WHERE z.upload_id=u.id),
	(SELECT count(*) FROM quizzes z WHERE z.upload_id=u.id AND z.status='ready'),
	(SELECT count(*) FROM quizzes z WHERE z.upload_id=u.id AND z.status='failed'),
	(SELECT count(*) FROM questions q WHERE q.upload_id=u.id),
	(SELECT count(*) FROM attempts a WHERE a.upload_id=u.id AND a.finished_at IS NOT NULL)
	FROM uploads u`

func scanUpload(row interface{ Scan(...any) error }) (UploadView, error) {
	var v UploadView
	err := row.Scan(&v.ID, &v.BookTitle, &v.DocType, &v.FileName, &v.FileSize, &v.Pages, &v.Status, &v.Error, &v.CreatedAt, &v.ReadyAt,
		&v.Chapters, &v.ChaptersReady, &v.ChaptersFailed, &v.NumQuestions, &v.Taken)
	return v, err
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request, u *User) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, 400, "Upload a PDF up to 50 MB.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "Choose a PDF to upload.")
		return
	}
	defer f.Close()
	head := make([]byte, 5)
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "%PDF-" {
		writeErr(w, 400, "That file is not a PDF.")
		return
	}
	title := strings.TrimSpace(r.FormValue("bookTitle"))
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename))
	}
	if len(title) > 200 {
		title = title[:200]
	}

	path := filepath.Join(a.uploadDir, randToken()+".pdf")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		writeErr(w, 500, "Could not save the file.")
		return
	}
	size, err := io.Copy(out, io.MultiReader(bytes.NewReader(head), f))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		writeErr(w, 500, "Could not save the file.")
		return
	}

	var id int64
	// num_questions is legacy (v1); chapter quizzes size themselves
	err = a.db.QueryRow(r.Context(), `INSERT INTO uploads(user_id,book_title,file_name,file_path,file_size,num_questions,status)
		VALUES($1,$2,$3,$4,$5,0,'splitting') RETURNING id`, u.ID, title, filepath.Base(hdr.Filename), path, size).Scan(&id)
	if err != nil {
		os.Remove(path)
		writeErr(w, 500, "Could not save the upload.")
		return
	}
	a.wakeWorkers()
	writeJSON(w, 202, map[string]int64{"id": id})
}

func (a *App) handleListUploads(w http.ResponseWriter, r *http.Request, u *User) {
	rows, err := a.db.Query(r.Context(), uploadSelect+` WHERE u.user_id=$1 ORDER BY u.created_at DESC`, u.ID)
	if err != nil {
		writeErr(w, 500, "Could not load uploads.")
		return
	}
	defer rows.Close()
	list := []UploadView{}
	for rows.Next() {
		v, err := scanUpload(rows)
		if err != nil {
			writeErr(w, 500, "Could not load uploads.")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, 200, list)
}

// handleGetUpload returns the book and its chapter quizzes.
func (a *App) handleGetUpload(w http.ResponseWriter, r *http.Request, u *User) {
	ctx := r.Context()
	v, err := scanUpload(a.db.QueryRow(ctx, uploadSelect+` WHERE u.id=$1 AND u.user_id=$2`, pathID(r), u.ID))
	if err != nil {
		writeErr(w, 404, "Book not found.")
		return
	}
	rows, err := a.db.Query(ctx, `SELECT z.id,z.position,z.title,z.page_from,z.page_to,
		CASE WHEN z.status='ready' THEN (SELECT count(*) FROM questions q WHERE q.quiz_id=z.id) ELSE z.num_questions END,
		z.status,z.error,
		(SELECT count(*) FROM attempts a WHERE a.quiz_id=z.id AND a.finished_at IS NOT NULL),
		(SELECT max(100*a.correct/NULLIF(a.total,0)) FROM attempts a WHERE a.quiz_id=z.id AND a.finished_at IS NOT NULL),
		(SELECT 100*a.correct/NULLIF(a.total,0) FROM attempts a WHERE a.quiz_id=z.id AND a.finished_at IS NOT NULL ORDER BY a.finished_at DESC LIMIT 1),
		(SELECT a.id FROM attempts a WHERE a.quiz_id=z.id AND a.finished_at IS NULL ORDER BY a.started_at DESC LIMIT 1),
		(SELECT a.id FROM attempts a WHERE a.quiz_id=z.id AND a.finished_at IS NOT NULL ORDER BY a.finished_at DESC LIMIT 1)
		FROM quizzes z WHERE z.upload_id=$1 ORDER BY z.position`, v.ID)
	if err != nil {
		writeErr(w, 500, "Could not load chapters.")
		return
	}
	defer rows.Close()
	chapters := []ChapterView{}
	for rows.Next() {
		var c ChapterView
		if err := rows.Scan(&c.ID, &c.Position, &c.Title, &c.PageFrom, &c.PageTo, &c.NumQuestions, &c.Status, &c.Error,
			&c.Taken, &c.BestScore, &c.LastScore, &c.OpenAttempt, &c.LastAttempt); err != nil {
			writeErr(w, 500, "Could not load chapters.")
			return
		}
		chapters = append(chapters, c)
	}
	writeJSON(w, 200, map[string]any{"upload": v, "chapters": chapters})
}

// handleRetryChapter re-queues a chapter whose quiz failed.
func (a *App) handleRetryChapter(w http.ResponseWriter, r *http.Request, u *User) {
	ctx := r.Context()
	var uploadID int64
	err := a.db.QueryRow(ctx, `UPDATE quizzes z SET status='queued', error='' FROM uploads u
		WHERE z.id=$1 AND z.upload_id=u.id AND u.user_id=$2 AND z.status='failed' RETURNING u.id`, pathID(r), u.ID).Scan(&uploadID)
	if err != nil {
		writeErr(w, 404, "Nothing to retry for this chapter.")
		return
	}
	a.db.Exec(ctx, `UPDATE uploads SET status='processing', error='' WHERE id=$1`, uploadID)
	a.wakeWorkers()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
