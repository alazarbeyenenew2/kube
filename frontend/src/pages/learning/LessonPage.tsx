import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError } from '../../services/api'
import type { CheckResult, ExerciseResult, LessonResponse } from '../../types/api'
import { useLab } from '../../hooks/useLab'
import { Workspace } from '../../components/navigation/Workspace'
import { CourseOutline } from '../../components/navigation/CourseOutline'
import { SectionView } from '../../components/lesson/Sections'
import { ClusterExplorer } from '../../components/terminal/ClusterExplorer'
import { LabPanel } from '../../components/terminal/LabPanel'
import { QuestionView, useQuizAnswers } from '../../components/challenge/Quiz'
import { Button, ErrorState, Loading, StateBadge } from '../../components/ui/ui'
import { LockedNotice } from '../challenge/LockedNotice'

export function LessonPage() {
  const { id = '' } = useParams()
  const [data, setData] = useState<LessonResponse | null>(null)
  const [err, setErr] = useState<ApiError | null>(null)
  const [nonce, setNonce] = useState(0)

  useEffect(() => {
    setData(null); setErr(null)
    api.lesson(id).then(setData).catch((e) => setErr(e instanceof ApiError ? e : new ApiError(0, 'error', String(e))))
  }, [id, nonce])

  if (err?.code === 'locked') return <LockedNotice message={err.message} />
  if (err) return <ErrorState message={err.message} onRetry={() => setNonce((n) => n + 1)} />
  if (!data) return <Loading label="Loading lesson…" />
  return <LessonWorkspace key={id} data={data} refresh={() => api.lesson(id).then(setData)} />
}

function LessonWorkspace({ data, refresh }: { data: LessonResponse; refresh: () => Promise<void> }) {
  const l = data.lesson
  const nav = useNavigate()
  const [exercises, setExercises] = useState<Record<string, ExerciseResult>>({})
  const [done, setDone] = useState<Set<string>>(new Set(data.progress.exercises_done))
  const lab = useLab(l.has_lab ? `lesson:${l.id}` : null, {
    onMutated: (r) => {
      if (r.exercises) setExercises(Object.fromEntries(r.exercises.map((e) => [e.id, e])))
      if (r.exercises_done) setDone(new Set(r.exercises_done))
    },
  })

  // Show exercise status as soon as the lab is ready (e.g. after a refresh).
  useEffect(() => {
    if (!lab.lab || !l.has_lab) return
    api.checkExercises(l.id).then((r) => {
      setExercises(Object.fromEntries(r.exercises.map((e) => [e.id, e])))
      setDone(new Set(r.exercises_done))
    }).catch(() => {})
  }, [lab.lab?.id, l.id, l.has_lab]) // eslint-disable-line react-hooks/exhaustive-deps

  // Approximate time-on-lesson while the tab is visible.
  useEffect(() => {
    const t = setInterval(() => { if (document.visibilityState === 'visible') api.heartbeat(l.id, 30).catch(() => {}) }, 30000)
    return () => clearInterval(t)
  }, [l.id])

  const required = l.required_exercises
  const exercisesLeft = required.filter((x) => !done.has(x))
  const [checkPassed, setCheckPassed] = useState(data.progress.check_passed)
  const completed = data.state === 'completed'
  const [completing, setCompleting] = useState(false)
  const [completeErr, setCompleteErr] = useState<string | null>(null)

  const complete = useCallback(async () => {
    setCompleting(true); setCompleteErr(null)
    try {
      const r = await api.completeLesson(l.id)
      await refresh()
      if (r.next && r.next.state !== 'locked') nav(`/${r.next.kind === 'lesson' ? 'lessons' : 'challenges'}/${r.next.id}`)
    } catch (e) {
      setCompleteErr(e instanceof ApiError ? e.message : String(e))
    } finally { setCompleting(false) }
  }, [l.id, nav, refresh])

  const content = (
    <article className="mx-auto max-w-3xl px-5 py-6 lg:px-8">
      {data.preview && <p className="mb-3 rounded-lg border border-warn/40 bg-warn/10 px-3 py-2 text-xs text-warn">Admin preview — learners {l.published ? 'cannot open this yet (locked)' : 'cannot see this unpublished lesson'}.</p>}
      <div className="flex flex-wrap items-center gap-2 text-xs text-ink-3">
        <span>Module {data.module.position} · {data.module.title}</span><span>·</span><span>{l.est_minutes} min</span><StateBadge state={data.state} />
      </div>
      <h1 className="mt-2 text-2xl font-bold tracking-tight">{l.title}</h1>
      <p className="mt-1 text-ink-2">{l.summary}</p>
      <div className="mt-4 rounded-xl border border-line bg-panel p-4">
        <h2 className="text-xs font-semibold uppercase tracking-wide text-ink-3">You will learn to</h2>
        <ul className="mt-2 space-y-1 text-sm">{l.objectives.map((o) => <li key={o} className="flex gap-2"><span className="text-accent">→</span>{o}</li>)}</ul>
      </div>
      {l.sections.map((s, i) => <SectionView key={i} s={s} exercise={s.id ? exercises[s.id] : undefined} done={!!s.id && done.has(s.id)} />)}
      {l.knowledge_check.length > 0 && (
        <KnowledgeCheck lessonId={l.id} questions={l.knowledge_check} passed={checkPassed || completed} onPassed={() => setCheckPassed(true)} />
      )}
      <section className="my-8 rounded-xl border border-line bg-panel p-5" aria-labelledby="complete-h">
        <h2 id="complete-h" className="font-semibold">{completed ? 'Lesson complete' : 'Finish this lesson'}</h2>
        <ul className="mt-2 space-y-1 text-sm">
          {required.length > 0 && <li className={exercisesLeft.length ? 'text-ink-2' : 'text-ok'}>{exercisesLeft.length ? '○' : '✓'} Guided terminal exercises ({required.length - exercisesLeft.length}/{required.length})</li>}
          {l.knowledge_check.length > 0 && <li className={checkPassed || completed ? 'text-ok' : 'text-ink-2'}>{checkPassed || completed ? '✓' : '○'} Knowledge check answered correctly</li>}
          {required.length === 0 && l.knowledge_check.length === 0 && <li className="text-ink-2">Read through the lesson.</li>}
        </ul>
        {completeErr && <p className="mt-2 text-sm text-bad" role="alert">{completeErr}</p>}
        <div className="mt-4 flex flex-wrap gap-2">
          {!completed && (
            <Button variant="primary" onClick={complete} busy={completing} disabled={exercisesLeft.length > 0 || (l.knowledge_check.length > 0 && !checkPassed)}>
              Mark complete & continue
            </Button>
          )}
          {completed && data.next && data.next.state !== 'locked' && (
            <Button variant="primary" onClick={() => nav(`/${data.next!.kind === 'lesson' ? 'lessons' : 'challenges'}/${data.next!.id}`)}>Next: {data.next.title} →</Button>
          )}
          {data.prev && <Link to={`/${data.prev.kind === 'lesson' ? 'lessons' : 'challenges'}/${data.prev.id}`} className="self-center text-sm text-ink-3 hover:text-ink">← {data.prev.title}</Link>}
        </div>
      </section>
    </article>
  )

  return (
    <Workspace
      outline={<CourseOutline module={data.module} activeId={l.id} />}
      content={content}
      explorer={l.has_lab ? <ClusterExplorer view={lab.lab?.view ?? null} /> : undefined}
      lab={l.has_lab ? <LabPanel handle={lab} /> : undefined}
    />
  )
}

