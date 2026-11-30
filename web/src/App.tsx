import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { Link, Navigate, NavLink, Route, Routes, useNavigate } from 'react-router-dom'
import { api, type User } from './api'
import { Avatar } from './components/ui'
import Home from './pages/Home'
import { Login, Signup } from './pages/Auth'
import Uploads from './pages/Uploads'
import History from './pages/History'
import QuizPage from './pages/Quiz'
import Profile from './pages/Profile'
import Book from './pages/Book'

type AuthState = { user: User | null; refresh: () => Promise<void>; logout: () => Promise<void> }
const AuthCtx = createContext<AuthState>(null!)
// eslint-disable-next-line react-refresh/only-export-components
export const useAuth = () => useContext(AuthCtx)

export default function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const refresh = useCallback(async () => {
    try { setUser((await api<{ user: User }>('/api/me')).user) } catch { setUser(null) }
  }, [])
  const logout = useCallback(async () => {
    await api('/api/auth/logout', { method: 'POST' }).catch(() => {})
    setUser(null)
  }, [])
  useEffect(() => { refresh() }, [refresh])

  if (user === undefined) return <div className="boot">Loading…</div>
  const guard = (el: React.ReactElement) => (user ? el : <Navigate to="/login" replace />)

  return (
    <AuthCtx.Provider value={{ user, refresh, logout }}>
      <NavBar />
      <main className="page">
        <Routes>
          <Route path="/login" element={user ? <Navigate to="/" replace /> : <Login />} />
          <Route path="/signup" element={user ? <Navigate to="/" replace /> : <Signup />} />
          <Route path="/" element={guard(<Home />)} />
          <Route path="/uploads" element={guard(<Uploads />)} />
          <Route path="/history" element={guard(<History />)} />
          <Route path="/books/:id" element={guard(<Book />)} />
          <Route path="/quiz/:id" element={guard(<QuizPage />)} />
          <Route path="/profile" element={guard(<Profile />)} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </AuthCtx.Provider>
  )
}

function NavBar() {
  const { user, logout } = useAuth()
  const [open, setOpen] = useState(false)
  const menu = useRef<HTMLDivElement>(null)
  const nav = useNavigate()
  useEffect(() => {
    const close = (e: MouseEvent) => { if (!menu.current?.contains(e.target as Node)) setOpen(false) }
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', close); document.addEventListener('keydown', esc)
    return () => { document.removeEventListener('mousedown', close); document.removeEventListener('keydown', esc) }
  }, [])

  return (
    <header className="topbar">
      <div className="topbar-inner">
        <Link to="/" className="logo">shelf<b>quiz</b></Link>
        {user && (
          <nav className="mainnav">
            <NavLink to="/" end>Home</NavLink>
            <NavLink to="/uploads">My Uploads</NavLink>
            <NavLink to="/history">Quiz History</NavLink>
          </nav>
        )}
        {user && (
          <div className="usermenu" ref={menu}>
            <button className="avatar-btn" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(o => !o)} aria-label="Account menu">
              <Avatar user={user} size={32} />
              <span className="caret" aria-hidden="true">▾</span>
            </button>
            {open && (
              <div className="dropdown" role="menu">
                <div className="dropdown-head"><strong>{user.name}</strong><span>{user.email}</span></div>
                <Link role="menuitem" to="/profile" onClick={() => setOpen(false)}>Profile</Link>
                <Link role="menuitem" to="/uploads" onClick={() => setOpen(false)}>My Uploads</Link>
                <Link role="menuitem" to="/history" onClick={() => setOpen(false)}>Quiz History</Link>
                <button role="menuitem" onClick={async () => { setOpen(false); await logout(); nav('/login') }}>Sign out</button>
              </div>
            )}
          </div>
        )}
      </div>
    </header>
  )
}
