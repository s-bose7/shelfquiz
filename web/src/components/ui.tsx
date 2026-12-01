import Mascot from './Mascot'
import type { User } from '../api'

export function Avatar({ user, size = 40 }: { user: Pick<User, 'name' | 'avatarUrl'>; size?: number }) {
  if (user.avatarUrl) return <img className="avatar" src={user.avatarUrl} alt="" width={size} height={size} referrerPolicy="no-referrer" />
  const initials = user.name.split(/\s+/).map(w => w[0]).slice(0, 2).join('').toUpperCase()
  return <span className="avatar avatar-text" style={{ width: size, height: size, fontSize: size * 0.4 }}>{initials}</span>
}

const COVERS = ['#7a3e2b', '#2f5d50', '#3d4f7c', '#8a6a2f', '#5b3a6e', '#2e5f73', '#7c4a4a', '#4f6b35']

// A generated cover: the PDF has no artwork we can trust, so colour comes from the title.
export function BookCover({ title, size = 'md' }: { title: string; size?: 'sm' | 'md' | 'lg' }) {
  let h = 0
  for (const c of title) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return (
    <div className={`cover cover-${size}`} style={{ background: COVERS[h % COVERS.length] }} aria-hidden="true">
      <span className="cover-rule" />
      <span className="cover-title">{title}</span>
      <span className="cover-rule" />
    </div>
  )
}

export type BadgeKind = 'pending' | 'taken' | 'processing' | 'failed'
const LABEL: Record<BadgeKind, string> = { pending: 'Pending', taken: 'Taken', processing: 'Processing', failed: 'Failed' }
export const Badge = ({ kind }: { kind: BadgeKind }) => <span className={`badge badge-${kind}`}>{LABEL[kind]}</span>

export function Stars({ score }: { score: number }) {
  // score 0-100 shown as 0-5 stars, the way a shelf shows a rating
  const filled = Math.round(score / 20)
  return (
    <span className="stars" aria-label={`${score}%`}>
      {[0, 1, 2, 3, 4].map(i => <span key={i} className={i < filled ? 'on' : ''}>★</span>)}
    </span>
  )
}

export const Empty = ({ title, children }: { title: string; children?: React.ReactNode }) => (
  <div className="empty"><Mascot mood="nap" size={130} /><h3>{title}</h3>{children}</div>
)
