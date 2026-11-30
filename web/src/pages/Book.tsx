import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, date, type Chapter, type Upload } from '../api'
import { Badge, BookCover, Stars } from '../components/ui'
import { startQuiz } from './Uploads'

const PASS = 95

export default function Book() {
  const { id } = useParams()
  const [data, setData] = useState<{ upload: Upload; chapters: Chapter[] } | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState<number | null>(null)
  const nav = useNavigate()

  const load = useCallback(() => api<{ upload: Upload; chapters: Chapter[] }>(`/api/uploads/${id}`).then(setData).catch(e => setError(e.message)), [id])
  useEffect(() => { load() }, [load])
  const working = data?.upload.status === 'processing'
  useEffect(() => {
    if (!working) return
    const t = setInterval(load, 4000) // chapters finish one by one
    return () => clearInterval(t)
  }, [working, load])

  if (error && !data) return <p className="form-error">{error}</p>
  if (!data) return <p className="muted">Loading…</p>
  const { upload: u, chapters } = data
  const mastered = chapters.filter(c => (c.lastScore ?? 0) >= PASS).length

  const take = async (c: Chapter) => {
    setBusy(c.id); setError('')
    try { nav(`/quiz/${await startQuiz(c.id)}`) } catch (e) { setError((e as Error).message); setBusy(null) }
  }
  const retry = async (c: Chapter) => {
    setBusy(c.id); setError('')
    try { await api(`/api/quizzes/${c.id}/retry`, { method: 'POST' }); await load() } catch (e) { setError((e as Error).message) } finally { setBusy(null) }
  }

  return (
    <div className="book">
      <section className="book-head">
        <BookCover title={u.bookTitle} size="lg" />
        <div className="book-info">
          <h1>{u.bookTitle}</h1>
          <p className="muted">{u.pages} pages · {chapters.length} chapters · {u.numQuestions} questions · uploaded {date(u.createdAt)}</p>
          {chapters.length > 0 && (
            <>
              <div className="mastery">
                <div className="progress" aria-hidden="true"><i style={{ width: `${(100 * mastered) / chapters.length}%` }} /></div>
                <span><b>{mastered}</b> of {chapters.length} chapters at {PASS}%+</span>
              </div>
              {working && <p className="muted small">Writing chapter quizzes: {u.chaptersReady} of {chapters.length} ready. You can start the ready ones now.</p>}
            </>
          )}
          {u.status === 'failed' && u.error && <p className="form-error">{u.error}</p>}
          {working && chapters.length === 0 && <p className="muted">Finding the chapters in this book…</p>}
          <Link to="/uploads" className="link small">← All uploads</Link>
        </div>
      </section>

      {error && <p className="form-error">{error}</p>}
      <h2 className="section-title">Chapters</h2>
      <ol className="chapters">
        {chapters.map(c => (
          <li key={c.id} className="chapter">
            <div className="ch-body">
              <h3>{c.title}</h3>
              <div className="ch-meta">
                <span>pp. {c.pageFrom}–{c.pageTo}</span>
                <span>{c.numQuestions} questions</span>
                {c.timesTaken > 0 && <span>taken {c.timesTaken}×</span>}
                {(c.status === 'queued' || c.status === 'processing') && <Badge kind="processing" />}
                {c.status === 'failed' && <Badge kind="failed" />}
                {c.lastScore != null && (c.lastScore >= PASS
                  ? <span className="badge badge-taken">Mastered</span>
                  : <span className="rating"><Stars score={c.lastScore} /> last {c.lastScore}% · best {c.bestScore}%</span>)}
              </div>
              {c.status === 'failed' && <p className="form-error small">{c.error}</p>}
            </div>
            <div className="ch-action">
              {c.status === 'ready' && (
                <button className={`btn${c.openAttempt || !c.timesTaken ? ' btn-primary' : ''}`} onClick={() => take(c)} disabled={busy === c.id}>
                  {c.openAttempt ? 'Continue' : c.timesTaken ? 'Retake' : 'Take quiz'}
                </button>
              )}
              {c.status === 'failed' && <button className="btn" onClick={() => retry(c)} disabled={busy === c.id}>Retry</button>}
            </div>
          </li>
        ))}
      </ol>
    </div>
  )
}
