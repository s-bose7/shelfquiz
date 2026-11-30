import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, date, mb, type Upload } from '../api'
import { useAuth } from '../App'
import { Badge, BookCover } from '../components/ui'
import { chapterLine, uploadBadge } from './Uploads'

export default function Home() {
  const { user } = useAuth()
  const [file, setFile] = useState<File | null>(null)
  const [title, setTitle] = useState('')
  const [drag, setDrag] = useState(false)
  const [error, setError] = useState('')
  const [job, setJob] = useState<Upload | null>(null) // the upload being processed, shown in the modal
  const [recent, setRecent] = useState<Upload[]>([])
  const input = useRef<HTMLInputElement>(null)

  const loadRecent = () => api<Upload[]>('/api/uploads').then(u => setRecent(u.slice(0, 4))).catch(() => {})
  useEffect(() => { loadRecent() }, [])

  const pick = (f: File | undefined) => {
    setError('')
    if (!f) return
    if (f.type !== 'application/pdf' && !f.name.toLowerCase().endsWith('.pdf')) { setError('Choose a PDF file.'); return }
    if (f.size > 50 * 1048576) { setError('That PDF is over 50 MB.'); return }
    setFile(f)
    if (!title) setTitle(f.name.replace(/\.pdf$/i, ''))
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) { setError('Choose a PDF first.'); return }
    const fd = new FormData()
    fd.append('file', file); fd.append('bookTitle', title);
    try {
      setJob({ status: 'processing', bookTitle: title, chapters: 0, chaptersReady: 0 } as Upload)
      const { id } = await api<{ id: number }>('/api/uploads', { method: 'POST', body: fd })
      setJob(await getUpload(id))
      setFile(null); setTitle('')
      if (input.current) input.current.value = ''
    } catch (err) { setJob(null); setError((err as Error).message) }
  }

  return (
    <div className="home">
      <section className="home-main">
        <h1 className="page-title">Hi {user?.name.split(' ')[0]}, what are you reading?</h1>
        <form className="panel upload" onSubmit={submit}>
          <div
            className={`dropzone${drag ? ' drag' : ''}${file ? ' has-file' : ''}`}
            onDragOver={e => { e.preventDefault(); setDrag(true) }}
            onDragLeave={() => setDrag(false)}
            onDrop={e => { e.preventDefault(); setDrag(false); pick(e.dataTransfer.files[0]) }}
          >
            {file ? (
              <>
                <BookCover title={title || file.name} size="sm" />
                <div>
                  <strong>{file.name}</strong>
                  <span className="muted">{mb(file.size)} · ready to upload</span>
                  <button type="button" className="link" onClick={() => input.current?.click()}>Choose a different file</button>
                </div>
              </>
            ) : (
              <div className="dz-empty">
                <strong>Drop a PDF here</strong>
                <span className="muted">A book, research paper or report</span>
                <span className="muted">or</span>
                <button type="button" className="btn" onClick={() => input.current?.click()}>Browse files</button>
                <span className="muted small">PDF with selectable text, up to 50 MB</span>
              </div>
            )}
            <input ref={input} id="pdf" type="file" accept="application/pdf,.pdf" hidden onChange={e => pick(e.target.files?.[0])} />
          </div>
          <label>Title<input id="title" value={title} onChange={e => setTitle(e.target.value)} placeholder="Taken from the file name" /></label>
          <p className="muted small hint">Books are split by chapter, papers and reports by their headings. Each part gets its own quiz, sized to its length.</p>
          {error && <p className="form-error" role="alert">{error}</p>}
          <button className="btn btn-primary btn-lg" disabled={!file || !!job}>Upload and create quiz</button>
        </form>
      </section>

      <aside className="home-side">
        <div className="side-head"><h2 className="side-title">Recently added</h2><Link to="/uploads">See all</Link></div>
        {recent.length === 0 ? <p className="muted">Your uploads show up here.</p> : (
          <ul className="mini-shelf">
            {recent.map(u => (
              <li key={u.id}>
                <BookCover title={u.bookTitle} size="sm" />
                <div>
                  <strong>{u.bookTitle}</strong>
                  <span className="muted small">{date(u.createdAt)}</span>
                  {uploadBadge(u) && <Badge kind={uploadBadge(u)!} />}
                </div>
              </li>
            ))}
          </ul>
        )}
      </aside>

      {job && <ProcessingModal job={job} onUpdate={setJob} onClose={() => { setJob(null); loadRecent() }} />}
    </div>
  )
}

const getUpload = async (id: number) => (await api<{ upload: Upload }>(`/api/uploads/${id}`)).upload

function ProcessingModal({ job, onUpdate, onClose }: { job: Upload; onUpdate: (u: Upload) => void; onClose: () => void }) {
  const nav = useNavigate()
  const ready = job.chaptersReady > 0

  useEffect(() => {
    if (job.status !== 'processing' || !job.id) return
    const t = setInterval(async () => {
      try { onUpdate(await getUpload(job.id)) } catch { /* keep polling */ }
    }, 3000)
    return () => clearInterval(t)
  }, [job.id, job.status, onUpdate])

  return (
    <div className="modal-backdrop">
      <div className="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <BookCover title={job.bookTitle || 'Your book'} size="md" />
        {job.status === 'failed' && !ready ? (
          <>
            <h2 id="modal-title">We couldn't make a quiz</h2>
            <p className="form-error">{job.error}</p>
            <button className="btn" onClick={onClose} autoFocus>Close</button>
          </>
        ) : (
          <>
            <h2 id="modal-title">{job.status === 'processing' ? 'Writing your quizzes…' : 'Your quizzes are ready'}</h2>
            <p className="muted">{chapterLine(job) || <>Reading <em>{job.bookTitle}</em>…</>}</p>
            {job.status === 'processing' && <div className="loader" aria-hidden="true"><span /><span /><span /></div>}
            {ready && <button className="btn btn-primary btn-lg" onClick={() => nav(`/books/${job.id}`)} autoFocus>Go to quiz</button>}
            {job.status === 'processing' && <p className="muted small">{ready ? 'The first parts are ready. The rest keep going in the background.' : 'One quiz per chapter or section. Long documents take a few minutes.'}</p>}
            <button className="link" onClick={onClose}>{ready ? 'Take it later' : 'Close and check My Uploads later'}</button>
          </>
        )}
      </div>
    </div>
  )
}
