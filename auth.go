package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "sq_session"
const sessionTTL = 30 * 24 * time.Hour

type ctxKey struct{}

type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatarUrl"`
	HasPass   bool      `json:"hasPassword"`
	HasGoogle bool      `json:"hasGoogle"`
	CreatedAt time.Time `json:"createdAt"`
}

func randToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

func (a *App) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	tok := randToken()
	if _, err := a.db.Exec(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)`, hashToken(tok), userID, time.Now().Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	return nil
}

func (a *App) auth(h func(http.ResponseWriter, *http.Request, *User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeErr(w, 401, "Please log in.")
			return
		}
		u := &User{}
		var pw, gsub *string
		err = a.db.QueryRow(r.Context(), `SELECT u.id,u.email,u.name,u.avatar_url,u.password_hash,u.google_sub,u.created_at
			FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, hashToken(c.Value)).
			Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &pw, &gsub, &u.CreatedAt)
		if err != nil {
			writeErr(w, 401, "Please log in.")
			return
		}
		u.HasPass, u.HasGoogle = pw != nil, gsub != nil
		h(w, r, u)
	}
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]bool{"googleEnabled": a.google != nil})
}

func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (a *App) handleSignup(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.allow("auth:" + clientIP(r)) {
		writeErr(w, 429, "Too many attempts. Wait a minute and try again.")
		return
	}
	var in struct{ Name, Email, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" || len(in.Name) > 100 {
		writeErr(w, 400, "Enter your name.")
		return
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		writeErr(w, 400, "Enter a valid email address.")
		return
	}
	if len(in.Password) < 8 || len(in.Password) > 72 { // bcrypt reads at most 72 bytes
		writeErr(w, 400, "Use a password between 8 and 72 characters.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	if err != nil {
		writeErr(w, 500, "Could not create the account.")
		return
	}
	var id int64
	err = a.db.QueryRow(r.Context(), `INSERT INTO users(email,name,password_hash) VALUES($1,$2,$3) ON CONFLICT (email) DO NOTHING RETURNING id`, in.Email, in.Name, string(hash)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, 409, "An account with this email already exists. Log in instead.")
		return
	}
	if err != nil || a.startSession(w, r, id) != nil {
		writeErr(w, 500, "Could not create the account.")
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.allow("auth:" + clientIP(r)) {
		writeErr(w, 429, "Too many attempts. Wait a minute and try again.")
		return
	}
	var in struct{ Email, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	var id int64
	var hash *string
	err := a.db.QueryRow(r.Context(), `SELECT id,password_hash FROM users WHERE email=$1`, strings.ToLower(strings.TrimSpace(in.Email))).Scan(&id, &hash)
	if err != nil || hash == nil || bcrypt.CompareHashAndPassword([]byte(*hash), []byte(in.Password)) != nil {
		msg := "Wrong email or password. New here? Create an account first."
		if hash == nil && err == nil {
			msg = "This account uses Google sign-in. Use Continue with Google."
		}
		writeErr(w, 401, msg)
		return
	}
	if a.startSession(w, r, id) != nil {
		writeErr(w, 500, "Could not log in.")
		return
	}
	writeJSON(w, 200, map[string]int64{"id": id})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: a.secure, MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request, u *User) {
	var stats struct {
		Uploads   int     `json:"uploads"`
		Attempts  int     `json:"attempts"`
		Completed int     `json:"completed"`
		AvgScore  float64 `json:"avgScore"`
		Questions int     `json:"questionsAnswered"`
	}
	a.db.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM uploads WHERE user_id=$1),
		(SELECT count(*) FROM attempts WHERE user_id=$1),
		(SELECT count(*) FROM attempts WHERE user_id=$1 AND finished_at IS NOT NULL),
		(SELECT coalesce(avg(100.0*correct/NULLIF(total,0)),0) FROM attempts WHERE user_id=$1 AND finished_at IS NOT NULL),
		(SELECT coalesce(sum(answered),0) FROM attempts WHERE user_id=$1)`, u.ID).
		Scan(&stats.Uploads, &stats.Attempts, &stats.Completed, &stats.AvgScore, &stats.Questions)
	writeJSON(w, 200, map[string]any{"user": u, "stats": stats})
}

func (a *App) handleUpdateMe(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		writeErr(w, 400, "Enter a name up to 100 characters.")
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET name=$1 WHERE id=$2`, in.Name, u.ID); err != nil {
		writeErr(w, 500, "Could not save your name.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- rate limiter (fixed window, in memory) ----
// shortcut: per-process memory, resets on restart; move to Redis/DB if you run several instances.

type rateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newRateLimiter(max int, window time.Duration) *rateLimiter {
	return &rateLimiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}
