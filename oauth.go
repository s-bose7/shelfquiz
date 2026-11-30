package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// ---- Google OAuth ----

type GoogleAuth struct{ cfg *oauth2.Config }

func newGoogleAuth(id, secret, publicURL string) *GoogleAuth {
	if id == "" || secret == "" {
		return nil
	}
	return &GoogleAuth{cfg: &oauth2.Config{
		ClientID: id, ClientSecret: secret, Endpoint: google.Endpoint,
		RedirectURL: strings.TrimRight(publicURL, "/") + "/auth/google/callback",
		Scopes:      []string{"openid", "email", "profile"},
	}}
}

func (a *App) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if a.google == nil {
		http.Redirect(w, r, "/login?error=google_off", http.StatusFound)
		return
	}
	state := randToken()
	http.SetCookie(w, &http.Cookie{Name: "sq_oauth_state", Value: state, Path: "/auth/google", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	http.Redirect(w, r, a.google.cfg.AuthCodeURL(state), http.StatusFound)
}

func (a *App) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	fail := func(reason string, err error) {
		log.Printf("google login: %s: %v", reason, err)
		http.Redirect(w, r, "/login?error=google", http.StatusFound)
	}
	c, err := r.Cookie("sq_oauth_state")
	if a.google == nil || err != nil || c.Value == "" || c.Value != r.URL.Query().Get("state") {
		fail("state mismatch", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tok, err := a.google.cfg.Exchange(ctx, r.URL.Query().Get("code"))
	if err != nil {
		fail("exchange", err)
		return
	}
	resp, err := a.google.cfg.Client(ctx, tok).Get("https://openidconnect.googleapis.com/v1/userinfo")
	if err != nil {
		fail("userinfo", err)
		return
	}
	defer resp.Body.Close()
	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || info.Sub == "" || !info.EmailVerified {
		fail("unverified or bad userinfo", err)
		return
	}
	email := strings.ToLower(info.Email)
	if info.Name == "" {
		info.Name = strings.Split(email, "@")[0]
	}
	var id int64
	err = a.db.QueryRow(ctx, `SELECT id FROM users WHERE google_sub=$1`, info.Sub).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Never auto-link to a password account: signup emails are unverified, so whoever
		// registered that email first could keep a password into the Google user's account.
		err = a.db.QueryRow(ctx, `INSERT INTO users(email,name,google_sub,avatar_url) VALUES($1,$2,$3,$4)
			ON CONFLICT (email) DO NOTHING RETURNING id`, email, info.Name, info.Sub, info.Picture).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Redirect(w, r, "/login?error=email_taken", http.StatusFound)
			return
		}
	}
	if err != nil || a.startSession(w, r, id) != nil {
		fail("user upsert", err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "sq_oauth_state", Value: "", Path: "/auth/google", MaxAge: -1})
	http.Redirect(w, r, "/", http.StatusFound)
}
