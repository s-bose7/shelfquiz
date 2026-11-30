package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	db        *pgxpool.Pool
	llm       *LLM
	google    *GoogleAuth // nil when Google sign-in is not configured
	uploadDir string
	maxChars  int
	secure    bool          // Secure cookies (set behind HTTPS)
	wake      chan struct{} // nudges idle workers when new jobs are queued
	limiter   *rateLimiter
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://shelfquiz:shelfquiz@localhost:5432/shelfquiz?sslmode=disable"))
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()
	if err := migrate(ctx, db); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	maxChars, _ := strconv.Atoi(env("MAX_BOOK_CHARS", "600000"))
	app := &App{
		db: db,
		llm: &LLM{
			BaseURL: strings.TrimRight(env("LLM_BASE_URL", "https://generativelanguage.googleapis.com/v1beta/openai"), "/"),
			APIKey:  os.Getenv("LLM_API_KEY"),
			Model:   env("LLM_MODEL", "gemini-2.5-flash"),
			HTTP:    &http.Client{Timeout: 6 * time.Minute},
		},
		google:    newGoogleAuth(os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), env("PUBLIC_URL", "http://localhost:8080")),
		uploadDir: env("UPLOAD_DIR", "./data/uploads"),
		maxChars:  maxChars,
		secure:    env("COOKIE_SECURE", "false") == "true",
		wake:      make(chan struct{}, 1),
		limiter:   newRateLimiter(10, time.Minute),
	}
	if app.llm.APIKey == "" {
		log.Print("warning: LLM_API_KEY is empty, quiz generation will fail")
	}
	if err := os.MkdirAll(app.uploadDir, 0o755); err != nil {
		log.Fatalf("upload dir: %v", err)
	}
	if err := app.startWorkers(ctx, 3); err != nil { // at most 3 LLM calls at once
		log.Fatalf("workers: %v", err)
	}

	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: app.routes(env("STATIC_DIR", "./web/dist")), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func (a *App) routes(staticDir string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) })
	m.HandleFunc("GET /api/config", a.handleConfig)
	m.HandleFunc("POST /api/auth/signup", a.handleSignup)
	m.HandleFunc("POST /api/auth/login", a.handleLogin)
	m.HandleFunc("POST /api/auth/logout", a.handleLogout)
	m.HandleFunc("GET /auth/google/start", a.handleGoogleStart)
	m.HandleFunc("GET /auth/google/callback", a.handleGoogleCallback)

	m.HandleFunc("GET /api/me", a.auth(a.handleMe))
	m.HandleFunc("PATCH /api/me", a.auth(a.handleUpdateMe))
	m.HandleFunc("POST /api/uploads", a.auth(a.handleUpload))
	m.HandleFunc("GET /api/uploads", a.auth(a.handleListUploads))
	m.HandleFunc("GET /api/uploads/{id}", a.auth(a.handleGetUpload))
	m.HandleFunc("POST /api/quizzes/{id}/attempts", a.auth(a.handleStartAttempt))
	m.HandleFunc("POST /api/quizzes/{id}/retry", a.auth(a.handleRetryChapter))
	m.HandleFunc("GET /api/attempts", a.auth(a.handleListAttempts))
	m.HandleFunc("GET /api/attempts/{id}", a.auth(a.handleGetAttempt))
	m.HandleFunc("POST /api/attempts/{id}/answers", a.auth(a.handleAnswer))
	m.HandleFunc("POST /api/attempts/{id}/finish", a.auth(a.handleFinish))

	// SPA: serve built files, fall back to index.html for client routes
	fs := http.FileServer(http.Dir(staticDir))
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, 404, "Not found.")
			return
		}
		if _, err := os.Stat(filepath.Join(staticDir, filepath.Clean(r.URL.Path))); err != nil || r.URL.Path == "/" {
			http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
			return
		}
		fs.ServeHTTP(w, r)
	})
	return csrf(m)
}

// csrf: state-changing API calls must carry a custom header, which a cross-site form or
// image cannot send without a CORS preflight (and this server allows no CORS).
func csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Requested-With") != "shelfquiz" {
			writeErr(w, 403, "Missing request header.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
