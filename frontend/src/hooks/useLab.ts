import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type CommandResponse } from '../services/api'
import type { ExerciseResult, Lab, ValidationIssue } from '../types/api'

export interface TermLine {
  id: number
  kind: 'input' | 'output' | 'error' | 'info'
  text: string
}

let lineId = 0
const line = (kind: TermLine['kind'], text: string): TermLine => ({ id: ++lineId, kind, text })

const MAX_LINES = 600

export interface LabHandle {
  lab: Lab | null
  lines: TermLine[]
  busy: boolean
  error: string | null
  exercises: ExerciseResult[] | null
  history: string[]
  run: (cmd: string) => Promise<void>
  apply: (filename: string, content: string, dryRun?: boolean) => Promise<{ ok: boolean; validation: ValidationIssue[] }>
  save: (filename: string, content: string) => Promise<ValidationIssue[]>
  removeFile: (filename: string) => Promise<void>
  reset: () => Promise<void>
  reload: () => void
}

/**
 * Opens (or resumes) the learner's lab for a context and exposes terminal
 * actions. State lives on the server, so a browser refresh resumes the lab.
 */
export function useLab(context: string | null, opts: { onMutated?: (r: CommandResponse) => void } = {}): LabHandle {
  const [lab, setLab] = useState<Lab | null>(null)
  const [lines, setLines] = useState<TermLine[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [exercises, setExercises] = useState<ExerciseResult[] | null>(null)
  const [history, setHistory] = useState<string[]>([])
  const [nonce, setNonce] = useState(0)
  const onMutated = useRef(opts.onMutated)
  onMutated.current = opts.onMutated

  const push = useCallback((...ls: TermLine[]) => setLines((prev) => [...prev, ...ls].slice(-MAX_LINES)), [])

  useEffect(() => {
    if (!context) return
    let cancelled = false
    setError(null)
    setLab(null)
    api.openLab(context)
      .then((r) => {
        if (cancelled) return
        setLab(r.lab)
        const h = r.history.map((x) => x.command)
        setHistory(h)
        setLines([
          line('info', 'Connected to the simulated cluster "kubelab" (3 nodes). Commands run inside KubeLab — never on a real machine.'),
          line('info', h.length ? `Resumed your lab — ${h.length} earlier command(s). Press ↑ to recall them, type "help" for supported commands.` : 'Type "help" to see supported commands, ↑/↓ for history, Tab to complete.'),
        ])
      })
      .catch((e) => !cancelled && setError(e instanceof ApiError ? e.message : String(e)))
    return () => { cancelled = true }
  }, [context, nonce])

  const handle = useCallback((r: CommandResponse) => {
    setLab(r.lab)
    if (r.exercises) setExercises(r.exercises)
    if (r.result.mutated) onMutated.current?.(r)
  }, [])

  const run = useCallback(async (raw: string) => {
    const cmd = raw.trim()
    if (!lab) return
    if (!cmd) { push(line('input', '')); return }
    setHistory((h) => (h[h.length - 1] === cmd ? h : [...h, cmd].slice(-200)))
    if (cmd === 'clear') { setLines([]); return }
    push(line('input', cmd))
    setBusy(true)
    try {
      const r = await api.command(lab.id, cmd)
      if (r.result.output) push(line(r.result.error ? 'error' : 'output', r.result.output))
      handle(r)
    } catch (e) {
      push(line('error', e instanceof ApiError ? e.message : 'The command could not be sent. Check your connection.'))
    } finally {
      setBusy(false)
    }
  }, [lab, push, handle])

  const apply = useCallback(async (filename: string, content: string, dryRun = false) => {
    if (!lab) return { ok: false, validation: [] }
    setBusy(true)
    const cmd = `kubectl apply -f ${filename}${dryRun ? ' --dry-run=client' : ''}`
    push(line('input', cmd))
    try {
      const r = await api.apply(lab.id, filename, content, dryRun)
      if (r.result.output) push(line(r.result.error ? 'error' : 'output', r.result.output))
      setHistory((h) => [...h, cmd].slice(-200))
      handle(r)
      return { ok: !r.result.error, validation: r.validation ?? [] }
    } catch (e) {
      const msg = e instanceof ApiError ? e.message : String(e)
      push(line('error', msg))
      return { ok: false, validation: [] }
    } finally {
      setBusy(false)
    }
  }, [lab, push, handle])

  const save = useCallback(async (filename: string, content: string) => {
    if (!lab) return []
    const r = await api.saveFile(lab.id, filename, content)
    setLab(r.lab)
    return r.validation
  }, [lab])

  const removeFile = useCallback(async (filename: string) => {
    if (!lab) return
    const r = await api.deleteFile(lab.id, filename)
    setLab(r.lab)
  }, [lab])

  const reset = useCallback(async () => {
    if (!lab) return
    setBusy(true)
    try {
      const r = await api.resetLab(lab.id)
      setLab(r.lab)
      setHistory([])
      setLines([line('info', 'Lab reset to its starting state. Your progress and hints are kept.')])
      onMutated.current?.({ result: { output: '', error: false, mutated: true }, lab: r.lab })
    } catch (e) {
      push(line('error', e instanceof ApiError ? e.message : String(e)))
    } finally {
      setBusy(false)
    }
  }, [lab, push])

  return { lab, lines, busy, error, exercises, history, run, apply, save, removeFile, reset, reload: () => setNonce((n) => n + 1) }
}
