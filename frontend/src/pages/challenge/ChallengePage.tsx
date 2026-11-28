import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError } from '../../services/api'
import type { Attempt, ChallengeResponse, CheckResult } from '../../types/api'
import { useLab } from '../../hooks/useLab'
import { Workspace } from '../../components/navigation/Workspace'
import { CourseOutline } from '../../components/navigation/CourseOutline'
import { ClusterExplorer } from '../../components/terminal/ClusterExplorer'
import { LabPanel } from '../../components/terminal/LabPanel'
import { Markdown } from '../../components/lesson/Markdown'
import { QuestionView, useQuizAnswers } from '../../components/challenge/Quiz'
import { Widget } from '../../components/diagrams/widgets'
import { Button, ErrorState, Loading, StateBadge } from '../../components/ui/ui'
import { LockedNotice } from './LockedNotice'

export function ChallengePage() {
  const { id = '' } = useParams()
  const [data, setData] = useState<ChallengeResponse | null>(null)
  const [err, setErr] = useState<ApiError | null>(null)
  const [nonce, setNonce] = useState(0)
  useEffect(() => {
    setData(null); setErr(null)
    api.challenge(id).then(setData).catch((e) => setErr(e instanceof ApiError ? e : new ApiError(0, 'error', String(e))))
  }, [id, nonce])
  if (err?.code === 'locked') return <LockedNotice message={err.message} />
  if (err) return <ErrorState message={err.message} onRetry={() => setNonce((n) => n + 1)} />
  if (!data) return <Loading label="Loading challenge…" />
  return <ChallengeWorkspace key={id} initial={data} />
}

function ChallengeWorkspace({ initial }: { initial: ChallengeResponse }) {
  const [data, setData] = useState(initial)
  const c = data.challenge
  const isLab = c.kind === 'lab'
  const [labCtx, setLabCtx] = useState<string | null>(null)
  useEffect(() => {
    // Starting is idempotent: it records the start and creates or resumes the lab.
    api.startChallenge(c.id).then(() => { if (isLab) setLabCtx(`challenge:${c.id}`) }).catch(() => { if (isLab) setLabCtx(`challenge:${c.id}`) })
  }, [c.id, isLab])
  const lab = useLab(labCtx)

  const panel = <ChallengePanel data={data} setData={setData} />
  return (
    <Workspace
      contentLabel="Challenge"
      outline={<CourseOutline module={data.module} activeId={c.id} />}
      content={panel}
      explorer={isLab ? <ClusterExplorer view={lab.lab?.view ?? null} /> : undefined}
      lab={isLab ? <LabPanel handle={lab} autoFocus /> : undefined}
    />
  )
}

