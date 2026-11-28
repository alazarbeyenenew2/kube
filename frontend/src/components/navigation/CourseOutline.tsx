import { Link } from 'react-router-dom'
import type { ModuleItem } from '../../types/api'
import { ProgressBar, StateIcon } from '../ui/ui'

/** Left-hand outline of the current module, with every lesson and challenge. */
export function CourseOutline({ module, activeId }: { module: ModuleItem; activeId: string }) {
  const items = [
    ...module.lessons.map((l) => ({ ...l, kind: 'lesson' as const, sub: `${l.est_minutes} min${l.has_lab ? ' · lab' : ''}` })),
    ...module.challenges.map((c) => ({ ...c, kind: 'challenge' as const, sub: c.kind === 'lab' ? 'Lab challenge' : 'Quiz challenge' })),
  ]
  return (
    <nav aria-label="Module outline" className="p-3">
      <Link to="/roadmap" className="text-xs text-ink-3 hover:text-ink">← Roadmap</Link>
      <p className="mt-2 text-[11px] uppercase tracking-wide text-ink-3">Module {module.position}</p>
      <h2 className="text-sm font-semibold">{module.title}</h2>
      <ProgressBar value={module.total ? (module.done / module.total) * 100 : 0} className="mt-2" tone="ok" />
      <p className="mt-1 text-[11px] text-ink-3">{module.done} of {module.total} complete</p>
      <ol className="mt-3 space-y-0.5">
        {items.map((it) => {
          const locked = it.state === 'locked'
          const active = it.id === activeId
          const inner = (
            <span className={`flex items-start gap-2 rounded-lg px-2 py-1.5 text-sm ${active ? 'bg-panel-2 text-ink' : locked ? 'text-ink-3' : 'text-ink-2 hover:bg-panel-2/60 hover:text-ink'}`}>
              <StateIcon state={it.state} className="mt-0.5 h-4 w-4 shrink-0" />
              <span className="min-w-0">
                <span className="block leading-snug">{it.kind === 'challenge' && <span className="mr-1 text-warn">★</span>}{it.title}</span>
                <span className="block text-[11px] text-ink-3">{it.sub}</span>
              </span>
            </span>
          )
          return (
            <li key={it.id}>
              {locked ? <span aria-disabled title={it.kind === 'challenge' ? 'Finish the lessons in this module first' : 'Finish the previous lesson first'}>{inner}</span>
                : <Link to={`/${it.kind === 'lesson' ? 'lessons' : 'challenges'}/${it.id}`} aria-current={active ? 'page' : undefined}>{inner}</Link>}
            </li>
          )
        })}
      </ol>
      {module.unlock_hint && <p className="mt-3 rounded-lg border border-line p-2 text-[11px] text-ink-3">{module.unlock_hint}</p>}
    </nav>
  )
}
