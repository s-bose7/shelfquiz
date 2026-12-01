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
import { ErrorBoundary, NotFound } from './components/StatusPage'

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
        <ErrorBoundary>
        <Routes>
          <Route path="/login" element={user ? <Navigate to="/" replace /> : <Login />} />
          <Route path="/signup" element={user ? <Navigate to="/" replace /> : <Signup />} />
          <Route path="/" element={guard(<Home />)} />
          <Route path="/uploads" element={guard(<Uploads />)} />
          <Route path="/history" element={guard(<History />)} />
          <Route path="/books/:id" element={guard(<Book />)} />
          <Route path="/quiz/:id" element={guard(<QuizPage />)} />
          <Route path="/profile" element={guard(<Profile />)} />
          <Route path="*" element={<NotFound />} />
        </Routes>
        </ErrorBoundary>
      </main>
      <Footer />
    </AuthCtx.Provider>
  )
}

function Footer() {
  return (
    <footer className="site-footer">
      <span>
        Made by{' '}
        <a href="https://github.com/s-bose7" target="_blank" rel="noreferrer">
          <svg width="14" height="14" viewBox="0 0 16 16" aria-hidden="true"><path fill="currentColor" d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>
          @s-bose7
        </a>
      </span>
      <span className="sep" aria-hidden="true">·</span>
      <a href="https://github.com/s-bose7/shelfquiz" target="_blank" rel="noreferrer">Source code</a>
      <span className="sep" aria-hidden="true">·</span>
      <span>© {new Date().getFullYear()} Shelfquiz</span>
    </footer>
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