function KnowledgeCheck({ lessonId, questions, passed, onPassed }: { lessonId: string; questions: LessonResponse['lesson']['knowledge_check']; passed: boolean; onPassed: () => void }) {
  const { answers, setAnswer, complete } = useQuizAnswers(questions)
  const [results, setResults] = useState<Record<string, CheckResult>>({})
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState<string | null>(null)
  const submit = async () => {
    setBusy(true)
    try {
      const r = await api.knowledgeCheck(lessonId, answers)
      setResults(Object.fromEntries(r.results.map((x) => [x.id, x])))
      setMsg(r.passed ? 'All correct — nice work.' : `${r.results.filter((x) => x.passed).length} of ${r.results.length} correct. Review the lesson and try the others again — there's no penalty.`)
      if (r.passed) onPassed()
    } catch (e) { setMsg(e instanceof ApiError ? e.message : String(e)) } finally { setBusy(false) }
  }
  return (
    <section className="my-8" aria-labelledby="kc-h">
      <h2 id="kc-h" className="text-lg font-semibold">Knowledge check</h2>
      {passed && <p className="mt-1 text-sm text-ok">✓ You've passed this knowledge check. You can answer again to review.</p>}
      <div className="mt-3 space-y-3">
        {questions.map((q, i) => <QuestionView key={q.id} index={i} q={q} answer={answers[q.id]} onChange={(a) => setAnswer(q.id, a)} result={results[q.id]} />)}
      </div>
      <div className="mt-3 flex items-center gap-3">
        <Button onClick={submit} busy={busy} disabled={!complete} variant={passed ? 'secondary' : 'primary'}>Check answers</Button>
        {msg && <span className="text-sm text-ink-2" role="status">{msg}</span>}
      </div>
    </section>
  )
}
