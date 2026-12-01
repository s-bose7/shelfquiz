export type User = {
  id: number; email: string; name: string; avatarUrl: string
  hasPassword: boolean; hasGoogle: boolean; createdAt: string
}
export type Stats = { uploads: number; attempts: number; completed: number; avgScore: number; questionsAnswered: number }
export type Upload = {
  id: number; bookTitle: string; docType: 'book' | 'paper' | 'report'; fileName: string; fileSize: number; pages: number
  status: 'processing' | 'ready' | 'failed'; error: string; createdAt: string; readyAt: string | null
  chapters: number; chaptersReady: number; chaptersFailed: number; numQuestions: number; timesTaken: number
}
export type Chapter = {
  id: number; position: number; title: string; pageFrom: number; pageTo: number; numQuestions: number
  status: 'queued' | 'processing' | 'ready' | 'failed'; error: string; timesTaken: number
  bestScore: number | null; lastScore: number | null; openAttempt: number | null; lastAttempt: number | null
}
export type Attempt = {
  id: number; quizId: number; uploadId: number; bookTitle: string; quizTitle: string; total: number; correct: number
  answered: number; startedAt: string; finishedAt: string | null; activeSeconds: number | null
}
export type Question = {
  id: number; prompt: string; options: string[]; choice: number | null; answer: number | null; explanation: string
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) { super(message); this.status = status }
}

export async function api<T>(path: string, opts: { method?: string; body?: unknown } = {}): Promise<T> {
  const isForm = opts.body instanceof FormData
  const res = await fetch(path, {
    method: opts.method ?? 'GET',
    credentials: 'same-origin',
    headers: {
      'X-Requested-With': 'shelfquiz', // server-side CSRF check
      ...(opts.body && !isForm ? { 'Content-Type': 'application/json' } : {}),
    },
    body: opts.body ? (isForm ? (opts.body as FormData) : JSON.stringify(opts.body)) : undefined,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(res.status, data.error || 'Something went wrong. Try again.')
  return data as T
}

export const pct = (n: number, d: number) => (d ? Math.round((100 * n) / d) : 0)

export function duration(from: string, to: string | null): string {
  if (!to) return '—'
  return seconds(Math.round((new Date(to).getTime() - new Date(from).getTime()) / 1000))
}

export function seconds(total: number): string {
  const s = Math.max(0, Math.round(total))
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60
  if (h) return `${h}h ${m}m`
  return m ? `${m}m ${sec}s` : `${sec}s`
}

export const date = (iso: string) =>
  new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })

export const mb = (bytes: number) =>
  bytes < 1048576 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1048576).toFixed(1)} MB`
