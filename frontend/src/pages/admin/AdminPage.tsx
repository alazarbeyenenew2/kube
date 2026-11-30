import { type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, NavLink, Route, Routes, useLocation, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError, type AdminAnalytics, type AdminCourse, type AdminMeta, type AuditEvent } from '../../services/api'
import { Button, ConfirmDialog, ErrorState, Spinner } from '../../components/ui/ui'

// ---- icons ---------------------------------------------------------------------------

const paths: Record<string, string> = {
  content: 'M4 5h16M4 12h16M4 19h10',
  analytics: 'M5 20V10m7 10V4m7 16v-7',
  audit: 'M12 8v4l2.5 2.5M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z',
  module: 'M3 7l9-4 9 4-9 4-9-4Zm0 5 9 4 9-4M3 17l9 4 9-4',
  lesson: 'M4 5a2 2 0 0 1 2-2h12v16H6a2 2 0 0 0-2 2V5Zm0 14a2 2 0 0 1 2-2h12',
  challenge: 'M12 3l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.4 6.8 19.1l1-5.8L3.5 9.2l5.9-.9L12 3Z',
  edit: 'M4 20h4L19 9l-4-4L4 16v4Zm9-13 4 4',
  eye: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Zm10 3a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
  trash: 'M4 7h16M9 7V4h6v3m-8 0 1 13h8l1-13',
  up: 'M12 19V5m-6 6 6-6 6 6',
  down: 'M12 5v14m6-6-6 6-6-6',
  plus: 'M12 5v14M5 12h14',
  search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14Zm10 3-5-5',
  chevron: 'M9 6l6 6-6 6',
  users: 'M16 19v-1a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v1m18 0v-1a4 4 0 0 0-3-3.9M9 10a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm7-7.9a4 4 0 0 1 0 7.8',
  pulse: 'M3 12h4l3-8 4 16 3-8h4',
  check: 'M5 12l5 5L20 7',
  book: 'M12 6.5C10.5 5 8 4.5 4 4.5v14c4 0 6.5.5 8 2 1.5-1.5 4-2 8-2v-14c-4 0-6.5.5-8 2Zm0 0v14',
  draft: 'M12 3v4m0 10v4M3 12h4m10 0h4M5.6 5.6l2.8 2.8m7.2 7.2 2.8 2.8m0-12.8-2.8 2.8m-7.2 7.2-2.8 2.8',
  arrowLeft: 'M19 12H5m6-6-6 6 6 6',
  code: 'M8 8l-4 4 4 4m8-8 4 4-4 4M14 4l-4 16',
}

function Icon({ name, className = 'h-4 w-4' }: { name: keyof typeof paths | string; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d={paths[name]} />
    </svg>
  )
}

const errMsg = (e: unknown) => (e instanceof ApiError ? e.message : String((e as Error)?.message ?? e))

// ---- layout --------------------------------------------------------------------------

const navItems = [
  { to: '/admin', end: true, icon: 'content', label: 'Content', desc: 'Courses, modules, lessons & challenges' },
  { to: '/admin/analytics', icon: 'analytics', label: 'Analytics', desc: 'Learner activity and outcomes' },
  { to: '/admin/audit', icon: 'audit', label: 'Audit log', desc: 'Every administrative change' },
]

export function AdminPage() {
  return (
    <div className="mx-auto flex max-w-[1600px] flex-col lg:flex-row">
      <aside className="border-b border-line lg:sticky lg:top-14 lg:h-[calc(100vh-3.5rem)] lg:w-60 lg:shrink-0 lg:border-b-0 lg:border-r">
        <div className="hidden px-5 pb-2 pt-6 lg:block">
          <p className="text-[10px] font-semibold uppercase tracking-[0.14em] text-ink-3">Admin console</p>
        </div>
        <nav className="flex gap-1 overflow-x-auto px-3 py-2 lg:flex-col lg:py-0" aria-label="Admin">
          {navItems.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.end}
              className={({ isActive }) => `group relative flex shrink-0 items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition ${isActive ? 'bg-accent/10 text-ink' : 'text-ink-2 hover:bg-panel-2 hover:text-ink'}`}>
              {({ isActive }) => (
                <>
                  {isActive && <span className="absolute inset-y-1.5 left-0 hidden w-0.5 rounded-full bg-accent lg:block" />}
                  <Icon name={n.icon} className={`h-4 w-4 ${isActive ? 'text-accent' : 'text-ink-3 group-hover:text-ink-2'}`} />
                  {n.label}
                </>
              )}
            </NavLink>
          ))}
        </nav>
        <div className="mx-5 mt-6 hidden rounded-lg border border-line bg-panel/60 p-3 text-[11px] leading-relaxed text-ink-3 lg:block">
          Content is validated on save and again on publish. Drafts are never visible to learners.
        </div>
      </aside>
      <div className="min-w-0 flex-1 px-5 py-6 lg:px-8">
        <Routes>
          <Route index element={<ContentTree />} />
          <Route path="edit/:kind/:id" element={<Editor />} />
          <Route path="new/:kind/:parent" element={<Editor create />} />
          <Route path="analytics" element={<Analytics />} />
          <Route path="audit" element={<Audit />} />
        </Routes>
      </div>
    </div>
  )
}

