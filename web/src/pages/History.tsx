import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, date, duration, pct, type Attempt } from '../api'
import { Badge, BookCover, Empty, Stars } from '../components/ui'
import { Filters } from './Uploads'

type Filter = 'all' | 'pending' | 'taken'

export default function History() {
  const [list, setList] = useState<Attempt[] | null>(null)
  const [error, setError] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  useEffect(() => { api<Attempt[]>('/api/attempts').then(setList).catch(e => setError(e.message)) }, [])

  const kind = (a: Attempt) => (a.finishedAt ? 'taken' : 'pending')
  const shown = (list ?? []).filter(a => filter === 'all' || kind(a) === filter)
  const counts = { all: list?.length ?? 0, pending: list?.filter(a => !a.finishedAt).length ?? 0, taken: list?.filter(a => a.finishedAt).length ?? 0 }

  return (
    <div className="listing">
      <div className="listing-head"><h1 className="page-title">Quiz History</h1></div>
      <Filters value={filter} onChange={setFilter} options={['all', 'pending', 'taken']} counts={counts} />
      {error && <p className="form-error">{error}</p>}
      {list === null ? <p className="muted">Loading…</p> : shown.length === 0 ? (
        <Empty title={list.length ? 'Nothing here' : 'No quizzes taken yet'}>{!list.length && <p>Open a document from <Link to="/uploads">My Uploads</Link> and take its quiz.</p>}</Empty>
      ) : (
        <ul className="cards">
          {shown.map(a => {
            const score = pct(a.correct, a.total)
            return (
              <li key={a.id} className="card">
                <BookCover title={a.bookTitle} />
                <div className="card-body">
                  <div className="card-top"><Badge kind={kind(a)} /></div>
                  <h3 className="book-title">{a.quizTitle}</h3>
                  <p className="quiz-name">from <Link to={`/books/${a.uploadId}`}><em>{a.bookTitle}</em></Link></p>
                  {a.finishedAt
                    ? <p className="rating"><Stars score={score} /> <span><b>{a.correct}/{a.total}</b> · {score}%</span></p>
                    : <p className="rating"><span>{a.answered} of {a.total} answered so far</span></p>}
                  <dl className="meta">
                    <div><dt>Started</dt><dd>{date(a.startedAt)}</dd></div>
                    <div><dt>Time taken</dt><dd>{duration(a.startedAt, a.finishedAt)}</dd></div>
                    <div><dt>Questions</dt><dd>{a.total}</dd></div>
                  </dl>
                </div>
                <div className="card-actions">
                  <Link className={`btn${a.finishedAt ? '' : ' btn-primary'}`} to={`/quiz/${a.id}`}>{a.finishedAt ? 'Review' : 'Continue'}</Link>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
