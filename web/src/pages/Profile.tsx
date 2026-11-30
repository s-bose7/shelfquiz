import { useEffect, useState } from 'react'
import { api, date, type Stats, type User } from '../api'
import { useAuth } from '../App'
import { Avatar } from '../components/ui'

export default function Profile() {
  const { refresh } = useAuth()
  const [me, setMe] = useState<{ user: User; stats: Stats } | null>(null)
  const [name, setName] = useState('')
  const [msg, setMsg] = useState('')
  const [editing, setEditing] = useState(false)

  useEffect(() => { api<{ user: User; stats: Stats }>('/api/me').then(d => { setMe(d); setName(d.user.name) }) }, [])
  if (!me) return <p className="muted">Loading…</p>
  const { user, stats } = me

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/me', { method: 'PATCH', body: { name } })
      setMe({ ...me, user: { ...user, name } }); setEditing(false); setMsg('Saved.'); refresh()
    } catch (err) { setMsg((err as Error).message) }
  }

  return (
    <div className="profile">
      <section className="panel profile-card">
        <Avatar user={user} size={112} />
        <div className="profile-info">
          {editing ? (
            <form onSubmit={save} className="row">
              <input id="profile-name" value={name} onChange={e => setName(e.target.value)} aria-label="Name" required maxLength={100} />
              <button className="btn btn-primary">Save</button>
              <button type="button" className="btn" onClick={() => { setEditing(false); setName(user.name) }}>Cancel</button>
            </form>
          ) : (
            <h1>{user.name} <button className="link small" onClick={() => { setEditing(true); setMsg('') }}>(edit name)</button></h1>
          )}
          {msg && <p className="muted small" role="status">{msg}</p>}
          <dl className="details">
            <div><dt>Email</dt><dd>{user.email}</dd></div>
            <div><dt>Sign-in</dt><dd>{[user.hasPassword && 'Email and password', user.hasGoogle && 'Google'].filter(Boolean).join(', ')}</dd></div>
            <div><dt>Joined</dt><dd>{date(user.createdAt)}</dd></div>
          </dl>
        </div>
      </section>
      <h2 className="section-title">Reading stats</h2>
      <div className="stats">
        <div className="panel stat"><span className="big">{stats.uploads}</span><span>documents uploaded</span></div>
        <div className="panel stat"><span className="big">{stats.completed}</span><span>quizzes finished</span></div>
        <div className="panel stat"><span className="big">{stats.questionsAnswered}</span><span>questions answered</span></div>
        <div className="panel stat"><span className="big">{Math.round(stats.avgScore)}%</span><span>average score</span></div>
      </div>
    </div>
  )
}
