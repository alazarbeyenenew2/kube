import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, ApiError } from '../../services/api'
import type { ProgressSummary } from '../../types/api'
import { useAuth } from '../../app/auth'
import { Card, ErrorState, Loading, ProgressBar, StateIcon } from '../../components/ui/ui'

const href = (n: { kind: string; id: string }) => `/${n.kind === 'lesson' ? 'lessons' : 'challenges'}/${n.id}`

export function DashboardPage() {
  const { user } = useAuth()
  const [p, setP] = useState<ProgressSummary | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const load = () => { setErr(null); api.progress().then(setP).catch((e) => setErr(e instanceof ApiError ? e.message : String(e))) }
  useEffect(load, [])
  if (err) return <ErrorState message={err} onRetry={load} />
  if (!p) return <Loading />
  const fresh = p.lessons_done === 0 && p.challenges_passed === 0
  return (
    <div className="mx-auto max-w-6xl px-5 py-8">
      <h1 className="text-2xl font-bold tracking-tight">{fresh ? `Welcome, ${user?.display_name}` : `Welcome back, ${user?.display_name}`}</h1>
      <p className="mt-1 text-ink-2">{p.course.title}</p>

      <div className="mt-6 grid gap-4 lg:grid-cols-3">
        <Card className="p-5 lg:col-span-2">
          <p className="text-xs font-semibold uppercase tracking-wide text-ink-3">{fresh ? 'Start here' : 'Continue learning'}</p>
          {p.next ? (
            <>
              <h2 className="mt-2 text-xl font-semibold">{p.next.title}</h2>
              {p.current_module && <p className="text-sm text-ink-3">Module {p.current_module.position} · {p.current_module.title}</p>}
              <Link to={href(p.next)} className="mt-4 inline-block rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-ink hover:bg-accent-strong">
                {p.next.kind === 'challenge' ? 'Open challenge' : fresh ? 'Start the first lesson' : 'Continue'} →
              </Link>
              {p.current_module && (
                <div className="mt-5">
                  <div className="flex justify-between text-xs text-ink-3"><span>{p.current_module.title}</span><span>{p.current_module.done}/{p.current_module.total}</span></div>
                  <ProgressBar value={(p.current_module.done / Math.max(1, p.current_module.total)) * 100} className="mt-1" tone="ok" />
                </div>
              )}
            </>
          ) : (
            <p className="mt-2 text-ok">You've completed everything available. New modules are coming soon!</p>
          )}
        </Card>
        <Card className="p-5">
          <p className="text-xs font-semibold uppercase tracking-wide text-ink-3">Course progress</p>
          <p className="mt-2 text-3xl font-bold">{p.percent}%</p>
          <ProgressBar value={p.percent} className="mt-2" />
          <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
            <div><dt className="text-ink-3">Lessons</dt><dd className="font-semibold">{p.lessons_done}/{p.lessons_total}</dd></div>
            <div><dt className="text-ink-3">Challenges</dt><dd className="font-semibold">{p.challenges_passed}/{p.challenges_total}</dd></div>
            <div><dt className="text-ink-3">Success rate</dt><dd className="font-semibold">{p.success_rate === null ? '—' : `${Math.round(p.success_rate * 100)}%`}</dd></div>
            <div><dt className="text-ink-3">Time spent</dt><dd className="font-semibold">{p.time_spent_minutes} min</dd></div>
          </dl>
        </Card>
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-2">
        <Card className="p-5">
          <h2 className="font-semibold">Recent attempts</h2>
          {p.recent_attempts.length === 0 ? <p className="mt-2 text-sm text-ink-3">No challenge attempts yet. Each module ends with one.</p> : (
            <ul className="mt-3 space-y-1.5">
              {p.recent_attempts.map((a) => (
                <li key={a.id}>
                  <Link to={`/challenges/${a.challenge_id}`} className="flex items-center gap-3 rounded-lg border border-line px-3 py-2 text-sm hover:border-line-strong">
                    <span className={a.passed ? 'text-ok' : 'text-bad'} aria-label={a.passed ? 'passed' : 'not passed'}>{a.passed ? '✓' : '✕'}</span>
                    <span className="flex-1 truncate">{a.challenge_title}</span>
                    <span className="text-xs text-ink-3">{a.passed_count}/{a.total_count}</span>
                    <span className="w-8 text-right font-semibold">{a.score}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card className="p-5">
          <h2 className="font-semibold">Completed modules</h2>
          {p.completed_modules.length === 0 ? <p className="mt-2 text-sm text-ink-3">Finish every lesson and challenge in a module to complete it and unlock the next one.</p> : (
            <ul className="mt-3 space-y-1.5">
              {p.completed_modules.map((m) => <li key={m.id} className="flex items-center gap-2 text-sm"><StateIcon state="completed" />{m.title}</li>)}
            </ul>
          )}
          <Link to="/roadmap" className="mt-4 inline-block text-sm text-accent underline">View the full roadmap</Link>
        </Card>
      </div>
    </div>
  )
}
