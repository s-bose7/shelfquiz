# Shelfquiz

Upload a PDF: a book, research paper or report. Shelfquiz splits it into chapters or sections and an LLM writes a multiple-choice quiz for each one. Retake any chapter as often as you like until the ideas stick, and track every score.

## Features

### Built
- [x] Sign up / sign in with email and password (bcrypt)
- [x] Sign in with Google (OAuth), optional, enabled by two env vars
- [x] Show / hide password on the sign-in form
- [x] Profile page (edit name, sign-in methods, reading stats) and sign out, top-right account menu
- [x] Upload a PDF (up to 50 MB) from the home page, drag and drop
- [x] Processing dialog that opens the quizzes as soon as the first chapter is ready
- [x] Any PDF: books split by chapter (PDF table of contents); research papers and reports split by their headings (bookmarks, else font size and bold, else numbered or standard headings like Abstract / Methods / Results)
- [x] Tiny sections merged into their neighbour, huge ones split by sub-headings or at paragraph breaks; references, index, contents and similar skipped
- [x] Page headers, footers and page numbers stripped before the text reaches the LLM
- [x] Document type detected (book, research paper, report) and the prompt tuned to it
- [x] One quiz per chapter or section, sized to its length (about one question per 1.5 pages, 3 to 25)
- [x] Quiz page: one question at a time, Previous / Next, submit each answer, instant right/wrong with an explanation, running score at the top
- [x] Final score, time taken and a review of every question
- [x] Resume an unfinished quiz where you left off
- [x] Retake any chapter as often as you like; answer options are shuffled on every retake
- [x] "Mastered" mark per chapter at 95% or above
- [x] My Uploads page (filter: All / Processing / Failed) and a page per book listing its chapters
- [x] Quiz History page (filter: All / Pending / Taken) with score, time taken and date
- [x] LLM retries on rate limits and server errors; Retry button for a chapter that still fails
- [x] Background processing survives restarts (jobs are stored in Postgres)
- [x] Any OpenAI-compatible LLM (Gemini by default), switched with three env vars
- [x] Docker: one app image plus Postgres

### Planned
- [ ] "Practice my mistakes": a quiz of every question you ever got wrong in a document
- [ ] "Due today": missed questions come back after a day, correct ones after a week, then a month
- [ ] Flag a bad question (remove or rewrite it)
- [ ] "+15 more questions" per chapter
- [ ] "Explain this" after a wrong answer
- [ ] Delete a document, change password, reset a forgotten password
- [ ] Daily upload limit per user
- [ ] Delete the PDF once its chapters are extracted
- [ ] Deploy (Render or Fly.io with Neon Postgres)

### Ideas, not committed to
- [ ] Shelves (collections) and quizzes across a shelf
- [ ] Flashcard mode from the saved questions
- [ ] Chapter summaries
- [ ] EPUB, web article and pasted-text input
- [ ] Score-over-time chart per chapter
- [ ] Export to Anki
- [ ] Streaks, daily goal, installable phone app
- [ ] OCR for scanned PDFs

## Run it

```bash
cp .env.example .env      # then fill in LLM_API_KEY (and Google keys if you want Google sign-in)
docker compose up -d --build
open http://localhost:8080
```

Stop: `docker compose down` (add `-v` to also wipe the database and uploaded PDFs).

### Develop without Docker

```bash
docker compose up -d db                     # Postgres only
set -a; source .env; set +a; go run .       # API on :8080 (needs poppler: brew install poppler)
cd web && npm run dev                       # UI on :5173, proxies /api and /auth to :8080
go test ./...
```

## Google sign-in (optional)

