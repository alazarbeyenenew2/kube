import { useState } from 'react'
import type { Answer, CheckResult, PublicQuestion } from '../../types/api'
import { Markdown } from '../lesson/Markdown'

function OrderInput({ q, value, onChange }: { q: PublicQuestion; value: string[] | undefined; onChange: (v: string[]) => void }) {
  const items = value ?? q.options ?? []
  const move = (i: number, d: number) => {
    const j = i + d
    if (j < 0 || j >= items.length) return
    const n = [...items]
    ;[n[i], n[j]] = [n[j], n[i]]
    onChange(n)
  }
  return (
    <ol className="space-y-1.5">
      {items.map((it, i) => (
        <li key={it} className="flex items-center gap-2 rounded-lg border border-line bg-panel-2/50 px-2 py-1.5 text-sm">
          <span className="w-5 text-center font-mono text-xs text-ink-3">{i + 1}</span>
          <span className="flex-1">{it}</span>
          <button type="button" className="rounded px-1.5 text-ink-3 hover:bg-panel hover:text-ink disabled:opacity-30" disabled={i === 0} onClick={() => move(i, -1)} aria-label={`Move "${it}" up`}>↑</button>
          <button type="button" className="rounded px-1.5 text-ink-3 hover:bg-panel hover:text-ink disabled:opacity-30" disabled={i === items.length - 1} onClick={() => move(i, 1)} aria-label={`Move "${it}" down`}>↓</button>
        </li>
      ))}
    </ol>
  )
}

export function QuestionView({ q, answer, onChange, result, index }: {
  q: PublicQuestion; answer: Answer | undefined; onChange: (a: Answer) => void; result?: CheckResult; index: number
}) {
  const name = `q-${q.id}`
  return (
    <fieldset className={`rounded-xl border p-4 ${result ? (result.passed ? 'border-ok/50' : 'border-bad/50') : 'border-line'}`}>
      <legend className="px-1 text-xs text-ink-3">Question {index + 1}{q.kind === 'multi' ? ' · select all that apply' : q.kind === 'order' ? ' · put in order' : q.kind === 'match' ? ' · match the labels' : ''}</legend>
      <Markdown className="mb-3 font-medium [&_p]:m-0">{q.prompt}</Markdown>
      {(q.kind === 'single' || q.kind === 'multi') && (
        <div className="space-y-1.5">
          {(q.options ?? []).map((o, i) => {
            const sel = answer?.selected ?? []
            const checked = sel.includes(i)
            return (
              <label key={i} className={`flex cursor-pointer items-start gap-2 rounded-lg border px-3 py-2 text-sm transition ${checked ? 'border-accent/60 bg-accent/10' : 'border-line hover:border-line-strong'}`}>
                <input type={q.kind === 'single' ? 'radio' : 'checkbox'} name={name} checked={checked} className="mt-0.5 accent-[var(--color-accent)]"
                  onChange={() => onChange({ selected: q.kind === 'single' ? [i] : checked ? sel.filter((x) => x !== i) : [...sel, i] })} />
                <span>{o}</span>
              </label>
            )
          })}
        </div>
      )}
      {q.kind === 'order' && <OrderInput q={q} value={answer?.order} onChange={(order) => onChange({ order })} />}
      {q.kind === 'match' && (
        <div className="grid gap-2 sm:grid-cols-2">
          {(q.slots ?? []).map((slot) => (
            <label key={slot} className="flex items-center gap-2 text-sm">
              <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full border border-accent font-semibold text-accent">{slot}</span>
              <select value={answer?.matches?.[slot] ?? ''} aria-label={`Label for box ${slot}`}
                onChange={(e) => onChange({ matches: { ...(answer?.matches ?? {}), [slot]: e.target.value } })}
                className="flex-1 rounded-lg border border-line bg-panel-2 px-2 py-1.5 text-sm text-ink">
                <option value="">Choose…</option>
                {(q.options ?? []).map((o) => <option key={o} value={o}>{o}</option>)}
              </select>
            </label>
          ))}
        </div>
      )}
      {result && (
        <p className={`mt-3 text-sm ${result.passed ? 'text-ok' : 'text-bad'}`} role="status">{result.passed ? '✓ ' : '✕ '}{result.feedback}</p>
      )}
    </fieldset>
  )
}

/** Holds quiz answers; `order` questions start in the server's shuffled order. */
export function useQuizAnswers(questions: PublicQuestion[]) {
  const [answers, setAnswers] = useState<Record<string, Answer>>(() => {
    const a: Record<string, Answer> = {}
    for (const q of questions) if (q.kind === 'order') a[q.id] = { order: q.options ?? [] }
    return a
  })
  const complete = questions.every((q) => {
    const a = answers[q.id]
    if (q.kind === 'single' || q.kind === 'multi') return (a?.selected?.length ?? 0) > 0
    if (q.kind === 'match') return (q.slots ?? []).every((s) => a?.matches?.[s])
    return true
  })
  return { answers, setAnswer: (id: string, a: Answer) => setAnswers((p) => ({ ...p, [id]: a })), complete }
}