function ChallengePanel({ data, setData }: { data: ChallengeResponse; setData: (d: ChallengeResponse) => void }) {
  const c = data.challenge
  const nav = useNavigate()
  const [hints, setHints] = useState<string[]>(data.hints)
  const [hintBusy, setHintBusy] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [result, setResult] = useState<Attempt | null>(null)
  const [error, setError] = useState<string | null>(null)
  const quiz = useQuizAnswers(c.questions)
  const resultsById: Record<string, CheckResult> = Object.fromEntries((result?.results ?? []).map((r) => [r.id, r]))

  const askHint = async () => {
    setHintBusy(true)
    try { setHints((await api.hint(c.id)).hints) } catch (e) { setError(e instanceof ApiError ? e.message : String(e)) } finally { setHintBusy(false) }
  }
  const submit = async () => {
    setSubmitting(true); setError(null)
    try {
      const r = await api.submit(c.id, c.kind === 'quiz' ? quiz.answers : undefined)
      setResult(r.attempt ?? null)
      setData(r)
      requestAnimationFrame(() => document.getElementById('result')?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
    } catch (e) { setError(e instanceof ApiError ? e.message : String(e)) } finally { setSubmitting(false) }
  }

  const passedEver = data.summary.passed
  return (
    <div className="mx-auto max-w-3xl px-5 py-6 lg:px-8">
      {data.preview && <p className="mb-3 rounded-lg border border-warn/40 bg-warn/10 px-3 py-2 text-xs text-warn">Admin preview.</p>}
      <div className="flex flex-wrap items-center gap-2 text-xs text-ink-3">
        <span className="font-semibold text-warn">★ Challenge</span><span>·</span><span>{c.kind === 'lab' ? 'Hands-on lab' : 'Quiz'}</span><StateBadge state={data.state} />
        {data.summary.attempts > 0 && <span>· best score {data.summary.best_score}</span>}
      </div>
      <h1 className="mt-2 text-2xl font-bold tracking-tight">{c.title}</h1>
      <Markdown className="mt-3">{c.description}</Markdown>

      {c.kind === 'lab' && (
        <section className="mt-5 rounded-xl border border-line bg-panel p-4" aria-labelledby="req-h">
          <h2 id="req-h" className="text-xs font-semibold uppercase tracking-wide text-ink-3">Acceptance criteria — checked against the cluster's real state</h2>
          <ul className="mt-2 space-y-1.5">
            {c.requirements.map((r) => {
              const res = resultsById[r.id]
              return (
                <li key={r.id} className="text-sm">
                  <div className="flex items-start gap-2">
                    <span className={res ? (res.passed ? 'text-ok' : 'text-bad') : 'text-ink-3'}>{res ? (res.passed ? '✓' : '✕') : '○'}</span>
                    <Markdown className="[&_p]:m-0">{r.description}</Markdown>
                  </div>
                  {res && !res.passed && <Markdown className="ml-5 text-xs text-ink-2 [&_p]:m-0">{res.feedback}</Markdown>}
                </li>
              )
            })}
          </ul>
          {c.max_commands > 0 && <p className="mt-3 text-[11px] text-ink-3">Efficiency bonus if you finish in {c.max_commands} kubectl commands or fewer.</p>}
        </section>
      )}

      {c.kind === 'quiz' && (
        <div className="mt-5 space-y-3">
          {c.diagram && <Widget id={c.diagram} numbered />}
          {c.questions.map((q, i) => <QuestionView key={q.id} index={i} q={q} answer={quiz.answers[q.id]} onChange={(a) => quiz.setAnswer(q.id, a)} result={resultsById[q.id]} />)}
          <p className="text-xs text-ink-3">Passing score: {c.passing_score}%.</p>
        </div>
      )}

      <section className="mt-5 rounded-xl border border-warn/30 bg-warn/5 p-4" aria-labelledby="hints-h">
        <div className="flex items-center justify-between gap-2">
          <h2 id="hints-h" className="text-sm font-semibold text-warn">Hints <span className="font-normal text-ink-3">({hints.length}/{c.hints_total} revealed)</span></h2>
          <Button size="sm" onClick={askHint} busy={hintBusy} disabled={hints.length >= c.hints_total}>
            {hints.length === 0 ? 'Show a hint' : hints.length >= c.hints_total ? 'No more hints' : 'Next hint'}
          </Button>
        </div>
        {hints.length === 0 ? (
          <p className="mt-1 text-xs text-ink-3">Stuck? Hints get more specific each time. Using them lowers the bonus points a little but never blocks your progress.</p>
        ) : (
          <ol className="mt-2 space-y-2">
            {hints.map((h, i) => <li key={i} className="flex gap-2 text-sm"><span className="font-mono text-xs text-warn">{i + 1}.</span><Markdown className="[&_p]:m-0">{h}</Markdown></li>)}
          </ol>
        )}
      </section>

      {error && <p className="mt-4 text-sm text-bad" role="alert">{error}</p>}
      <div className="mt-5 flex flex-wrap items-center gap-3">
        <Button variant="primary" onClick={submit} busy={submitting} disabled={c.kind === 'quiz' && !quiz.complete}>Submit challenge</Button>
        {c.kind === 'lab' && <span className="text-xs text-ink-3">Your cluster is checked as it is right now. You can submit as often as you like.</span>}
      </div>

      {result && (
        <section id="result" className={`mt-6 rounded-xl border p-5 ${result.passed ? 'border-ok/50 bg-ok/5' : 'border-bad/40 bg-bad/5'}`} aria-live="polite">
          <div className="flex items-center justify-between gap-3">
            <h2 className={`text-lg font-semibold ${result.passed ? 'text-ok' : 'text-bad'}`}>{result.passed ? 'Challenge passed!' : 'Not there yet'}</h2>
            <span className="text-2xl font-bold">{result.score}<span className="text-sm font-normal text-ink-3">/100</span></span>
          </div>
          <p className="mt-1 text-sm text-ink-2">
            {result.passed
              ? 'Every requirement is met in the cluster.'
              : `${result.breakdown.passed_count} of ${result.breakdown.total_count} checks passed. Fix the items marked ✕ above and submit again — retries are free.`}
          </p>
          {result.passed && (
            <dl className="mt-3 grid grid-cols-2 gap-2 text-xs sm:grid-cols-4">
              {[['Correct state', result.breakdown.state, 70], ['Efficiency', result.breakdown.efficiency, 10], ['No hints', result.breakdown.no_hints, 10], ['First try', result.breakdown.first_try, 10]].map(([k, v, m]) => (
                <div key={k as string} className="rounded-lg border border-line p-2"><dt className="text-ink-3">{k}</dt><dd className="font-semibold">{v}/{m}</dd></div>
              ))}
            </dl>
          )}
          {(data.unlocked_modules ?? []).length > 0 && <p className="mt-3 text-sm text-accent">🔓 Unlocked: {data.unlocked_modules!.join(', ')}</p>}
          {result.passed && data.continue && (
            <Button className="mt-4" variant="primary" onClick={() => nav(`/${data.continue!.kind === 'lesson' ? 'lessons' : 'challenges'}/${data.continue!.id}`)}>Continue: {data.continue.title} →</Button>
          )}
        </section>
      )}

      {data.solution_notes ? (
        <details className="mt-6 rounded-xl border border-line bg-panel p-4">
          <summary className="cursor-pointer text-sm font-semibold">Review: one possible solution</summary>
          <Markdown className="mt-2 text-sm">{data.solution_notes}</Markdown>
        </details>
      ) : !passedEver && (
        <p className="mt-6 text-xs text-ink-3">A worked solution becomes available after you pass, or after {data.solution_after_attempts} attempts.</p>
      )}

      {data.attempts.length > 0 && (
        <section className="mt-6" aria-labelledby="hist-h">
          <h2 id="hist-h" className="text-sm font-semibold">Your attempts</h2>
          <ol className="mt-2 space-y-1">
            {data.attempts.map((a) => (
              <li key={a.id} className="flex items-center justify-between rounded-lg border border-line px-3 py-1.5 text-xs">
                <span className={a.passed ? 'text-ok' : 'text-bad'}>{a.passed ? '✓ Passed' : '✕ Not passed'}</span>
                <span className="text-ink-3">{a.breakdown.passed_count}/{a.breakdown.total_count} checks · {a.hints_used} hints</span>
                <span className="font-semibold">{a.score}</span>
                <time className="text-ink-3" dateTime={a.created_at}>{new Date(a.created_at).toLocaleString()}</time>
              </li>
            ))}
          </ol>
        </section>
      )}
      {data.prev && <Link to={`/${data.prev.kind === 'lesson' ? 'lessons' : 'challenges'}/${data.prev.id}`} className="mt-6 inline-block text-sm text-ink-3 hover:text-ink">← {data.prev.title}</Link>}
    </div>
  )
}
