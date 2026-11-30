import { useState } from 'react'
import type { ExerciseResult, Section } from '../../types/api'
import { Widget } from '../diagrams/widgets'
import { Markdown } from './Markdown'
import { MermaidDiagram } from './MermaidDiagram'
import { useInView, useTypedLines } from '../ui/motion'

const callouts = {
  info: { label: 'Note', cls: 'border-accent/40 bg-accent/5', icon: 'ℹ' },
  tip: { label: 'Tip', cls: 'border-ok/40 bg-ok/5', icon: '✦' },
  warning: { label: 'Warning', cls: 'border-warn/50 bg-warn/5', icon: '⚠' },
  limitation: { label: 'Simulator limitation', cls: 'border-line-strong bg-panel-2/60', icon: '◇' },
  usecase: { label: 'Real-world use', cls: 'border-accent/30 bg-panel-2/40', icon: '◆' },
  mistake: { label: 'Common mistake', cls: 'border-bad/40 bg-bad/5', icon: '✕' },
}

export function CopyButton({ text, label = 'Copy' }: { text: string; label?: string }) {
  const [done, setDone] = useState(false)
  return (
    <button className="rounded px-1.5 py-0.5 text-[11px] text-ink-3 hover:bg-panel-2 hover:text-ink"
      onClick={() => { navigator.clipboard?.writeText(text); setDone(true); setTimeout(() => setDone(false), 1200) }}>
      {done ? 'Copied' : label}
    </button>
  )
}

export function CodeBlock({ code, language, title }: { code: string; language?: string; title?: string }) {
  const [ref, seen] = useInView<HTMLElement>()
  const lines = code.replace(/\n$/, '').split('\n')
  const shell = language === 'bash' || language === 'sh' || language === 'shell' || language === 'console'
  return (
    <figure ref={ref} className={`group my-4 overflow-hidden rounded-xl border border-line bg-[#070c18] transition-shadow hover:shadow-lg hover:shadow-accent/5 ${seen ? 'kl-fade-up' : 'opacity-0'}`}>
      <div className="flex items-center gap-2 border-b border-line bg-panel/40 px-3 py-1.5">
        <span className="flex gap-1" aria-hidden><span className="h-2 w-2 rounded-full bg-line-strong transition-colors group-hover:bg-bad/70" /><span className="h-2 w-2 rounded-full bg-line-strong transition-colors group-hover:bg-warn/70" /><span className="h-2 w-2 rounded-full bg-line-strong transition-colors group-hover:bg-ok/70" /></span>
        <span className="font-mono text-[11px] text-ink-3">{title ?? language ?? 'code'}</span>
        <span className="ml-auto"><CopyButton text={code} /></span>
      </div>
      <pre className="scroll-thin overflow-x-auto p-3 font-mono text-[13px] leading-relaxed text-ink"><code>
        {lines.map((l, i) => (
          <span key={i} className={`block ${seen ? 'kl-fade' : 'opacity-0'} ${shell && l.startsWith('$') ? 'text-accent' : ''} ${l.trimStart().startsWith('#') ? 'text-ink-3' : ''}`}
            style={{ animationDelay: `${Math.min(i, 30) * 35}ms` }}>{l || '\u00a0'}</span>
        ))}
      </code></pre>
    </figure>
  )
}

function TypedCommands({ commands }: { commands: string[] }) {
  const [ref, seen] = useInView<HTMLDivElement>()
  const { shown, done } = useTypedLines(commands.map((c) => ({ text: c, typed: true })), seen, { cps: 45, pause: 180 })
  return (
    <div ref={ref} className="mt-3 rounded-lg border border-line bg-[#060a14] p-2">
      <p className="mb-1 text-[11px] text-ink-3">Try these in the terminal (type them — it sticks better):</p>
      <ul className="sr-only">{commands.map((c) => <li key={c}>{c}</li>)}</ul>
      <div aria-hidden>
        {commands.map((c, i) => {
          const l = shown[i]
          return (
            <div key={c} className="flex min-h-[22px] items-center justify-between gap-2 font-mono text-[13px]">
              <code className="truncate text-ink">
                {l && <><span className="text-ink-3">$ </span><span className={l.caret && !done ? 'kl-caret' : ''}>{l.partial}</span></>}
              </code>
              {(done || (l && !l.caret)) && <span className="kl-fade"><CopyButton text={c} /></span>}
            </div>
          )
        })}
      </div>
    </div>
  )
}

export function ExerciseCard({ s, result, done }: { s: Section; result?: ExerciseResult; done: boolean }) {
  const hasChecks = (s.check_items ?? []).length > 0
  return (
    <section className={`kl-fade-up my-5 rounded-xl border p-4 transition-colors duration-500 ${done ? 'border-ok/50 bg-ok/5' : 'border-accent/40 bg-accent/5'}`} aria-labelledby={`ex-${s.id}`}>
      <div className="flex items-center gap-2">
        <span className="rounded bg-accent/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-wide text-accent">Terminal</span>
        <h3 id={`ex-${s.id}`} className="font-semibold">{s.title ?? 'Practice'}</h3>
        {s.optional && <span className="text-[11px] text-ink-3">optional</span>}
        {done && <span className="kl-pop ml-auto text-xs font-medium text-ok">✓ Done</span>}
      </div>
      <Markdown className="mt-2 text-sm">{s.instructions ?? ''}</Markdown>
      {(s.commands ?? []).length > 0 && <TypedCommands commands={s.commands!} />}
      {hasChecks && (
        <ul className="mt-3 space-y-1 text-sm" aria-label="Exercise checks">
          {s.check_items!.map((item, i) => {
            const passed = done || result?.checks[i]?.passed
            return (
              <li key={i} className="flex items-start gap-2">
                <span key={String(passed)} className={passed ? 'kl-pop inline-block text-ok' : 'text-ink-3'}>{passed ? '✓' : '○'}</span>
                <Markdown className="text-sm [&_p]:m-0">{item}</Markdown>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

export function SectionView({ s, exercise, done }: { s: Section; exercise?: ExerciseResult; done?: boolean }) {
  switch (s.type) {
    case 'markdown':
      return (
        <section className="my-4">
          {s.title && <h2 className="mb-2 text-lg font-semibold">{s.title}</h2>}
          <Markdown>{s.content ?? ''}</Markdown>
        </section>
      )
    case 'code':
      return <CodeBlock code={s.content ?? ''} language={s.language} title={s.title} />
    case 'diagram':
      return <MermaidDiagram source={s.content ?? ''} title={s.title} />
    case 'callout': {
      const c = callouts[s.variant ?? 'info']
      return (
        <aside className={`kl-fade-up my-4 rounded-xl border-l-4 border p-4 ${c.cls}`}>
          <p className="mb-1 text-xs font-semibold uppercase tracking-wide text-ink-2"><span aria-hidden>{c.icon}</span> {s.title ?? c.label}</p>
          <Markdown className="text-sm">{s.content ?? ''}</Markdown>
        </aside>
      )
    }
    case 'widget':
      return <div className="my-5"><Widget id={s.widget ?? ''} /></div>
    case 'terminal_exercise':
      return <ExerciseCard s={s} result={exercise} done={!!done} />
  }
  return null
}