function PageHeader({ title, desc, actions, crumbs }: { title: ReactNode; desc?: ReactNode; actions?: ReactNode; crumbs?: ReactNode }) {
  return (
    <header className="mb-6 flex flex-wrap items-end gap-4 border-b border-line pb-5">
      <div className="min-w-0 flex-1">
        {crumbs && <div className="mb-1.5 flex items-center gap-1.5 text-xs text-ink-3">{crumbs}</div>}
        <h1 className="truncate text-xl font-semibold tracking-tight">{title}</h1>
        {desc && <p className="mt-1 text-sm text-ink-3">{desc}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  )
}

function Panel({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-xl border border-line bg-panel ${className}`}>{children}</div>
}

function Stat({ icon, label, value, hint, tone = 'accent' }: { icon: string; label: string; value: ReactNode; hint?: ReactNode; tone?: 'accent' | 'ok' | 'warn' }) {
  const t = { accent: 'bg-accent/10 text-accent', ok: 'bg-ok/10 text-ok', warn: 'bg-warn/10 text-warn' }[tone]
  return (
    <Panel className="kl-fade-up flex items-start gap-3 p-4">
      <span className={`grid h-9 w-9 shrink-0 place-items-center rounded-lg ${t}`}><Icon name={icon} /></span>
      <div className="min-w-0">
        <p className="text-xs font-medium text-ink-3">{label}</p>
        <p className="mt-0.5 text-2xl font-semibold tabular-nums tracking-tight">{value}</p>
        {hint && <p className="mt-0.5 text-[11px] text-ink-3">{hint}</p>}
      </div>
    </Panel>
  )
}

function Skeleton({ rows = 6 }: { rows?: number }) {
  return (
    <div className="space-y-2" role="status" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => <div key={i} className="kl-shimmer h-11 rounded-lg border border-line bg-panel" style={{ opacity: 1 - i * 0.12 }} />)}
    </div>
  )
}

function IconButton({ icon, label, onClick, to, tone = 'default', disabled }: {
  icon: string; label: string; onClick?: () => void; to?: string; tone?: 'default' | 'danger' | 'accent'; disabled?: boolean
}) {
  const cls = `grid h-7 w-7 place-items-center rounded-md transition disabled:pointer-events-none disabled:opacity-25 ${
    tone === 'danger' ? 'text-ink-3 hover:bg-bad/10 hover:text-bad' : tone === 'accent' ? 'text-ink-3 hover:bg-accent/10 hover:text-accent' : 'text-ink-3 hover:bg-panel-2 hover:text-ink'}`
  if (to) return <Link to={to} className={cls} title={label} aria-label={label}><Icon name={icon} /></Link>
  return <button type="button" className={cls} title={label} aria-label={label} onClick={onClick} disabled={disabled}><Icon name={icon} /></button>
}

const inputCls = 'w-full rounded-lg border border-line bg-base px-3 py-2 text-sm text-ink placeholder:text-ink-3 transition focus:border-accent/60 focus:outline-none focus:ring-2 focus:ring-accent/20'

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="block">
      <span className="text-xs font-medium text-ink-2">{label}</span>
      <div className="mt-1.5">{children}</div>
      {hint && <span className="mt-1 block text-[11px] text-ink-3">{hint}</span>}
    </label>
  )
}

function Toast({ msg, ok, onClose }: { msg: string | null; ok?: boolean; onClose: () => void }) {
  useEffect(() => { if (!msg) return; const t = setTimeout(onClose, 4500); return () => clearTimeout(t) }, [msg, onClose])
  if (!msg) return null
  return (
    <div role={ok ? 'status' : 'alert'} className={`kl-fade-up fixed bottom-5 right-5 z-50 flex max-w-sm items-start gap-2 rounded-lg border px-4 py-3 text-sm shadow-2xl shadow-black/40 ${ok ? 'border-ok/40 bg-[#0b1f1a] text-ok' : 'border-bad/40 bg-[#24111a] text-bad'}`}>
      <span className="flex-1">{msg}</span>
      <button onClick={onClose} className="text-ink-3 hover:text-ink" aria-label="Dismiss">✕</button>
    </div>
  )
}

// ---- content -------------------------------------------------------------------------

function useContent() {
  const [courses, setCourses] = useState<AdminCourse[] | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const load = useCallback(() => { api.admin.content().then((r) => { setCourses(r.courses); setErr(null) }).catch((e) => setErr(errMsg(e))) }, [])
  useEffect(load, [load])
  return { courses, err, load }
}

function StatusPill({ kind, id, published, onDone, onError }: { kind: string; id: string; published: boolean; onDone: () => void; onError: (m: string) => void }) {
  const [busy, setBusy] = useState(false)
  return (
    <button disabled={busy} onClick={async () => {
      setBusy(true)
      try { await api.admin.publish(kind, id, !published); onDone() } catch (e) { onError(errMsg(e)) } finally { setBusy(false) }
    }} className={`inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium transition ${published ? 'border-ok/30 bg-ok/10 text-ok hover:bg-ok/20' : 'border-line bg-panel-2 text-ink-3 hover:text-ink-2'}`}
      title={published ? 'Published — click to unpublish' : 'Draft — click to publish'}>
      {busy ? <Spinner className="h-2.5 w-2.5" /> : <span className={`h-1.5 w-1.5 rounded-full ${published ? 'bg-ok' : 'bg-ink-3'}`} />}
      {published ? 'Published' : 'Draft'}
    </button>
  )
}

type Filter = 'all' | 'published' | 'draft'
type Kind = 'module' | 'lesson' | 'challenge'

function ContentTree() {
  const { courses, err, load } = useContent()
  const [del, setDel] = useState<{ kind: string; id: string; title: string } | null>(null)
  const [newModule, setNewModule] = useState<{ course: string; id: string; title: string } | null>(null)
  const [toast, setToast] = useState<{ msg: string; ok?: boolean } | null>(null)
  const [q, setQ] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [open, setOpen] = useState<Record<string, boolean>>({})
  const closeToast = useCallback(() => setToast(null), [])
  const fail = useCallback((m: string) => setToast({ msg: m }), [])

  const stats = useMemo(() => {
    const mods = (courses ?? []).flatMap((c) => c.modules)
    const ls = mods.flatMap((m) => m.lessons)
    const cs = mods.flatMap((m) => m.challenges)
    const drafts = [...mods, ...ls, ...cs].filter((x) => !x.published).length
    return { mods: mods.length, lessons: ls.length, challenges: cs.length, drafts, minutes: ls.reduce((a, l) => a + l.est_minutes, 0) }
  }, [courses])

  if (err) return <ErrorState message={err} onRetry={load} />

  const move = async (kind: Kind, ids: string[], i: number, d: number) => {
    const j = i + d
    if (j < 0 || j >= ids.length) return
    const n = [...ids]; [n[i], n[j]] = [n[j], n[i]]
    try { await api.admin.reorder(kind, n); load() } catch (e) { fail(errMsg(e)) }
  }
  const needle = q.trim().toLowerCase()
  const keep = (x: { id: string; title: string; published: boolean }) =>
    (filter === 'all' || (filter === 'published') === x.published) && (!needle || x.title.toLowerCase().includes(needle) || x.id.includes(needle))
  const filtering = !!needle || filter !== 'all'
  const isOpen = (id: string) => open[id] ?? filtering
  const allOpen = courses?.every((c) => c.modules.every((m) => isOpen(m.id)))
  const setAll = (v: boolean) => setOpen(Object.fromEntries((courses ?? []).flatMap((c) => c.modules.map((m) => [m.id, v]))))

  return (
    <div>
      <PageHeader title="Content" desc="Structure, publish and order everything learners see."
        actions={courses?.length === 1 && <Button variant="primary" size="sm" onClick={() => setNewModule({ course: courses[0].id, id: '', title: '' })}><Icon name="plus" /> New module</Button>} />

      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <Stat icon="module" label="Modules" value={courses ? stats.mods : '—'} />
        <Stat icon="lesson" label="Lessons" value={courses ? stats.lessons : '—'} hint={courses ? `≈ ${Math.round(stats.minutes / 6) / 10} h of reading` : undefined} />
        <Stat icon="challenge" label="Challenges" value={courses ? stats.challenges : '—'} tone="ok" />
        <Stat icon="draft" label="Drafts" value={courses ? stats.drafts : '—'} hint="Not visible to learners" tone="warn" />
      </div>

      <div className="mt-6 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[220px] flex-1 sm:max-w-sm">
          <Icon name="search" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-3" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search by title or id…" aria-label="Search content" className={`${inputCls} pl-9`} />
        </div>
        <div className="flex rounded-lg border border-line bg-panel p-0.5 text-xs" role="radiogroup" aria-label="Status filter">
          {(['all', 'published', 'draft'] as Filter[]).map((f) => (
            <button key={f} role="radio" aria-checked={filter === f} onClick={() => setFilter(f)}
              className={`rounded-md px-3 py-1.5 capitalize transition ${filter === f ? 'bg-panel-2 text-ink shadow-sm' : 'text-ink-3 hover:text-ink-2'}`}>{f}</button>
          ))}
        </div>
        <button onClick={() => setAll(!allOpen)} className="ml-auto rounded-lg px-3 py-1.5 text-xs text-ink-3 hover:bg-panel-2 hover:text-ink">{allOpen ? 'Collapse all' : 'Expand all'}</button>
      </div>

      <div className="mt-4 space-y-6">
        {!courses ? <Skeleton /> : courses.map((c) => {
          const modIds = c.modules.map((m) => m.id)
          const mods = c.modules.filter((m) => !filtering || keep(m) || m.lessons.some(keep) || m.challenges.some(keep))
          return (
            <section key={c.id}>
              <div className="mb-2 flex flex-wrap items-center gap-2 px-1">
                <Icon name="book" className="h-4 w-4 text-ink-3" />
                <h2 className="text-sm font-semibold">{c.title}</h2>
                <span className="font-mono text-[11px] text-ink-3">{c.id}</span>
                <StatusPill kind="course" id={c.id} published={c.published} onDone={load} onError={fail} />
                {courses.length > 1 && <button onClick={() => setNewModule({ course: c.id, id: '', title: '' })} className="ml-auto inline-flex items-center gap-1 text-xs text-accent hover:underline"><Icon name="plus" className="h-3.5 w-3.5" /> Module</button>}
              </div>
              <Panel className="overflow-hidden">
                <div className="hidden grid-cols-[56px_minmax(0,1fr)_120px_110px_132px] items-center gap-3 border-b border-line bg-panel-2/50 px-4 py-2 text-[10px] font-semibold uppercase tracking-wider text-ink-3 md:grid">
                  <span>Order</span><span>Title</span><span>Items</span><span>Status</span><span className="text-right">Actions</span>
                </div>
                {mods.length === 0 && <p className="px-4 py-8 text-center text-sm text-ink-3">Nothing matches the current filter.</p>}
                {mods.map((m) => {
                  const mi = modIds.indexOf(m.id)
                  const ex = isOpen(m.id)
                  const ls = filtering ? m.lessons.filter(keep) : m.lessons
                  const cs = filtering ? m.challenges.filter(keep) : m.challenges
                  return (
                    <div key={m.id} className="border-b border-line last:border-b-0">
                      <div className="grid grid-cols-[56px_minmax(0,1fr)_auto] items-center gap-3 px-4 py-2.5 transition hover:bg-panel-2/40 md:grid-cols-[56px_minmax(0,1fr)_120px_110px_132px]">
                        <span className="flex items-center">
                          <IconButton icon="up" label="Move module up" disabled={mi === 0} onClick={() => move('module', modIds, mi, -1)} />
                          <IconButton icon="down" label="Move module down" disabled={mi === modIds.length - 1} onClick={() => move('module', modIds, mi, 1)} />
                        </span>
                        <button onClick={() => setOpen({ ...open, [m.id]: !ex })} aria-expanded={ex} className="flex min-w-0 items-center gap-2 text-left">
                          <Icon name="chevron" className={`h-3.5 w-3.5 shrink-0 text-ink-3 transition-transform duration-200 ${ex ? 'rotate-90' : ''}`} />
                          <span className="grid h-6 w-6 shrink-0 place-items-center rounded-md bg-panel-2 font-mono text-[11px] text-ink-2">{m.position}</span>
                          <span className="min-w-0">
                            <span className="block truncate text-sm font-medium">{m.title}</span>
                            <span className="block truncate font-mono text-[11px] text-ink-3">{m.id}{m.coming_soon && <span className="ml-2 rounded border border-dashed border-line px-1 font-sans text-[10px]">coming soon</span>}</span>
                          </span>
                        </button>
                        <span className="hidden text-xs text-ink-3 md:block">{m.lessons.length} lessons · {m.challenges.length} ch.</span>
                        <span className="hidden md:block"><StatusPill kind="module" id={m.id} published={m.published} onDone={load} onError={fail} /></span>
                        <span className="flex items-center justify-end gap-0.5">
                          <IconButton icon="edit" label="Edit module" to={`/admin/edit/module/${m.id}`} tone="accent" />
                          <IconButton icon="trash" label="Delete module" tone="danger" onClick={() => setDel({ kind: 'module', id: m.id, title: m.title })} />
                        </span>
                      </div>
                      {ex && (
                        <div className="kl-fade border-t border-line/60 bg-base/40">
                          {[...ls.map((l) => ({ kind: 'lesson' as const, item: l, ids: m.lessons.map((x) => x.id), meta: `${l.est_minutes} min` })),
                            ...cs.map((ch) => ({ kind: 'challenge' as const, item: ch, ids: m.challenges.map((x) => x.id), meta: String((ch.definition as { kind?: string }).kind ?? 'challenge') }))].map(({ kind, item, ids, meta }) => {
                            const i = ids.indexOf(item.id)
                            const route = kind === 'lesson' ? 'lessons' : 'challenges'
                            return (
                              <div key={item.id} className="group grid grid-cols-[56px_minmax(0,1fr)_auto] items-center gap-3 px-4 py-2 transition hover:bg-panel-2/40 md:grid-cols-[56px_minmax(0,1fr)_120px_110px_132px]">
                                <span className="flex items-center opacity-60 transition group-hover:opacity-100">
                                  <IconButton icon="up" label={`Move ${kind} up`} disabled={i === 0} onClick={() => move(kind, ids, i, -1)} />
                                  <IconButton icon="down" label={`Move ${kind} down`} disabled={i === ids.length - 1} onClick={() => move(kind, ids, i, 1)} />
                                </span>
                                <span className="flex min-w-0 items-center gap-2.5 pl-6">
                                  <Icon name={kind} className={`h-4 w-4 shrink-0 ${kind === 'challenge' ? 'text-warn' : 'text-ink-3'}`} />
                                  <Link to={`/admin/edit/${kind}/${item.id}`} className="min-w-0 hover:text-accent">
                                    <span className="block truncate text-sm">{item.title}</span>
                                    <span className="block truncate font-mono text-[11px] text-ink-3">{item.id}</span>
                                  </Link>
                                </span>
                                <span className={`hidden text-xs text-ink-3 md:block ${kind === 'challenge' ? 'capitalize' : ''}`}>{meta}</span>
                                <span className="hidden md:block"><StatusPill kind={kind} id={item.id} published={item.published} onDone={load} onError={fail} /></span>
                                <span className="flex items-center justify-end gap-0.5">
                                  <IconButton icon="eye" label="Preview as learner" to={`/${route}/${item.id}`} />
                                  <IconButton icon="edit" label={`Edit ${kind}`} to={`/admin/edit/${kind}/${item.id}`} tone="accent" />
                                  <IconButton icon="trash" label={`Delete ${kind}`} tone="danger" onClick={() => setDel({ kind, id: item.id, title: item.title })} />
                                </span>
                              </div>
                            )
                          })}
                          {ls.length + cs.length === 0 && <p className="py-3 pl-[104px] text-xs text-ink-3">{filtering ? 'No matching items.' : 'No content yet.'}</p>}
                          {!filtering && (
                            <div className="flex gap-2 py-2.5 pl-[104px]">
                              <Link to={`/admin/new/lesson/${m.id}`} className="inline-flex items-center gap-1 rounded-md border border-dashed border-line px-2.5 py-1 text-xs text-ink-2 transition hover:border-accent/50 hover:text-accent"><Icon name="plus" className="h-3.5 w-3.5" /> Lesson</Link>
                              <Link to={`/admin/new/challenge/${m.id}`} className="inline-flex items-center gap-1 rounded-md border border-dashed border-line px-2.5 py-1 text-xs text-ink-2 transition hover:border-warn/50 hover:text-warn"><Icon name="plus" className="h-3.5 w-3.5" /> Challenge</Link>
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  )
                })}
              </Panel>
            </section>
          )
        })}
      </div>

      {newModule && (
        <Modal title="New module" onClose={() => setNewModule(null)}>
          <form className="space-y-4" onSubmit={async (e) => {
            e.preventDefault()
            try {
              await api.admin.create('modules', { id: newModule.id, title: newModule.title, course_id: newModule.course, goal: '', summary: '', coming_soon: false, planned: [] })
              setNewModule(null); load(); setToast({ msg: 'Module created as a draft.', ok: true })
            } catch (er) { fail(errMsg(er)) }
          }}>
            <Field label="ID" hint="Lowercase slug. It cannot be changed later."><input autoFocus required value={newModule.id} onChange={(e) => setNewModule({ ...newModule, id: e.target.value })} placeholder="m14-operators" className={`${inputCls} font-mono`} /></Field>
            <Field label="Title"><input required value={newModule.title} onChange={(e) => setNewModule({ ...newModule, title: e.target.value })} placeholder="Operators" className={inputCls} /></Field>
            <div className="flex justify-end gap-2 pt-1">
              <Button type="button" variant="ghost" onClick={() => setNewModule(null)}>Cancel</Button>
              <Button type="submit" variant="primary">Create draft</Button>
            </div>
          </form>
        </Modal>
      )}

      <ConfirmDialog open={!!del} title={`Delete ${del?.kind} “${del?.title}”?`} confirmLabel="Delete permanently"
        body={<>This permanently deletes <span className="font-mono">{del?.id}</span>{del?.kind === 'module' ? ' and all of its lessons and challenges' : ''}, including learners' progress and attempts for it. This cannot be undone. Unpublishing is the safer option.</>}
        onCancel={() => setDel(null)} onConfirm={async () => { const d = del!; setDel(null); try { await api.admin.remove(d.kind, d.id); load(); setToast({ msg: `Deleted ${d.kind} ${d.id}.`, ok: true }) } catch (e) { fail(errMsg(e)) } }} />
      <Toast msg={toast?.msg ?? null} ok={toast?.ok} onClose={closeToast} />
    </div>
  )
}

function Modal({ title, children, onClose }: { title: string; children: ReactNode; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => { const d = ref.current; if (d && !d.open) d.showModal?.() }, [])
  return (
    <dialog ref={ref} onCancel={onClose} open={typeof HTMLDialogElement === 'undefined' ? true : undefined}
      className="kl-fade-up m-auto w-[min(92vw,440px)] rounded-xl border border-line bg-panel p-0 text-ink shadow-2xl backdrop:bg-black/60 backdrop:backdrop-blur-sm">
      <div className="flex items-center justify-between border-b border-line px-5 py-3">
        <h2 className="text-sm font-semibold">{title}</h2>
        <button onClick={onClose} className="text-ink-3 hover:text-ink" aria-label="Close">✕</button>
      </div>
      <div className="p-5">{children}</div>
    </dialog>
  )
}

// ---- editor --------------------------------------------------------------------------

const lessonTemplate = {
  summary: 'One sentence describing the lesson.',
  objectives: ['What the learner will be able to do'],
  lab_template: 'empty',
  sections: [
    { type: 'markdown', title: 'Concept', content: 'Explain the concept in plain language.' },
    { type: 'terminal_exercise', id: 'first-exercise', title: 'Practice', instructions: 'What to do in the terminal.', commands: ['kubectl get pods'], checks: [{ type: 'pod_exists', name: 'web' }] },
  ],
  knowledge_check: [{ id: 'q1', kind: 'single', prompt: 'Question?', options: ['A', 'B'], answer: [0], explanation: 'Why A is right.' }],
}

const challengeTemplate = {
  kind: 'lab',
  summary: 'One-line summary.',
  description: 'Task description in Markdown.',
  lab_template: 'empty',
  max_commands: 6,
  passing_score: 70,
  requirements: [{ type: 'pod_running', name: 'web' }],
  hints: ['Concept hint.', 'Which resource or command.', 'A partial command — not the full answer.'],
  solution_notes: 'Shown after a pass or 3 attempts.',
}

function JsonEditor({ value, onChange, label }: { value: string; onChange: (v: string) => void; label: string }) {
  const gutter = useRef<HTMLDivElement>(null)
  const lines = value.split('\n').length
  return (
    <div className="overflow-hidden rounded-lg border border-line bg-[#070c18] transition focus-within:border-accent/60 focus-within:ring-2 focus-within:ring-accent/20">
      <div className="flex h-[560px]">
        <div ref={gutter} aria-hidden className="select-none overflow-hidden border-r border-line bg-panel/40 px-2 py-3 text-right font-mono text-[12px] leading-[1.6] text-ink-3/60">
          {Array.from({ length: lines }, (_, i) => <div key={i}>{i + 1}</div>)}
        </div>
        <textarea aria-label={label} spellCheck={false} value={value} onChange={(e) => onChange(e.target.value)}
          onScroll={(e) => { if (gutter.current) gutter.current.scrollTop = e.currentTarget.scrollTop }}
          onKeyDown={(e) => {
            if (e.key === 'Tab') {
              e.preventDefault()
              const t = e.currentTarget; const { selectionStart: a, selectionEnd: b } = t
              onChange(value.slice(0, a) + '  ' + value.slice(b))
              requestAnimationFrame(() => { t.selectionStart = t.selectionEnd = a + 2 })
            }
          }}
          className="scroll-thin flex-1 resize-none bg-transparent px-3 py-3 font-mono text-[12px] leading-[1.6] text-ink outline-none" style={{ whiteSpace: 'pre', overflowWrap: 'normal' }} />
      </div>
    </div>
  )
}

function RefGroup({ title, children, defaultOpen }: { title: string; children: ReactNode; defaultOpen?: boolean }) {
  return (
    <details open={defaultOpen} className="group border-b border-line last:border-b-0">
      <summary className="flex cursor-pointer list-none items-center justify-between px-4 py-2.5 text-xs font-medium text-ink-2 hover:text-ink">
        {title}<Icon name="chevron" className="h-3.5 w-3.5 text-ink-3 transition-transform group-open:rotate-90" />
      </summary>
      <div className="px-4 pb-3 text-xs text-ink-2">{children}</div>
    </details>
  )
}

function Chips({ items }: { items: string[] }) {
  return <div className="flex flex-wrap gap-1">{items.map((i) => <code key={i} className="rounded border border-line bg-panel-2 px-1.5 py-0.5 font-mono text-[11px] text-ink-2">{i}</code>)}</div>
}

function Editor({ create }: { create?: boolean }) {
  const { kind = 'lesson', id = '', parent = '' } = useParams()
  const nav = useNavigate()
  const { courses, err, load } = useContent()
  const [meta, setMeta] = useState<AdminMeta | null>(null)
  const [title, setTitle] = useState('')
  const [newId, setNewId] = useState('')
  const [minutes, setMinutes] = useState(10)
  const [json, setJson] = useState('')
  const [mod, setMod] = useState({ goal: '', summary: '', coming_soon: false, planned: '' })
  const [status, setStatus] = useState<{ ok: boolean; lines: string[] } | null>(null)
  const [busy, setBusy] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const [dirty, setDirty] = useState(false)
  const touch = <T,>(f: (v: T) => void) => (v: T) => { f(v); setDirty(true) }

  useEffect(() => { api.admin.meta().then(setMeta).catch(() => {}) }, [])
  useEffect(() => {
    if (!courses || loaded) return
    const mods = courses.flatMap((c) => c.modules)
    if (create) {
      setJson(JSON.stringify(kind === 'lesson' ? lessonTemplate : challengeTemplate, null, 2))
    } else if (kind === 'module') {
      const m = mods.find((x) => x.id === id)
      if (m) { setTitle(m.title); setMod({ goal: m.goal, summary: m.summary, coming_soon: m.coming_soon, planned: m.planned.join('\n') }) }
    } else if (kind === 'lesson') {
      const l = mods.flatMap((m) => m.lessons).find((x) => x.id === id)
      if (l) { setTitle(l.title); setMinutes(l.est_minutes); setJson(JSON.stringify(l.body, null, 2)) }
    } else {
      const c = mods.flatMap((m) => m.challenges).find((x) => x.id === id)
      if (c) { setTitle(c.title); setJson(JSON.stringify(c.definition, null, 2)) }
    }
    setLoaded(true)
  }, [courses, loaded, create, kind, id])

  const parse = (): unknown | null => {
    try { return JSON.parse(json) } catch (e) { setStatus({ ok: false, lines: [`JSON syntax error: ${(e as Error).message}`] }); return null }
  }
  const validate = async () => {
    const body = parse(); if (body === null) return
    const r = await api.admin.validate(kind as 'lesson' | 'challenge', body)
    setStatus({ ok: r.ok, lines: r.ok ? ['Valid — ready to save.'] : r.errors ?? [] })
  }
  const format = () => { const b = parse(); if (b !== null) { setJson(JSON.stringify(b, null, 2)); setStatus(null) } }
  const save = async () => {
    if (!courses) return
    setBusy(true); setStatus(null)
    try {
      if (kind === 'module') {
        const m = courses.flatMap((c) => c.modules).find((x) => x.id === id)!
        await api.admin.update('modules', id, { course_id: m.course_id, title, goal: mod.goal, summary: mod.summary, coming_soon: mod.coming_soon, planned: mod.planned.split('\n').map((s) => s.trim()).filter(Boolean) })
      } else {
        const body = parse(); if (body === null) return
        const payload = kind === 'lesson'
          ? { id: create ? newId : id, module_id: parent, title, est_minutes: minutes, body }
          : { id: create ? newId : id, module_id: parent, title, definition: body }
        const coll = kind === 'lesson' ? 'lessons' : 'challenges'
        if (create) await api.admin.create(coll, payload)
        else await api.admin.update(coll, id, payload)
      }
      setDirty(false)
      setStatus({ ok: true, lines: [create ? 'Created as a draft. Publish it from the content list when ready.' : 'Saved.'] })
      if (create) nav(`/admin/edit/${kind}/${newId}`, { replace: true })
    } catch (e) {
      setStatus({ ok: false, lines: e instanceof ApiError ? e.message.split('; ') : [String(e)] })
    } finally { setBusy(false) }
  }
  const saveRef = useRef(save); saveRef.current = save
  useEffect(() => {
    const h = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); saveRef.current() } }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [])

  if (err) return <ErrorState message={err} onRetry={load} />
  if (!courses) return <Skeleton rows={8} />

  const item = courses.flatMap((c) => c.modules).flatMap((m) => [m, ...m.lessons, ...m.challenges]).find((x) => x.id === id)
  const kindLabel = kind[0].toUpperCase() + kind.slice(1)
  return (
    <div>
      <PageHeader
        crumbs={<><Link to="/admin" className="hover:text-ink">Content</Link><Icon name="chevron" className="h-3 w-3" /><span>{create ? `New ${kind}` : kindLabel}</span></>}
        title={<span className="flex items-center gap-2"><Icon name={kind} className={`h-5 w-5 ${kind === 'challenge' ? 'text-warn' : 'text-accent'}`} />{create ? `New ${kind}` : title || id}</span>}
        desc={!create && <span className="font-mono">{id}{item && <span className={`ml-2 font-sans ${item.published ? 'text-ok' : 'text-ink-3'}`}>· {item.published ? 'Published' : 'Draft'}</span>}</span>}
        actions={<>
          {dirty && <span className="kl-fade flex items-center gap-1.5 text-xs text-warn"><span className="h-1.5 w-1.5 rounded-full bg-warn" />Unsaved changes</span>}
          {!create && kind !== 'module' && <Link to={`/${kind === 'lesson' ? 'lessons' : 'challenges'}/${id}`} className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-sm text-ink-2 hover:bg-panel-2 hover:text-ink"><Icon name="eye" /> Preview</Link>}
          {kind !== 'module' && <Button onClick={validate}><Icon name="check" /> Validate</Button>}
          <Button variant="primary" onClick={save} busy={busy} title="Ctrl/⌘ + S">{create ? 'Create draft' : 'Save changes'}</Button>
        </>} />

      {status && (
        <div className={`kl-fade-up mb-5 rounded-lg border px-4 py-3 text-sm ${status.ok ? 'border-ok/40 bg-ok/5 text-ok' : 'border-bad/40 bg-bad/5 text-bad'}`} role="status">
          <p className="font-medium">{status.ok ? status.lines[0] : `${status.lines.length} problem${status.lines.length === 1 ? '' : 's'} found`}</p>
          {!status.ok && <ul className="mt-1.5 list-inside list-disc space-y-0.5 font-mono text-xs text-bad/90">{status.lines.map((l, i) => <li key={i}>{l}</li>)}</ul>}
        </div>
      )}

      <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_320px]">
        <div className="space-y-5">
          <Panel className="p-5">
            <h2 className="mb-4 text-xs font-semibold uppercase tracking-wider text-ink-3">Details</h2>
            <div className="grid gap-4 sm:grid-cols-2">
              {create && <Field label="ID" hint="Lowercase slug — permanent."><input className={`${inputCls} font-mono`} value={newId} onChange={(e) => touch(setNewId)(e.target.value)} placeholder="my-new-lesson" /></Field>}
              <div className={create || kind === 'lesson' ? '' : 'sm:col-span-2'}><Field label="Title"><input className={inputCls} value={title} onChange={(e) => touch(setTitle)(e.target.value)} /></Field></div>
              {kind === 'lesson' && <Field label="Estimated minutes"><input type="number" min={1} className={inputCls} value={minutes} onChange={(e) => touch(setMinutes)(Number(e.target.value))} /></Field>}
            </div>
            {kind === 'module' && (
              <div className="mt-4 space-y-4">
                <Field label="Goal"><input className={inputCls} value={mod.goal} onChange={(e) => touch(setMod)({ ...mod, goal: e.target.value })} /></Field>
                <Field label="Summary"><textarea className={inputCls} rows={3} value={mod.summary} onChange={(e) => touch(setMod)({ ...mod, summary: e.target.value })} /></Field>
                <Field label="Planned topics" hint="One per line."><textarea className={inputCls} rows={5} value={mod.planned} onChange={(e) => touch(setMod)({ ...mod, planned: e.target.value })} /></Field>
                <label className="flex items-start gap-3 rounded-lg border border-line bg-base/50 p-3 text-sm">
                  <input type="checkbox" className="mt-0.5 accent-[var(--color-accent)]" checked={mod.coming_soon} onChange={(e) => touch(setMod)({ ...mod, coming_soon: e.target.checked })} />
                  <span><span className="font-medium">Coming soon</span><span className="block text-xs text-ink-3">Shown on the roadmap, never blocks progress.</span></span>
                </label>
              </div>
            )}
          </Panel>
          {kind !== 'module' && (
            <Panel className="p-5">
              <div className="mb-3 flex items-center gap-2">
                <h2 className="text-xs font-semibold uppercase tracking-wider text-ink-3">{kind === 'lesson' ? 'Lesson body' : 'Challenge definition'}</h2>
                <span className="rounded bg-panel-2 px-1.5 py-0.5 font-mono text-[10px] text-ink-3">JSON</span>
                <button onClick={format} className="ml-auto inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs text-ink-3 hover:bg-panel-2 hover:text-ink"><Icon name="code" className="h-3.5 w-3.5" /> Format</button>
              </div>
              <JsonEditor label={kind === 'lesson' ? 'Lesson body (JSON)' : 'Challenge definition (JSON)'} value={json} onChange={touch(setJson)} />
              <p className="mt-2 text-[11px] text-ink-3">Tab inserts two spaces · Ctrl/⌘ + S saves</p>
            </Panel>
          )}
        </div>
        <Panel className="h-fit overflow-hidden xl:sticky xl:top-20">
          <div className="border-b border-line px-4 py-3">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-ink-3">Reference</h3>
          </div>
          {meta ? (
            <>
              <RefGroup title="Section types" defaultOpen><Chips items={meta.section_types} /></RefGroup>
              <RefGroup title="Widgets"><Chips items={meta.widgets} /></RefGroup>
              <RefGroup title="Lab templates">
                <ul className="space-y-1.5">{meta.lab_templates.map((t) => <li key={t.id}><code className="font-mono text-accent">{t.id}</code><span className="block text-ink-3">{t.description}</span></li>)}</ul>
              </RefGroup>
              <RefGroup title="Requirement types"><Chips items={meta.requirement_types} /></RefGroup>
              <RefGroup title="Question kinds"><Chips items={meta.question_kinds} /></RefGroup>
              <RefGroup title="Images in the virtual registry"><Chips items={meta.known_images} /></RefGroup>
            </>
          ) : <div className="p-4"><Skeleton rows={4} /></div>}
          <p className="border-t border-line bg-panel-2/30 px-4 py-3 text-[11px] leading-relaxed text-ink-3">Markdown is rendered without raw HTML; Mermaid runs in strict mode. Content is validated on save and again on publish.</p>
        </Panel>
      </div>
    </div>
  )
}

// ---- analytics -----------------------------------------------------------------------

function Meter({ value, tone }: { value: number; tone?: 'ok' | 'warn' | 'bad' | 'accent' }) {
  const v = Math.max(0, Math.min(1, value))
  const t = tone ?? (v >= 0.7 ? 'ok' : v >= 0.4 ? 'warn' : 'bad')
  const bg = { ok: 'bg-ok', warn: 'bg-warn', bad: 'bg-bad', accent: 'bg-accent' }[t]
  return (
    <div className="flex items-center gap-2">
      <div className="h-1.5 w-20 overflow-hidden rounded-full bg-line"><div className={`h-full rounded-full ${bg} transition-all duration-700`} style={{ width: `${v * 100}%` }} /></div>
      <span className="w-9 text-right tabular-nums">{Math.round(v * 100)}%</span>
    </div>
  )
}

type SortState<K> = { key: K; dir: 1 | -1 }

function Th<K extends string>({ k, sort, setSort, children, right }: { k: K; sort: SortState<K>; setSort: (s: SortState<K>) => void; children: ReactNode; right?: boolean }) {
  const active = sort.key === k
  return (
    <th className={`px-4 py-2.5 font-semibold ${right ? 'text-right' : ''}`} aria-sort={active ? (sort.dir === 1 ? 'ascending' : 'descending') : 'none'}>
      <button onClick={() => setSort({ key: k, dir: active ? (sort.dir === 1 ? -1 : 1) : -1 })} className={`inline-flex items-center gap-1 uppercase tracking-wider hover:text-ink ${active ? 'text-ink-2' : ''}`}>
        {children}<span className="text-[9px]">{active ? (sort.dir === 1 ? '▲' : '▼') : ''}</span>
      </button>
    </th>
  )
}

function sorted<T, K extends keyof T>(rows: T[], s: SortState<K>) {
  return [...rows].sort((a, b) => (a[s.key] > b[s.key] ? 1 : a[s.key] < b[s.key] ? -1 : 0) * s.dir)
}

function Analytics() {
  const [a, setA] = useState<AdminAnalytics | null>(null)
  const [err, setErr] = useState<string | null>(null)
  type CRow = AdminAnalytics['challenges'][number]
  type LRow = AdminAnalytics['lessons'][number] & { rate: number }
  const [cs, setCs] = useState<SortState<keyof CRow>>({ key: 'attempts', dir: -1 })
  const [lsort, setLsort] = useState<SortState<keyof LRow>>({ key: 'started', dir: -1 })
  const load = useCallback(() => { setErr(null); api.admin.analytics().then(setA).catch((e) => setErr(errMsg(e))) }, [])
  useEffect(load, [load])
  if (err) return <ErrorState message={err} onRetry={load} />

  const lessons: LRow[] = (a?.lessons ?? []).map((l) => ({ ...l, rate: l.started ? l.completed / l.started : 0 }))
  const attempts = a?.challenges.reduce((s, c) => s + c.attempts, 0) ?? 0
  const passed = a?.challenges.reduce((s, c) => s + c.passed_learners, 0) ?? 0
  const tried = a?.challenges.reduce((s, c) => s + c.learners, 0) ?? 0
  const activeShare = a && a.learners ? a.active_learners_7d / a.learners : 0

  return (
    <div>
      <PageHeader title="Analytics" desc="How learners move through the course and where they get stuck."
        actions={<Button size="sm" variant="ghost" onClick={() => { setA(null); load() }}>↻ Refresh</Button>} />
      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <Stat icon="users" label="Learners" value={a ? a.learners : '—'} />
        <Stat icon="pulse" label="Active (7 days)" value={a ? a.active_learners_7d : '—'} hint={a ? `${Math.round(activeShare * 100)}% of all learners` : undefined} tone="ok" />
        <Stat icon="challenge" label="Challenge attempts" value={a ? attempts : '—'} tone="warn" />
        <Stat icon="check" label="Overall pass rate" value={a ? (tried ? `${Math.round((passed / tried) * 100)}%` : '—') : '—'} hint="Learners who passed ÷ learners who tried" />
      </div>

      {!a ? <div className="mt-6"><Skeleton /></div> : (
        <div className="mt-6 space-y-6">
          <Panel className="overflow-hidden">
            <div className="flex items-center justify-between border-b border-line px-4 py-3">
              <h2 className="text-sm font-semibold">Challenges</h2>
              <span className="text-xs text-ink-3">Pass rate under 50% is highlighted</span>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[760px] text-left text-sm">
                <thead className="border-b border-line bg-panel-2/40 text-[10px] text-ink-3">
                  <tr>
                    <Th k="challenge_id" sort={cs} setSort={setCs}>Challenge</Th>
                    <Th k="learners" sort={cs} setSort={setCs} right>Learners</Th>
                    <Th k="attempts" sort={cs} setSort={setCs} right>Attempts</Th>
                    <Th k="pass_rate" sort={cs} setSort={setCs}>Pass rate</Th>
                    <Th k="avg_best_score" sort={cs} setSort={setCs} right>Avg score</Th>
                    <Th k="avg_hints" sort={cs} setSort={setCs} right>Avg hints</Th>
                    <Th k="avg_attempts_to_pass" sort={cs} setSort={setCs} right>Tries to pass</Th>
                  </tr>
                </thead>
                <tbody>
                  {a.challenges.length === 0 && <tr><td colSpan={7} className="px-4 py-8 text-center text-ink-3">No attempts yet.</td></tr>}
                  {sorted(a.challenges, cs).map((c) => (
                    <tr key={c.challenge_id} className={`border-b border-line/60 last:border-0 hover:bg-panel-2/40 ${c.pass_rate < 0.5 ? 'bg-warn/[0.03]' : ''}`}>
                      <td className="px-4 py-2.5"><Link to={`/admin/edit/challenge/${c.challenge_id}`} className="font-mono text-xs hover:text-accent">{c.challenge_id}</Link></td>
                      <td className="px-4 text-right tabular-nums">{c.learners}</td>
                      <td className="px-4 text-right tabular-nums">{c.attempts}</td>
                      <td className="px-4 text-xs"><Meter value={c.pass_rate} /></td>
                      <td className="px-4 text-right tabular-nums">{c.avg_best_score.toFixed(0)}</td>
                      <td className="px-4 text-right tabular-nums">{c.avg_hints.toFixed(1)}</td>
                      <td className="px-4 text-right tabular-nums">{c.avg_attempts_to_pass ? c.avg_attempts_to_pass.toFixed(1) : '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
          <Panel className="overflow-hidden">
            <div className="border-b border-line px-4 py-3"><h2 className="text-sm font-semibold">Lessons</h2></div>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[620px] text-left text-sm">
                <thead className="border-b border-line bg-panel-2/40 text-[10px] text-ink-3">
                  <tr>
                    <Th k="lesson_id" sort={lsort} setSort={setLsort}>Lesson</Th>
                    <Th k="started" sort={lsort} setSort={setLsort} right>Started</Th>
                    <Th k="completed" sort={lsort} setSort={setLsort} right>Completed</Th>
                    <Th k="rate" sort={lsort} setSort={setLsort}>Completion</Th>
                    <Th k="avg_minutes" sort={lsort} setSort={setLsort} right>Avg minutes</Th>
                  </tr>
                </thead>
                <tbody>
                  {lessons.length === 0 && <tr><td colSpan={5} className="px-4 py-8 text-center text-ink-3">No lesson activity yet.</td></tr>}
                  {sorted(lessons, lsort).map((l) => (
                    <tr key={l.lesson_id} className="border-b border-line/60 last:border-0 hover:bg-panel-2/40">
                      <td className="px-4 py-2.5"><Link to={`/admin/edit/lesson/${l.lesson_id}`} className="font-mono text-xs hover:text-accent">{l.lesson_id}</Link></td>
                      <td className="px-4 text-right tabular-nums">{l.started}</td>
                      <td className="px-4 text-right tabular-nums">{l.completed}</td>
                      <td className="px-4 text-xs"><Meter value={l.rate} tone="accent" /></td>
                      <td className="px-4 text-right tabular-nums">{l.avg_minutes.toFixed(1)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
        </div>
      )}
    </div>
  )
}

// ---- audit ---------------------------------------------------------------------------

function ago(iso: string) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)}m ago`
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`
  if (s < 86400 * 30) return `${Math.floor(s / 86400)}d ago`
  return new Date(iso).toLocaleDateString()
}

const verbTone = (verb: string) =>
  verb === 'delete' ? 'border-bad/30 bg-bad/10 text-bad'
    : verb === 'publish' || verb === 'create' ? 'border-ok/30 bg-ok/10 text-ok'
      : verb === 'unpublish' ? 'border-warn/30 bg-warn/10 text-warn'
        : 'border-accent/30 bg-accent/10 text-accent'

function Audit() {
  const [ev, setEv] = useState<AuditEvent[] | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [q, setQ] = useState('')
  const [verb, setVerb] = useState('all')
  const loc = useLocation()
  useEffect(() => { api.admin.audit().then((r) => setEv(r.events)).catch((e) => setErr(errMsg(e))) }, [loc.key])
  if (err) return <ErrorState message={err} />
  const verbs = ['all', ...new Set((ev ?? []).map((e) => e.action.split('.')[1] ?? e.action))]
  const needle = q.trim().toLowerCase()
  const rows = (ev ?? []).filter((e) => (verb === 'all' || e.action.endsWith(`.${verb}`)) && (!needle || `${e.actor} ${e.action} ${e.target}`.toLowerCase().includes(needle)))
  return (
    <div>
      <PageHeader title="Audit log" desc="An append-only record of every administrative change." />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[220px] flex-1 sm:max-w-sm">
          <Icon name="search" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-3" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Filter by actor, action or target…" aria-label="Filter audit log" className={`${inputCls} pl-9`} />
        </div>
        <select value={verb} onChange={(e) => setVerb(e.target.value)} aria-label="Action type" className="rounded-lg border border-line bg-base px-3 py-2 text-sm capitalize text-ink focus:border-accent/60 focus:outline-none focus:ring-2 focus:ring-accent/20">
          {verbs.map((v) => <option key={v} value={v}>{v === 'all' ? 'All actions' : v}</option>)}
        </select>
        {ev && <span className="ml-auto text-xs text-ink-3">{rows.length} of {ev.length} events</span>}
      </div>
      <Panel className="overflow-hidden">
        {!ev ? <div className="p-4"><Skeleton /></div> : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="border-b border-line bg-panel-2/40 text-[10px] uppercase tracking-wider text-ink-3">
                <tr><th className="px-4 py-2.5 font-semibold">When</th><th className="px-4 font-semibold">Actor</th><th className="px-4 font-semibold">Action</th><th className="px-4 font-semibold">Target</th></tr>
              </thead>
              <tbody>
                {rows.length === 0 && <tr><td colSpan={4} className="px-4 py-10 text-center text-ink-3">{ev.length ? 'No events match the filter.' : 'No administrative changes yet.'}</td></tr>}
                {rows.map((e) => {
                  const [obj, v = ''] = e.action.split('.')
                  return (
                    <tr key={e.id} className="border-b border-line/60 last:border-0 hover:bg-panel-2/40">
                      <td className="whitespace-nowrap px-4 py-2.5 text-xs text-ink-3" title={new Date(e.created_at).toLocaleString()}>{ago(e.created_at)}</td>
                      <td className="px-4">
                        <span className="flex items-center gap-2">
                          <span className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-accent/15 text-[10px] font-semibold uppercase text-accent">{e.actor.slice(0, 1)}</span>
                          <span className="truncate">{e.actor}</span>
                        </span>
                      </td>
                      <td className="px-4">
                        <span className="inline-flex items-center gap-1.5">
                          <span className="text-xs capitalize text-ink-2">{obj}</span>
                          <span className={`rounded-full border px-2 py-0.5 text-[10px] font-medium capitalize ${verbTone(v)}`}>{v || e.action}</span>
                        </span>
                      </td>
                      <td className="max-w-[340px] truncate px-4 font-mono text-xs text-ink-2" title={e.target}>{e.target}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </div>
  )
}
