import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, date, pct, seconds, type Attempt, type Upload } from '../api'
import { Badge, BookCover, Empty, Stars } from '../components/ui'
import { DOC_LABEL, Filters, unitWord } from './Uploads'
import { LoadError } from '../components/StatusPage'

type Filter = 'all' | 'pending' | 'taken'

// One card per document, combining every quiz taken on its chapters or sections.
type DocHistory = {
  uploadId: number
  title: string
  upload?: Upload
  sections: number      // sections with a ready quiz
  done: number          // sections finished at least once
  accuracy: number | null // latest finished attempt of each section, combined
  avgSecs: number | null // average active time per finished section (its latest attempt)
  answered: number      // all attempts, retakes included
  questions: number     // questions in the sections finished so far
  attempts: number      // finished quizzes
  openAttempts: number
  last: string
}

// eslint-disable-next-line react-refresh/only-export-components
export function groupHistory(attempts: Attempt[], uploads: Upload[]): DocHistory[] {
  const byDoc = new Map<number, Attempt[]>()
  for (const a of attempts) byDoc.set(a.uploadId, [...(byDoc.get(a.uploadId) ?? []), a])
  const out: DocHistory[] = []
  for (const [uploadId, list] of byDoc) {
    const upload = uploads.find(u => u.id === uploadId)
    const latest = new Map<number, Attempt>() // newest finished attempt per section
    let answered = 0, open = 0, last = list[0].startedAt
    for (const a of list) {
      answered += a.answered
      const at = a.finishedAt ?? a.startedAt
      if (at > last) last = at
      if (!a.finishedAt) { open++; continue }
      const prev = latest.get(a.quizId)
      if (!prev || a.finishedAt > prev.finishedAt!) latest.set(a.quizId, a)
    }
    let correct = 0, total = 0, secs = 0
    for (const a of latest.values()) { correct += a.correct; total += a.total; secs += a.activeSeconds ?? 0 }
    out.push({
      uploadId, title: list[0].bookTitle, upload,
      sections: upload?.chaptersReady ?? latest.size,
      done: latest.size,
      accuracy: total ? pct(correct, total) : null,
      avgSecs: latest.size ? secs / latest.size : null, answered, questions: total, attempts: list.length - open, openAttempts: open, last,
    })
  }
  return out.sort((a, b) => (a.last < b.last ? 1 : -1))
}

const kind = (d: DocHistory) => (d.sections > 0 && d.done >= d.sections && d.openAttempts === 0 ? 'taken' : 'pending')

export default function History() {
  const [docs, setDocs] = useState<DocHistory[] | null>(null)
  const [loadErr, setLoadErr] = useState<unknown>(null)
  const [filter, setFilter] = useState<Filter>('all')
  useEffect(() => {
    Promise.all([api<Attempt[]>('/api/attempts'), api<Upload[]>('/api/uploads')])
      .then(([a, u]) => setDocs(groupHistory(a, u)))
      .catch(setLoadErr)
  }, [])

  const shown = (docs ?? []).filter(d => filter === 'all' || kind(d) === filter)
  const counts = { all: docs?.length ?? 0, pending: docs?.filter(d => kind(d) === 'pending').length ?? 0, taken: docs?.filter(d => kind(d) === 'taken').length ?? 0 }

  return (
    <div className="listing">
      <div className="listing-head"><h1 className="page-title">Quiz History</h1></div>
      <Filters value={filter} onChange={setFilter} options={['all', 'pending', 'taken']} counts={counts} />
      {loadErr ? <LoadError err={loadErr} /> : docs === null ? <p className="muted">Loading…</p> : shown.length === 0 ? (
        <Empty title={docs.length ? 'Nothing here' : 'No quizzes taken yet'}>{!docs.length && <p>Open a document from <Link to="/uploads">My Uploads</Link> and take its quiz.</p>}</Empty>
      ) : (
        <ul className="cards">
          {shown.map(d => {
            const unit = d.upload ? unitWord(d.upload, d.sections) : 'sections'
            return (
              <li key={d.uploadId} className="card">
                <BookCover title={d.title} />
                <div className="card-body">
                  <div className="card-top"><Badge kind={kind(d)} /></div>
                  <h3 className="book-title">{d.title}</h3>
                  {d.upload && <p className="doc-kind">{DOC_LABEL[d.upload.docType]}</p>}
                  <div className="doc-progress">
                    <div className="progress" aria-hidden="true"><i style={{ width: `${pct(d.done, d.sections)}%` }} /></div>
                    <span><b>{d.done}</b> of {d.sections} {unit} done</span>
                  </div>
                  {d.accuracy != null
                    ? <p className="rating"><Stars score={d.accuracy} /> <span><b>{d.accuracy}%</b> overall accuracy</span></p>
                    : <p className="rating"><span>No quiz finished yet</span></p>}
                  <dl className="meta">
                    <div><dt>Time taken</dt><dd>{d.avgSecs != null ? seconds(d.avgSecs) : '—'}</dd></div>
                    <div><dt>Questions</dt><dd>{d.questions}</dd></div>
                    <div><dt>Answered</dt><dd>{d.answered}</dd></div>
                    <div><dt>Quizzes taken</dt><dd>{d.attempts}</dd></div>
                    <div><dt>Last activity</dt><dd>{date(d.last)}</dd></div>
                  </dl>
                </div>
                <div className="card-actions">
                  <Link className={`btn${kind(d) === 'pending' ? ' btn-primary' : ''}`} to={`/books/${d.uploadId}`}>{kind(d) === 'pending' ? 'Continue' : 'Review'}</Link>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
