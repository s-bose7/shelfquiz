import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, pct, seconds, type Attempt, type Question } from '../api'
import { BookCover, Stars } from '../components/ui'
import { startQuiz } from './Uploads'
import { LoadError } from '../components/StatusPage'

type Data = { attempt: Attempt; questions: Question[]; openAttempt?: number | null }
const LETTERS = ['A', 'B', 'C', 'D']

export default function QuizPage() {
  const { id } = useParams()
  const [data, setData] = useState<Data | null>(null)
  const [error, setError] = useState('')
  const [loadErr, setLoadErr] = useState<unknown>(null)
  const [idx, setIdx] = useState(0)
  const [picked, setPicked] = useState<Record<number, number>>({}) // choice before submitting
  const [busy, setBusy] = useState(false)
  const [confirmFinish, setConfirmFinish] = useState(false)
  const nav = useNavigate()

  useEffect(() => {
    setData(null); setIdx(0); setPicked({}); setConfirmFinish(false)
    api<Data>(`/api/attempts/${id}`).then(d => {
      setData(d)
      const firstOpen = d.questions.findIndex(q => q.choice === null)
      setIdx(firstOpen < 0 ? 0 : firstOpen) // resume where they left off
    }).catch(setLoadErr)
  }, [id])

  if (loadErr && !data) return <LoadError err={loadErr} />
  if (!data) return <p className="muted">Loading quiz…</p>
  const { attempt, questions } = data
  if (attempt.finishedAt) return <Result data={data} onRetake={async () => nav(`/quiz/${await startQuiz(attempt.quizId)}`)} />

  const q = questions[idx]
  const answered = q.choice !== null
  const unanswered = questions.filter(x => x.choice === null).length

  const submit = async () => {
    const choice = picked[q.id]
    if (choice === undefined) return
    setBusy(true); setError('')
    try {
      const r = await api<{ correct: boolean; answer: number; explanation: string; score: number; answered: number }>(
        `/api/attempts/${attempt.id}/answers`, { method: 'POST', body: { questionId: q.id, choice } })
      setData({
        attempt: { ...attempt, correct: r.score, answered: r.answered },
        questions: questions.map(x => (x.id === q.id ? { ...x, choice, answer: r.answer, explanation: r.explanation } : x)),
      })
    } catch (e) { setError((e as Error).message) } finally { setBusy(false) }
  }

  const finish = async () => {
    if (unanswered && !confirmFinish) { setConfirmFinish(true); return }
    setBusy(true)
    try {
      await api(`/api/attempts/${attempt.id}/finish`, { method: 'POST' })
      setData(await api<Data>(`/api/attempts/${attempt.id}`))
    } catch (e) { setError((e as Error).message) } finally { setBusy(false) }
  }

  return (
    <div className="quiz">
      <div className="quiz-head panel">
        <div className="quiz-book">
          <BookCover title={attempt.bookTitle} size="sm" />
          <div><h1>{attempt.quizTitle}</h1><p className="muted"><Link to={`/books/${attempt.uploadId}`}>{attempt.bookTitle}</Link></p></div>
        </div>
        <div className="scoreboard" aria-live="polite">
          <div><span className="big">{attempt.correct}</span><span className="muted">/ {attempt.answered} correct</span></div>
          <div className="muted small">{attempt.answered ? `${pct(attempt.correct, attempt.answered)}% so far` : 'Score appears after your first answer'}</div>
        </div>
      </div>

      <div className="progress" aria-hidden="true"><i style={{ width: `${pct(attempt.answered, attempt.total)}%` }} /></div>
      <div className="dots" aria-label="Questions">
        {questions.map((x, i) => (
          <button key={x.id} aria-label={`Question ${i + 1}`} aria-current={i === idx}
            className={`dot${i === idx ? ' cur' : ''}${x.choice === null ? '' : x.choice === x.answer ? ' ok' : ' bad'}`}
            onClick={() => setIdx(i)}>{i + 1}</button>
        ))}
      </div>

      <article className="panel question">
        <p className="q-count">Question {idx + 1} of {questions.length}</p>
        <h2 className="q-text">{q.prompt}</h2>
        <div className="options" role="radiogroup">
          {q.options.map((o, i) => {
            const state = !answered ? (picked[q.id] === i ? ' sel' : '') : i === q.answer ? ' right' : i === q.choice ? ' wrong' : ' dim'
            return (
              <button key={i} role="radio" aria-checked={(answered ? q.choice : picked[q.id]) === i} disabled={answered || busy}
                className={`option${state}`} onClick={() => setPicked({ ...picked, [q.id]: i })}>
                <span className="letter">{LETTERS[i]}</span><span>{o}</span>
              </button>
            )
          })}
        </div>
        {answered ? (
          <div className={`verdict ${q.choice === q.answer ? 'ok' : 'bad'}`}>
            <strong>{q.choice === q.answer ? 'Correct.' : `Not quite. The answer is ${LETTERS[q.answer!]}.`}</strong>
            {q.explanation && <span>{q.explanation}</span>}
          </div>
        ) : (
          <button className="btn btn-primary" onClick={submit} disabled={picked[q.id] === undefined || busy}>{busy ? 'Checking…' : 'Submit answer'}</button>
        )}
        {error && <p className="form-error">{error}</p>}
      </article>

      <div className="quiz-nav">
        <button className="btn" onClick={() => { setIdx(idx - 1); setConfirmFinish(false) }} disabled={idx === 0}>← Previous</button>
        {idx < questions.length - 1
          ? <button className="btn" onClick={() => { setIdx(idx + 1); setConfirmFinish(false) }}>Next →</button>
          : <button className="btn btn-primary" onClick={finish} disabled={busy}>Finish quiz</button>}
      </div>
      {confirmFinish && (
        <div className="confirm panel">
          <p>{unanswered} question{unanswered > 1 ? 's are' : ' is'} unanswered and will count as wrong.</p>
          <div className="row"><button className="btn btn-primary" onClick={finish} disabled={busy}>Finish anyway</button><button className="btn" onClick={() => setConfirmFinish(false)}>Keep going</button></div>
        </div>
      )}
      {idx < questions.length - 1 && unanswered === 0 && (
        <p className="center"><button className="btn btn-primary" onClick={finish} disabled={busy}>All answered. Finish quiz</button></p>
      )}
    </div>
  )
}

