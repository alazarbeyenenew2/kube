import { useCallback, useEffect, useState } from 'react'
import { Link, NavLink, Route, Routes, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError, type AdminAnalytics, type AdminCourse, type AdminMeta, type AuditEvent } from '../../services/api'
import { Button, Card, ConfirmDialog, ErrorState, Loading } from '../../components/ui/ui'

const tab = ({ isActive }: { isActive: boolean }) => `rounded-md px-3 py-1.5 text-sm ${isActive ? 'bg-panel-2 text-ink' : 'text-ink-3 hover:text-ink'}`

export function AdminPage() {
  return (
    <div className="mx-auto max-w-6xl px-5 py-6">
      <div className="flex flex-wrap items-center gap-2">
        <h1 className="mr-4 text-2xl font-bold tracking-tight">Admin</h1>
        <NavLink end to="/admin" className={tab}>Content</NavLink>
        <NavLink to="/admin/analytics" className={tab}>Analytics</NavLink>
        <NavLink to="/admin/audit" className={tab}>Audit log</NavLink>
      </div>
      <div className="mt-6">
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

function useContent() {
  const [courses, setCourses] = useState<AdminCourse[] | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const load = useCallback(() => { api.admin.content().then((r) => setCourses(r.courses)).catch((e) => setErr(e instanceof ApiError ? e.message : String(e))) }, [])
  useEffect(load, [load])
  return { courses, err, load }
}

function PubToggle({ kind, id, published, onDone }: { kind: string; id: string; published: boolean; onDone: () => void }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  return (
    <span className="inline-flex items-center gap-1">
      <button disabled={busy} onClick={async () => {
        setBusy(true); setErr(null)
        try { await api.admin.publish(kind, id, !published); onDone() } catch (e) { setErr(e instanceof ApiError ? e.message : String(e)) } finally { setBusy(false) }
      }} className={`rounded-full border px-2 py-0.5 text-[11px] ${published ? 'border-ok/50 text-ok' : 'border-line text-ink-3'}`}
        title={published ? 'Click to unpublish' : 'Click to publish'}>
        {published ? 'Published' : 'Draft'}
      </button>
      {err && <span className="max-w-xs truncate text-[11px] text-bad" title={err}>{err}</span>}
    </span>
  )
}

function ContentTree() {
  const { courses, err, load } = useContent()
  const [del, setDel] = useState<{ kind: string; id: string } | null>(null)
  const [newModule, setNewModule] = useState({ id: '', title: '' })
  const [msg, setMsg] = useState<string | null>(null)
  if (err) return <ErrorState message={err} onRetry={load} />
  if (!courses) return <Loading />

  const move = async (kind: 'module' | 'lesson' | 'challenge', ids: string[], i: number, d: number) => {
    const j = i + d
    if (j < 0 || j >= ids.length) return
    const n = [...ids]; [n[i], n[j]] = [n[j], n[i]]
    try { await api.admin.reorder(kind, n); load() } catch (e) { setMsg(e instanceof ApiError ? e.message : String(e)) }
  }
  const arrows = (kind: 'module' | 'lesson' | 'challenge', ids: string[], i: number) => (
    <span className="inline-flex">
      <button className="px-1 text-ink-3 hover:text-ink disabled:opacity-30" disabled={i === 0} onClick={() => move(kind, ids, i, -1)} aria-label="Move up">↑</button>
      <button className="px-1 text-ink-3 hover:text-ink disabled:opacity-30" disabled={i === ids.length - 1} onClick={() => move(kind, ids, i, 1)} aria-label="Move down">↓</button>
    </span>
  )

  return (
    <div className="space-y-6">
      {msg && <p className="text-sm text-bad" role="alert">{msg}</p>}
      {courses.map((c) => {
        const modIds = c.modules.map((m) => m.id)
        return (
          <Card key={c.id} className="p-5">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-lg font-semibold">{c.title}</h2>
              <PubToggle kind="course" id={c.id} published={c.published} onDone={load} />
              <span className="font-mono text-xs text-ink-3">{c.id}</span>
            </div>
            <div className="mt-4 space-y-3">
              {c.modules.map((m, mi) => (
                <div key={m.id} className="rounded-lg border border-line p-3">
                  <div className="flex flex-wrap items-center gap-2">
                    {arrows('module', modIds, mi)}
                    <span className="font-medium">{m.position}. {m.title}</span>
                    {m.coming_soon && <span className="text-[11px] text-ink-3">coming soon</span>}
                    <PubToggle kind="module" id={m.id} published={m.published} onDone={load} />
                    <span className="ml-auto flex gap-1">
                      <Link to={`/admin/edit/module/${m.id}`} className="rounded px-2 py-0.5 text-xs text-accent hover:bg-panel-2">Edit</Link>
                      <Link to={`/admin/new/lesson/${m.id}`} className="rounded px-2 py-0.5 text-xs text-ink-2 hover:bg-panel-2">+ Lesson</Link>
                      <Link to={`/admin/new/challenge/${m.id}`} className="rounded px-2 py-0.5 text-xs text-ink-2 hover:bg-panel-2">+ Challenge</Link>
                      <button onClick={() => setDel({ kind: 'module', id: m.id })} className="rounded px-2 py-0.5 text-xs text-bad hover:bg-bad/10">Delete</button>
                    </span>
                  </div>
                  <ul className="mt-2 space-y-1 pl-6">
                    {m.lessons.map((l, li) => (
                      <li key={l.id} className="flex flex-wrap items-center gap-2 text-sm">
                        {arrows('lesson', m.lessons.map((x) => x.id), li)}
                        <span>{l.title}</span><span className="font-mono text-[11px] text-ink-3">{l.id}</span>
                        <PubToggle kind="lesson" id={l.id} published={l.published} onDone={load} />
                        <span className="ml-auto flex gap-1">
                          <Link to={`/lessons/${l.id}`} className="rounded px-2 py-0.5 text-xs text-ink-2 hover:bg-panel-2">Preview</Link>
                          <Link to={`/admin/edit/lesson/${l.id}`} className="rounded px-2 py-0.5 text-xs text-accent hover:bg-panel-2">Edit</Link>
                          <button onClick={() => setDel({ kind: 'lesson', id: l.id })} className="rounded px-2 py-0.5 text-xs text-bad hover:bg-bad/10">Delete</button>
                        </span>
                      </li>
                    ))}
                    {m.challenges.map((ch, ci) => (
                      <li key={ch.id} className="flex flex-wrap items-center gap-2 text-sm">
                        {arrows('challenge', m.challenges.map((x) => x.id), ci)}
                        <span className="text-warn">★</span><span>{ch.title}</span><span className="font-mono text-[11px] text-ink-3">{ch.id}</span>
                        <PubToggle kind="challenge" id={ch.id} published={ch.published} onDone={load} />
                        <span className="ml-auto flex gap-1">
                          <Link to={`/challenges/${ch.id}`} className="rounded px-2 py-0.5 text-xs text-ink-2 hover:bg-panel-2">Preview</Link>
                          <Link to={`/admin/edit/challenge/${ch.id}`} className="rounded px-2 py-0.5 text-xs text-accent hover:bg-panel-2">Edit</Link>
                          <button onClick={() => setDel({ kind: 'challenge', id: ch.id })} className="rounded px-2 py-0.5 text-xs text-bad hover:bg-bad/10">Delete</button>
                        </span>
                      </li>
                    ))}
                    {m.lessons.length + m.challenges.length === 0 && <li className="text-xs text-ink-3">No content yet.</li>}
                  </ul>
                </div>
              ))}
            </div>
            <form className="mt-4 flex flex-wrap items-end gap-2" onSubmit={async (e) => {
              e.preventDefault(); setMsg(null)
              try { await api.admin.create('modules', { ...newModule, course_id: c.id, goal: '', summary: '', coming_soon: false, planned: [] }); setNewModule({ id: '', title: '' }); load() }
              catch (er) { setMsg(er instanceof ApiError ? er.message : String(er)) }
            }}>
              <label className="text-xs text-ink-3">New module id<input value={newModule.id} onChange={(e) => setNewModule({ ...newModule, id: e.target.value })} placeholder="m6-storage" className="mt-1 block rounded border border-line bg-panel-2 px-2 py-1 font-mono text-sm text-ink" /></label>
              <label className="text-xs text-ink-3">Title<input value={newModule.title} onChange={(e) => setNewModule({ ...newModule, title: e.target.value })} className="mt-1 block rounded border border-line bg-panel-2 px-2 py-1 text-sm text-ink" /></label>
              <Button size="sm" type="submit">Add module (draft)</Button>
            </form>
          </Card>
        )
      })}
      <ConfirmDialog open={!!del} title={`Delete ${del?.kind} “${del?.id}”?`} confirmLabel="Delete permanently"
        body={<>This permanently deletes the {del?.kind}{del?.kind === 'module' ? ' and all of its lessons and challenges' : ''}, including learners' progress and attempts for it. This cannot be undone. Unpublishing is the safer option.</>}
        onCancel={() => setDel(null)} onConfirm={async () => { const d = del!; setDel(null); try { await api.admin.remove(d.kind, d.id); load() } catch (e) { setMsg(e instanceof ApiError ? e.message : String(e)) } }} />
    </div>
  )
}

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

  if (err) return <ErrorState message={err} onRetry={load} />
  if (!courses) return <Loading />

  const parse = (): unknown | null => {
    try { return JSON.parse(json) } catch (e) { setStatus({ ok: false, lines: [`JSON syntax error: ${(e as Error).message}`] }); return null }
  }
  const validate = async () => {
    const body = parse(); if (body === null) return
    const r = await api.admin.validate(kind as 'lesson' | 'challenge', body)
    setStatus({ ok: r.ok, lines: r.ok ? ['Valid — ready to save.'] : r.errors ?? [] })
  }
  const save = async () => {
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
      setStatus({ ok: true, lines: [create ? 'Created as a draft. Publish it from the content list when ready.' : 'Saved.'] })
      if (create) nav(`/admin/edit/${kind}/${newId}`, { replace: true })
    } catch (e) {
      setStatus({ ok: false, lines: e instanceof ApiError ? e.message.split('; ') : [String(e)] })
    } finally { setBusy(false) }
  }

  const input = 'mt-1 w-full rounded-lg border border-line bg-panel-2 px-3 py-2 text-sm text-ink'
  return (
    <div className="grid gap-5 lg:grid-cols-[1fr_300px]">
      <Card className="p-5">
        <Link to="/admin" className="text-xs text-ink-3 hover:text-ink">← Content</Link>
        <h2 className="mt-2 text-lg font-semibold">{create ? `New ${kind}` : `Edit ${kind}`} {!create && <span className="font-mono text-sm text-ink-3">{id}</span>}</h2>
        {create && <label className="mt-4 block text-sm">ID (lowercase slug, permanent)<input className={`${input} font-mono`} value={newId} onChange={(e) => setNewId(e.target.value)} placeholder="my-new-lesson" /></label>}
        <label className="mt-4 block text-sm">Title<input className={input} value={title} onChange={(e) => setTitle(e.target.value)} /></label>
        {kind === 'lesson' && <label className="mt-4 block text-sm">Estimated minutes<input type="number" min={1} className={input} value={minutes} onChange={(e) => setMinutes(Number(e.target.value))} /></label>}
        {kind === 'module' ? (
          <>
            <label className="mt-4 block text-sm">Goal<input className={input} value={mod.goal} onChange={(e) => setMod({ ...mod, goal: e.target.value })} /></label>
            <label className="mt-4 block text-sm">Summary<textarea className={input} rows={3} value={mod.summary} onChange={(e) => setMod({ ...mod, summary: e.target.value })} /></label>
            <label className="mt-4 flex items-center gap-2 text-sm"><input type="checkbox" checked={mod.coming_soon} onChange={(e) => setMod({ ...mod, coming_soon: e.target.checked })} /> Coming soon (shown on the roadmap, never blocks progress)</label>
            <label className="mt-4 block text-sm">Planned topics (one per line)<textarea className={input} rows={5} value={mod.planned} onChange={(e) => setMod({ ...mod, planned: e.target.value })} /></label>
          </>
        ) : (
          <label className="mt-4 block text-sm">{kind === 'lesson' ? 'Lesson body (JSON)' : 'Challenge definition (JSON)'}
            <textarea className={`${input} font-mono text-[12.5px] leading-relaxed`} rows={26} spellCheck={false} value={json} onChange={(e) => setJson(e.target.value)} />
          </label>
        )}
        {status && (
          <ul className={`mt-3 space-y-0.5 rounded-lg border p-3 text-sm ${status.ok ? 'border-ok/40 text-ok' : 'border-bad/40 text-bad'}`} role="status">
            {status.lines.map((l, i) => <li key={i}>{l}</li>)}
          </ul>
        )}
        <div className="mt-4 flex gap-2">
          {kind !== 'module' && <Button onClick={validate}>Validate</Button>}
          <Button variant="primary" onClick={save} busy={busy}>{create ? 'Create draft' : 'Save'}</Button>
          {!create && kind !== 'module' && <Link to={`/${kind === 'lesson' ? 'lessons' : 'challenges'}/${id}`} className="self-center text-sm text-accent underline">Preview as learner</Link>}
        </div>
      </Card>
      <Card className="h-fit p-4 text-xs text-ink-2">
        <h3 className="font-semibold text-ink">Reference</h3>
        {meta ? (
          <>
            <p className="mt-2 font-semibold">Section types</p><p className="font-mono">{meta.section_types.join(', ')}</p>
            <p className="mt-2 font-semibold">Widgets</p><p className="font-mono">{meta.widgets.join(', ')}</p>
            <p className="mt-2 font-semibold">Lab templates</p>
            <ul>{meta.lab_templates.map((t) => <li key={t.id}><span className="font-mono">{t.id}</span> — {t.description}</li>)}</ul>
            <p className="mt-2 font-semibold">Requirement types</p><p className="font-mono">{meta.requirement_types.join(', ')}</p>
            <p className="mt-2 font-semibold">Question kinds</p><p className="font-mono">{meta.question_kinds.join(', ')}</p>
            <p className="mt-2 font-semibold">Images in the virtual registry</p>
            <ul className="space-y-0.5">{meta.known_images.map((i) => <li key={i}>{i}</li>)}</ul>
          </>
        ) : <Loading />}
        <p className="mt-3 text-ink-3">Markdown is rendered without raw HTML; Mermaid runs in strict mode. Content is validated on save and again on publish.</p>
      </Card>
    </div>
  )
}

function Analytics() {
  const [a, setA] = useState<AdminAnalytics | null>(null)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => { api.admin.analytics().then(setA).catch((e) => setErr(String(e?.message ?? e))) }, [])
  if (err) return <ErrorState message={err} />
  if (!a) return <Loading />
  return (
    <div className="space-y-5">
      <div className="grid gap-4 sm:grid-cols-2">
        <Card className="p-5"><p className="text-xs uppercase text-ink-3">Learners</p><p className="mt-1 text-3xl font-bold">{a.learners}</p></Card>
        <Card className="p-5"><p className="text-xs uppercase text-ink-3">Active in the last 7 days</p><p className="mt-1 text-3xl font-bold">{a.active_learners_7d}</p></Card>
      </div>
      <Card className="overflow-x-auto p-5">
        <h2 className="font-semibold">Challenges</h2>
        <table className="mt-3 w-full text-left text-sm">
          <thead className="text-xs text-ink-3"><tr><th className="py-1">Challenge</th><th>Learners</th><th>Attempts</th><th>Pass rate</th><th>Avg best score</th><th>Avg hints</th><th>Attempts to pass</th></tr></thead>
          <tbody>
            {a.challenges.length === 0 && <tr><td colSpan={7} className="py-2 text-ink-3">No attempts yet.</td></tr>}
            {a.challenges.map((c) => (
              <tr key={c.challenge_id} className="border-t border-line">
                <td className="py-1.5 font-mono text-xs">{c.challenge_id}</td><td>{c.learners}</td><td>{c.attempts}</td>
                <td className={c.pass_rate < 0.5 ? 'text-warn' : ''}>{Math.round(c.pass_rate * 100)}%</td>
                <td>{c.avg_best_score.toFixed(0)}</td><td>{c.avg_hints.toFixed(1)}</td><td>{c.avg_attempts_to_pass ? c.avg_attempts_to_pass.toFixed(1) : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <Card className="overflow-x-auto p-5">
        <h2 className="font-semibold">Lessons</h2>
        <table className="mt-3 w-full text-left text-sm">
          <thead className="text-xs text-ink-3"><tr><th className="py-1">Lesson</th><th>Started</th><th>Completed</th><th>Completion</th><th>Avg minutes</th></tr></thead>
          <tbody>
            {a.lessons.map((l) => (
              <tr key={l.lesson_id} className="border-t border-line">
                <td className="py-1.5 font-mono text-xs">{l.lesson_id}</td><td>{l.started}</td><td>{l.completed}</td>
                <td>{l.started ? Math.round((l.completed / l.started) * 100) : 0}%</td><td>{l.avg_minutes.toFixed(1)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </div>
  )
}

function Audit() {
  const [ev, setEv] = useState<AuditEvent[] | null>(null)
  useEffect(() => { api.admin.audit().then((r) => setEv(r.events)).catch(() => setEv([])) }, [])
  if (!ev) return <Loading />
  return (
    <Card className="overflow-x-auto p-5">
      <table className="w-full text-left text-sm">
        <thead className="text-xs text-ink-3"><tr><th className="py-1">When</th><th>Who</th><th>Action</th><th>Target</th></tr></thead>
        <tbody>
          {ev.length === 0 && <tr><td colSpan={4} className="py-2 text-ink-3">No administrative changes yet.</td></tr>}
          {ev.map((e) => (
            <tr key={e.id} className="border-t border-line">
              <td className="py-1.5 text-xs text-ink-3">{new Date(e.created_at).toLocaleString()}</td><td>{e.actor}</td>
              <td className="font-mono text-xs">{e.action}</td><td className="font-mono text-xs">{e.target}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}
