import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, date, mb, type Upload } from '../api'
import { Badge, BookCover, Empty, type BadgeKind } from '../components/ui'
import { LoadError } from '../components/StatusPage'

// eslint-disable-next-line react-refresh/only-export-components
export const uploadBadge = (u: Upload): BadgeKind | null => (u.status === 'ready' ? null : u.status)

// eslint-disable-next-line react-refresh/only-export-components
export async function startQuiz(quizId: number): Promise<number> {
  return (await api<{ id: number }>(`/api/quizzes/${quizId}/attempts`, { method: 'POST' })).id
}

// eslint-disable-next-line react-refresh/only-export-components
export const unitWord = (u: Pick<Upload, 'docType'>, n = 2) => (u.docType === 'book' ? 'chapter' : 'section') + (n === 1 ? '' : 's')

export const DOC_LABEL = { book: 'Book', paper: 'Research paper', report: 'Report' } as const

// eslint-disable-next-line react-refresh/only-export-components
export function chapterLine(u: Upload): string {
  if (u.chapters === 0) return u.status === 'processing' ? 'Finding the sections…' : ''
  const parts = [`${u.chaptersReady} of ${u.chapters} ${unitWord(u, 1)} quizzes ready`]
  if (u.chaptersFailed) parts.push(`${u.chaptersFailed} failed`)
  return parts.join(' · ')
}

type Filter = 'all' | 'processing' | 'failed'

export default function Uploads() {
  const [list, setList] = useState<Upload[] | null>(null)
  const [loadErr, setLoadErr] = useState<unknown>(null)
  const [filter, setFilter] = useState<Filter>('all')

  useEffect(() => {
    let stop = false
    const load = () => api<Upload[]>('/api/uploads').then(l => { if (!stop) { setList(l); setLoadErr(null) } }).catch(e => { if (!stop) setLoadErr(e) })
    load()
    const t = setInterval(load, 5000) // pick up uploads that finish processing
    return () => { stop = true; clearInterval(t) }
  }, [])

  const shown = (list ?? []).filter(u => filter === 'all' || u.status === filter)

  return (
    <div className="listing">
      <div className="listing-head">
        <h1 className="page-title">My Uploads</h1>
        <Link to="/" className="btn btn-primary">Upload a PDF</Link>
      </div>
      <Filters value={filter} onChange={setFilter} options={['all', 'processing', 'failed']} counts={{ all: list?.length ?? 0, processing: list?.filter(u => u.status === 'processing').length ?? 0, failed: list?.filter(u => u.status === 'failed').length ?? 0 }} />
      {loadErr && list === null ? <LoadError err={loadErr} /> : list === null ? <p className="muted">Loading…</p> : shown.length === 0 ? (
        <Empty title={list.length ? 'Nothing here' : 'No uploads yet'}>{!list.length && <p>Upload a PDF from the <Link to="/">home page</Link> to get your first quiz.</p>}</Empty>
      ) : (
        <ul className="cards">
          {shown.map(u => (
            <li key={u.id} className="card">
              <BookCover title={u.bookTitle} />
              <div className="card-body">
                {uploadBadge(u) && <div className="card-top"><Badge kind={uploadBadge(u)!} /></div>}
                <h3 className="book-title">{u.bookTitle}</h3>
                {u.chapters > 0 && <p className="doc-kind">{DOC_LABEL[u.docType]}</p>}
                <p className="quiz-name">{chapterLine(u)}</p>
                {u.status === 'failed' && <p className="form-error small">{u.error}</p>}
                <dl className="meta">
                  <div><dt>Questions</dt><dd>{u.numQuestions}</dd></div>
                  {u.pages > 0 && <div><dt>Pages</dt><dd>{u.pages}</dd></div>}
                  <div><dt>Uploaded</dt><dd>{date(u.createdAt)}</dd></div>
                  <div><dt>Quizzes taken</dt><dd>{u.timesTaken}</dd></div>
                  <div><dt>File</dt><dd title={u.fileName}>{mb(u.fileSize)}</dd></div>
                </dl>
              </div>
              <div className="card-actions">
                {u.chaptersReady > 0 && <Link className="btn btn-primary" to={`/books/${u.id}`}>Open</Link>}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

export function Filters<T extends string>({ value, onChange, options, counts }: { value: T; onChange: (v: T) => void; options: T[]; counts?: Record<string, number> }) {
  return (
    <div className="filters" role="tablist">
      {options.map(o => (
        <button key={o} role="tab" aria-selected={value === o} className={value === o ? 'on' : ''} onClick={() => onChange(o)}>
          {o[0].toUpperCase() + o.slice(1)} <span>({counts?.[o] ?? 0})</span>
        </button>
      ))}
    </div>
  )
}
