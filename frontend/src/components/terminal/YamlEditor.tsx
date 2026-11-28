import { useEffect, useMemo, useRef, useState } from 'react'
import type { LabHandle } from '../../hooks/useLab'
import type { ValidationIssue } from '../../types/api'
import { api } from '../../services/api'
import { Button } from '../ui/ui'

const STARTER = `apiVersion: v1
kind: Pod
metadata:
  name: my-pod
  labels:
    app: my-pod
spec:
  containers:
    - name: app
      image: nginx
      ports:
        - containerPort: 80
`

/** A lightweight YAML editor with line numbers, live validation and Apply. */
export function YamlEditor({ handle }: { handle: LabHandle }) {
  const files = handle.lab?.files ?? {}
  const names = Object.keys(files).sort()
  const [current, setCurrent] = useState<string>(names[0] ?? 'manifest.yaml')
  const [text, setText] = useState<string>(files[current] ?? STARTER)
  const [issues, setIssues] = useState<ValidationIssue[]>([])
  const [status, setStatus] = useState<string>('')
  const [newName, setNewName] = useState('')
  const taRef = useRef<HTMLTextAreaElement>(null)
  const gutterRef = useRef<HTMLDivElement>(null)
  const labId = handle.lab?.id
  const dirty = useRef(false)

  // When the file list changes (e.g. after reset), keep the editor in sync.
  useEffect(() => {
    if (!handle.lab) return
    if (handle.lab.files[current] !== undefined && handle.lab.files[current] !== text && !dirty.current) setText(handle.lab.files[current])
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [handle.lab])

  // Debounced live validation (server-side, same rules as kubectl apply).
  useEffect(() => {
    if (!labId) return
    const t = setTimeout(() => {
      api.validateYaml(labId, text).then((r) => setIssues(r.validation)).catch(() => {})
    }, 450)
    return () => clearTimeout(t)
  }, [text, labId])

  const lineCount = useMemo(() => text.split('\n').length, [text])
  const badLines = useMemo(() => new Set(issues.map((i) => i.line)), [issues])

  const open = (name: string) => {
    setCurrent(name)
    setText(files[name] ?? '')
    dirty.current = false
    setStatus('')
  }

  const onApply = async (dry = false) => {
    const r = await handle.apply(current, text, dry)
    dirty.current = false
    setIssues(r.validation)
    setStatus(r.ok ? (dry ? 'Dry run OK — nothing was changed.' : 'Applied. See the terminal for kubectl output.') : 'Apply failed — see the problems below and the terminal output.')
  }

  const onSave = async () => {
    const v = await handle.save(current, text)
    dirty.current = false
    setIssues(v)
    setStatus(`Saved ${current}. Run "kubectl apply -f ${current}" in the terminal, or press Apply.`)
  }

  const createFile = () => {
    const n = newName.trim()
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$/.test(n)) { setStatus('Use a simple file name like web.yaml'); return }
    setCurrent(n); setText(STARTER); setNewName(''); dirty.current = true
    setStatus(`New file ${n} — save or apply to store it in the lab.`)
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#060a14]">
      <div className="flex flex-wrap items-center gap-1 border-b border-line px-2 py-1.5">
        {[...new Set([...names, current])].map((n) => (
          <button key={n} onClick={() => open(n)}
            className={`rounded px-2 py-0.5 font-mono text-xs ${n === current ? 'bg-panel-2 text-ink' : 'text-ink-3 hover:text-ink'}`}>
            {n}{!files[n] ? ' •' : ''}
          </button>
        ))}
        <form className="ml-auto flex items-center gap-1" onSubmit={(e) => { e.preventDefault(); createFile() }}>
          <input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="new-file.yaml" aria-label="New file name"
            className="w-32 rounded border border-line bg-panel px-2 py-0.5 font-mono text-xs text-ink placeholder:text-ink-3" />
          <Button size="sm" variant="ghost" type="submit">New</Button>
        </form>
      </div>
      <div className="relative flex min-h-0 flex-1 overflow-hidden">
        <div ref={gutterRef} aria-hidden className="select-none overflow-hidden border-r border-line bg-panel/40 px-2 py-2 text-right font-mono text-[13px] leading-[1.6] text-ink-3">
          {Array.from({ length: lineCount }, (_, i) => (
            <div key={i} className={badLines.has(i + 1) ? 'text-bad' : ''}>{i + 1}</div>
          ))}
        </div>
        <textarea ref={taRef} value={text} spellCheck={false} aria-label={`Editing ${current}`}
          onChange={(e) => { setText(e.target.value); dirty.current = true }}
          onScroll={(e) => { if (gutterRef.current) gutterRef.current.scrollTop = e.currentTarget.scrollTop }}
          onKeyDown={(e) => {
            if (e.key === 'Tab') {
              e.preventDefault()
              const t = e.currentTarget, s = t.selectionStart
              const v = text.slice(0, s) + '  ' + text.slice(t.selectionEnd)
              setText(v); dirty.current = true
              requestAnimationFrame(() => { t.selectionStart = t.selectionEnd = s + 2 })
            }
            if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') { e.preventDefault(); onApply() }
          }}
          className="scroll-thin min-h-0 flex-1 resize-none bg-transparent px-3 py-2 font-mono text-[13px] leading-[1.6] text-ink outline-none" />
      </div>
      <div className="border-t border-line px-3 py-2">
        {issues.length > 0 ? (
          <ul className="mb-2 max-h-24 overflow-y-auto text-xs text-bad" aria-label="YAML problems">
            {issues.map((i, k) => <li key={k} className="font-mono">⚠ {i.text}</li>)}
          </ul>
        ) : <p className="mb-2 text-xs text-ok">✓ No problems found</p>}
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="primary" onClick={() => onApply(false)} busy={handle.busy} title="Ctrl+Enter">Apply</Button>
          <Button size="sm" onClick={() => onApply(true)} disabled={handle.busy}>Dry run</Button>
          <Button size="sm" variant="ghost" onClick={onSave} disabled={handle.busy}>Save only</Button>
          {status && <span className="text-xs text-ink-2" role="status">{status}</span>}
        </div>
      </div>
    </div>
  )
}
