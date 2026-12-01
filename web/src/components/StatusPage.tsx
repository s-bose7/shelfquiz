import { Component, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { ApiError } from '../api'
import Mascot from './Mascot'

export function NotFound() {
  return (
    <div className="status-page">
      <Mascot mood="lost" size={200} />
      <p className="status-code">404</p>
      <h1>This page isn't on the shelf.</h1>
      <p className="muted">The link may be old, or the page was moved or never existed.</p>
      <Link className="btn btn-primary" to="/">Back to home</Link>
    </div>
  )
}

export function ServerError({ onRetry }: { onRetry?: () => void }) {
  return (
    <div className="status-page">
      <Mascot mood="oops" size={200} />
      <p className="status-code">500</p>
      <h1>Something went wrong on our side.</h1>
      <p className="muted">Your progress is saved. Try again in a moment.</p>
      <div className="row">
        <button className="btn btn-primary" onClick={onRetry ?? (() => location.reload())}>Try again</button>
        <Link className="btn" to="/">Back to home</Link>
      </div>
    </div>
  )
}

// LoadError picks the page for a failed page load: 404 for "not found", else 500.
export function LoadError({ err }: { err: unknown }) {
  return err instanceof ApiError && err.status === 404 ? <NotFound /> : <ServerError />
}

// ErrorBoundary catches a crash anywhere in the page and shows the 500 page.
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }
  static getDerivedStateFromError() { return { failed: true } }
  componentDidCatch(e: unknown) { console.error(e) }
  render() { return this.state.failed ? <ServerError /> : this.props.children }
}