function Result({ data, onRetake }: { data: Data; onRetake: () => void }) {
  const { attempt: a, questions } = data
  const score = pct(a.correct, a.total)
  return (
    <div className="quiz">
      <div className="panel result">
        <BookCover title={a.bookTitle} size="lg" />
        <div>
          <p className="muted small upper">Quiz complete</p>
          <h1>{a.quizTitle}</h1>
          <p className="muted">{a.bookTitle}</p>
          <div className="final"><span className="big">{a.correct}<small>/{a.total}</small></span><span className="pctbig">{score}%</span></div>
          <p className="rating"><Stars score={score} /> <span>Time taken {seconds(a.activeSeconds ?? 0)}</span></p>
          <p>{score >= 95 ? 'You know this. Retake it in a week to keep it that way.' : score >= 70 ? 'Solid. Review the misses below, then retake.' : 'Worth another read of the parts you missed, then retake.'}</p>
          <div className="row"><button className="btn btn-primary" onClick={onRetake}>{data.openAttempt ? 'Continue quiz' : 'Retake quiz'}</button><Link className="btn" to={`/books/${a.uploadId}`}>All chapters</Link><Link className="btn" to="/history">Quiz History</Link></div>
        </div>
      </div>
      <h2 className="section-title">Review</h2>
      <ol className="review">
        {questions.map(q => {
          const ok = q.choice === q.answer
          return (
            <li key={q.id} className={`panel ${ok ? 'ok' : 'bad'}`}>
              <p className="q-text-sm">{q.prompt}</p>
              <p className="small">
                {q.choice === null ? <span className="bad-txt">Not answered.</span> : !ok && <span className="bad-txt">You said {LETTERS[q.choice]}: {q.options[q.choice]}. </span>}
                <span className="ok-txt">Answer {LETTERS[q.answer!]}: {q.options[q.answer!]}</span>
              </p>
              {q.explanation && <p className="muted small">{q.explanation}</p>}
            </li>
          )
        })}
      </ol>
    </div>
  )
}
