import { type ButtonHTMLAttributes, type ReactNode, useEffect, useRef } from 'react'
import type { ItemState } from '../../types/api'

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'success'

const variants: Record<Variant, string> = {
  primary: 'bg-accent text-accent-ink hover:bg-accent-strong font-semibold',
  secondary: 'bg-panel-2 text-ink border border-line hover:border-line-strong',
  ghost: 'text-ink-2 hover:text-ink hover:bg-panel-2',
  danger: 'bg-bad/15 text-bad border border-bad/40 hover:bg-bad/25',
  success: 'bg-ok text-[#032016] hover:brightness-110 font-semibold',
}

export function Button({ variant = 'secondary', size = 'md', className = '', busy, children, ...rest }:
  ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: 'sm' | 'md'; busy?: boolean }) {
  const sz = size === 'sm' ? 'px-2.5 py-1 text-xs' : 'px-3.5 py-2 text-sm'
  return (
    <button
      {...rest}
      disabled={rest.disabled || busy}
      className={`inline-flex items-center justify-center gap-1.5 rounded-lg transition disabled:opacity-50 disabled:cursor-not-allowed ${sz} ${variants[variant]} ${className}`}
    >
      {busy && <Spinner />}
      {children}
    </button>
  )
}

export function Spinner({ className = '' }: { className?: string }) {
  return (
    <svg className={`h-4 w-4 animate-spin ${className}`} viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity=".25" strokeWidth="3" />
      <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
    </svg>
  )
}

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-xl border border-line bg-panel ${className}`}>{children}</div>
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <div className="flex items-center justify-center gap-2 p-10 text-ink-3" role="status">
      <Spinner /> {label}
    </div>
  )
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="m-6 rounded-xl border border-bad/40 bg-bad/10 p-5 text-sm">
      <p className="font-medium text-bad">Something went wrong</p>
      <p className="mt-1 text-ink-2">{message}</p>
      {onRetry && <Button className="mt-3" size="sm" onClick={onRetry}>Try again</Button>}
    </div>
  )
}

export function ProgressBar({ value, className = '', tone = 'accent' }: { value: number; className?: string; tone?: 'accent' | 'ok' }) {
  const v = Math.max(0, Math.min(100, value))
  return (
    <div className={`h-1.5 w-full overflow-hidden rounded-full bg-line ${className}`} role="progressbar" aria-valuenow={Math.round(v)} aria-valuemin={0} aria-valuemax={100}>
      <div className={`h-full rounded-full ${tone === 'ok' ? 'bg-ok' : 'bg-accent'} transition-all`} style={{ width: `${v}%` }} />
    </div>
  )
}

const stateStyle: Record<ItemState, { label: string; cls: string }> = {
  locked: { label: 'Locked', cls: 'text-ink-3 border-line' },
  available: { label: 'Available', cls: 'text-accent border-accent/40' },
  in_progress: { label: 'In progress', cls: 'text-warn border-warn/40' },
  completed: { label: 'Completed', cls: 'text-ok border-ok/40' },
  coming_soon: { label: 'Coming soon', cls: 'text-ink-3 border-line border-dashed' },
}

export function StateBadge({ state }: { state: ItemState }) {
  const s = stateStyle[state]
  return <span className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium ${s.cls}`}>{s.label}</span>
}

export function StateIcon({ state, className = 'h-4 w-4' }: { state: ItemState; className?: string }) {
  if (state === 'completed')
    return (
      <svg className={`${className} text-ok`} viewBox="0 0 20 20" fill="currentColor" aria-label="Completed">
        <path fillRule="evenodd" d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm3.7-9.3a1 1 0 0 0-1.4-1.4L9 10.6 7.7 9.3a1 1 0 0 0-1.4 1.4l2 2a1 1 0 0 0 1.4 0l4-4Z" clipRule="evenodd" />
      </svg>
    )
  if (state === 'locked' || state === 'coming_soon')
    return (
      <svg className={`${className} text-ink-3`} viewBox="0 0 20 20" fill="currentColor" aria-label="Locked">
        <path fillRule="evenodd" d="M10 2a4 4 0 0 0-4 4v2H5a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6a2 2 0 0 0-2-2h-1V6a4 4 0 0 0-4-4Zm2 6V6a2 2 0 1 0-4 0v2h4Z" clipRule="evenodd" />
      </svg>
    )
  if (state === 'in_progress')
    return (
      <svg className={`${className} text-warn`} viewBox="0 0 20 20" aria-label="In progress">
        <circle cx="10" cy="10" r="7" fill="none" stroke="currentColor" strokeWidth="2" />
        <path d="M10 3a7 7 0 0 1 0 14Z" fill="currentColor" />
      </svg>
    )
  return (
    <svg className={`${className} text-accent`} viewBox="0 0 20 20" aria-label="Available">
      <circle cx="10" cy="10" r="7" fill="none" stroke="currentColor" strokeWidth="2" />
    </svg>
  )
}

/** Accessible confirmation dialog for destructive actions. */
export function ConfirmDialog({ open, title, body, confirmLabel, onConfirm, onCancel }: {
  open: boolean; title: string; body: ReactNode; confirmLabel: string; onConfirm: () => void; onCancel: () => void
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal?.()
    if (!open && d.open) d.close?.()
  }, [open])
  if (!open) return null
  return (
    <dialog ref={ref} onCancel={onCancel} open={typeof HTMLDialogElement === 'undefined' ? true : undefined}
      className="m-auto w-[min(92vw,420px)] rounded-xl border border-line bg-panel p-5 text-ink backdrop:bg-black/60" aria-labelledby="confirm-title">
      <h2 id="confirm-title" className="text-base font-semibold">{title}</h2>
      <div className="mt-2 text-sm text-ink-2">{body}</div>
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="ghost" onClick={onCancel}>Cancel</Button>
        <Button variant="danger" onClick={onConfirm} autoFocus>{confirmLabel}</Button>
      </div>
    </dialog>
  )
}

export function SimBadge() {
  return (
    <span title="Commands run against a simulated cluster inside KubeLab, never a real machine."
      className="inline-flex items-center gap-1 rounded-full border border-accent/30 bg-accent/10 px-2 py-0.5 text-[11px] font-medium text-accent">
      <span className="h-1.5 w-1.5 rounded-full bg-accent" /> Simulated cluster
    </span>
  )
}

export function Logo({ className = '' }: { className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2 font-semibold tracking-tight ${className}`}>
      <svg viewBox="0 0 32 32" className="h-7 w-7" aria-hidden>
        <rect width="32" height="32" rx="7" fill="#16213a" />
        <path d="M16 5l9.5 4.6 2.3 10.3-6.6 8.3H10.8l-6.6-8.3L6.5 9.6z" fill="none" stroke="#38bdf8" strokeWidth="2.2" strokeLinejoin="round" />
        <circle cx="16" cy="16.5" r="3.2" fill="#38bdf8" />
      </svg>
      KubeLab
    </span>
  )
}
