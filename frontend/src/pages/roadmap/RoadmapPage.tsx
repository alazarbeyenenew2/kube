import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, ApiError } from '../../services/api'
import type { ModuleItem, Roadmap } from '../../types/api'
import { ErrorState, Loading, ProgressBar, StateBadge, StateIcon } from '../../components/ui/ui'

export function RoadmapPage() {
  const [r, setR] = useState<Roadmap | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const load = () => { setErr(null); api.roadmap().then(setR).catch((e) => setErr(e instanceof ApiError ? e.message : String(e))) }
  useEffect(load, [])
  if (err) return <ErrorState message={err} onRetry={load} />
  if (!r) return <Loading />
  return (
    <div className="mx-auto max-w-4xl px-5 py-8">
      <h1 className="text-2xl font-bold tracking-tight">{r.course.title}</h1>
      <p className="mt-1 max-w-2xl text-ink-2">{r.course.description}</p>
      <p className="mt-2 text-sm text-ink-3">{r.course.level} · about {r.course.est_hours} hours</p>
      <div className="mt-4 rounded-xl border border-line bg-panel p-4 text-sm text-ink-2">
        <strong className="text-ink">How unlocking works:</strong> lessons open one after another. A module's challenges open when its lessons are done.
        The next module opens when every lesson and challenge in the previous one is complete. Completed content stays open for review.
      </div>
      <ol className="relative mt-8 space-y-4 before:absolute before:left-[19px] before:top-2 before:h-[calc(100%-1rem)] before:w-px before:bg-line">
        {r.modules.map((m) => <ModuleCard key={m.id} m={m} />)}
      </ol>
    </div>
  )
}

function ModuleCard({ m }: { m: ModuleItem }) {
  const [open, setOpen] = useState(m.state === 'in_progress' || m.state === 'available')
  const lessonsDone = m.lessons.filter((l) => l.state === 'completed').length
  const chDone = m.challenges.filter((c) => c.state === 'completed').length
  return (
    <li className="relative pl-12">
      <span className={`absolute left-0 top-3 grid h-10 w-10 place-items-center rounded-full border bg-base font-mono text-sm ${m.state === 'completed' ? 'border-ok text-ok' : m.state === 'locked' || m.state === 'coming_soon' ? 'border-line text-ink-3' : 'border-accent text-accent'}`}>
        {m.state === 'completed' ? '✓' : m.position}
      </span>
      <div className={`rounded-xl border bg-panel ${m.state === 'coming_soon' ? 'border-dashed border-line opacity-75' : 'border-line'}`}>
        <button className="flex w-full items-start gap-3 p-4 text-left" onClick={() => setOpen(!open)} aria-expanded={open}>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2"><h2 className="font-semibold">{m.title}</h2><StateBadge state={m.state} /></div>
            <p className="mt-0.5 text-sm text-ink-2">{m.goal}</p>
            {m.state !== 'coming_soon' && (
              <div className="mt-2 flex flex-wrap gap-x-4 text-xs text-ink-3">
                <span>Lessons {lessonsDone}/{m.lessons.length}</span><span>Challenges {chDone}/{m.challenges.length}</span>
              </div>
            )}
            {m.state !== 'coming_soon' && <ProgressBar value={m.total ? (m.done / m.total) * 100 : 0} className="mt-2 max-w-xs" tone="ok" />}
          </div>
          <span className="text-ink-3" aria-hidden>{open ? '−' : '+'}</span>
        </button>
        {open && (
          <div className="border-t border-line px-4 py-3">
            {m.unlock_hint && <p className="mb-2 text-xs text-warn">{m.unlock_hint}</p>}
            {m.state === 'coming_soon' ? (
              <>
                <p className="text-sm text-ink-2">{m.summary}</p>
                <p className="mt-2 text-xs font-semibold uppercase tracking-wide text-ink-3">Planned</p>
                <ul className="mt-1 list-disc pl-5 text-sm text-ink-3">{m.planned.map((p) => <li key={p}>{p}</li>)}</ul>
              </>
            ) : (
              <ul className="space-y-0.5">
                {m.lessons.map((l) => <Row key={l.id} to={`/lessons/${l.id}`} state={l.state} title={l.title} meta={`${l.est_minutes} min${l.has_lab ? ' · lab' : ''}`} />)}
                {m.challenges.map((c) => <Row key={c.id} to={`/challenges/${c.id}`} state={c.state} title={`★ ${c.title}`} meta={`${c.kind === 'lab' ? 'Lab' : 'Quiz'} challenge${c.attempts ? ` · best ${c.best_score}` : ''}`} />)}
              </ul>
            )}
          </div>
        )}
      </div>
    </li>
  )
}

function Row({ to, state, title, meta }: { to: string; state: ModuleItem['state']; title: string; meta: string }) {
  const inner = (
    <span className={`flex items-center gap-3 rounded-lg px-2 py-1.5 text-sm ${state === 'locked' ? 'text-ink-3' : 'hover:bg-panel-2'}`}>
      <StateIcon state={state} /><span className="flex-1">{title}</span><span className="text-xs text-ink-3">{meta}</span>
    </span>
  )
  return <li>{state === 'locked' ? inner : <Link to={to}>{inner}</Link>}</li>
}