1. Google Cloud Console → APIs & Services → Credentials → Create OAuth client ID → Web application.
2. Authorized redirect URI: `http://localhost:8080/auth/google/callback` (add your real domain's URI when you deploy).
3. Put the client ID and secret in `.env` as `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET`, then `docker compose up -d`.

Without them the Google button is hidden and email + password works on its own.

## Switching LLM

The server calls any OpenAI-compatible `/chat/completions` endpoint. Change three variables in `.env`:

| Provider | LLM_BASE_URL | LLM_MODEL |
|---|---|---|
| Gemini (default) | `https://generativelanguage.googleapis.com/v1beta/openai` | `gemini-2.5-flash` |
| OpenAI | `https://api.openai.com/v1` | `gpt-4o-mini` |
| Anthropic | `https://api.anthropic.com/v1` | `claude-haiku-5-5` |
| Groq / OpenRouter / Ollama | their `/v1` base URL | their model name |

The call lives in `llm.go` (`LLM.Chat`).

## Design

### Functional requirements
- Sign up / log in with email + password (bcrypt), or with Google OAuth. Log out.
- Upload a PDF (up to 50 MB) with a book title. The book is split into chapters, one quiz each.
- A processing dialog polls until the first chapter quiz is ready, then offers **Go to quiz**.
- Quiz: one question at a time, Previous / Next, submit each answer, see right/wrong plus a one-line explanation, running score at the top. Finish shows the total score and a review of every question.
- An unfinished quiz resumes where you left off. A finished quiz can be retaken as often as you like; each take is its own history entry.
- My Uploads: card per book with Processing / Failed badges, chapters ready, question count, pages, upload date, quizzes taken. Each book has a chapter page with per-chapter scores and a Mastered mark at 95%+.
- Quiz History: card per take with Pending (unfinished) / Taken badges, score, time taken, date.
- Profile: name (editable), email, sign-in methods, join date, reading stats.

### Non-functional requirements
- **Security:** bcrypt cost 12; sessions are random 256-bit tokens stored only as SHA-256 hashes, in HttpOnly SameSite=Lax cookies (Secure behind HTTPS); a custom header on every state-changing API call blocks CSRF; login/signup limited to 10 tries a minute per IP; every query is scoped to the logged-in user; correct answers never reach the browser before you answer; uploads are checked for the PDF signature and the size limit; the book text is told to the model as data, not instructions. Google sign-in never auto-links to an existing password account, because signup emails are not verified.
- **Cost:** one LLM call per chapter; retakes make none. A chapter longer than `MAX_BOOK_CHARS` is sampled evenly instead of cut off.
- **Reliability:** LLM calls retry twice (5 s, 30 s) on rate limits, 5xx, network errors and unusable JSON. Jobs live in Postgres (`uploads.status='splitting'`, `quizzes.status='queued'`), claimed with `FOR UPDATE SKIP LOCKED`; a restart re-queues whatever was in flight.
- **Load:** 3 workers, so at most 3 LLM calls at once.
- **Footprint:** one Go binary serving the built React app, plus Postgres. Images: ~90 MB app (mostly poppler) + Postgres.

### Architecture

```
Browser (React SPA) ──/api──▶ Go server ──▶ Postgres (users, sessions, uploads, questions, attempts, answers)
                                 │
                                 ├─▶ pdfcpu : PDF outline → chapters
                                 ├─▶ pdftotext (poppler) : chapter pages → text
                                 └─▶ LLM /chat/completions : chapter text → quiz JSON
```

Files: `main.go` routes and config · `db.go` schema · `auth.go` password sign-in, sessions, rate limit · `oauth.go` Google sign-in · `uploads.go` upload and book/chapter API · `split.go` section detection, header/footer stripping, size balancing, document type · `jobs.go` background workers · `llm.go` provider-neutral LLM client, prompt, retries · `quiz.go` attempts and answers · `shuffle.go` per-attempt option order · `web/` React app.

## Corporate networks

If your network inspects HTTPS (for example Cloudflare WARP), Docker builds and LLM calls fail with "certificate signed by unknown authority". Export that network's root certificate as a `.crt` file into `certs/` (git-ignored) and rebuild; the image trusts it. On a normal network leave `certs/` empty.

## Deploying cheaply (later)

Free or near-free options that run this Dockerfile as-is:

- **Render** free web service + **Neon** free Postgres. Free Render services sleep when idle (slow first load), and their disk is wiped on redeploy, so uploaded PDFs disappear; quizzes survive because they live in Postgres.
- **Fly.io** small machine + a 1 GB volume for `/data/uploads`, Postgres on Neon. A few dollars a month at most.
- **Google Cloud Run** + Neon: scales to zero, generous free tier.

When you deploy: set `PUBLIC_URL` to your domain, `COOKIE_SECURE=true`, `DATABASE_URL` to the hosted Postgres, and add the new Google redirect URI. The PDFs are only kept for reference (nothing reads them after the quiz is made), so losing them on a free host costs nothing.
