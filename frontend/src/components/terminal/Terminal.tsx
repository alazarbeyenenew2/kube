import { type KeyboardEvent, useEffect, useRef, useState } from 'react'
import type { ClusterView } from '../../types/api'
import type { TermLine } from '../../hooks/useLab'

const VERBS = ['get', 'describe', 'logs', 'exec', 'explain', 'run', 'create', 'apply', 'delete', 'expose', 'scale', 'autoscale', 'set', 'rollout', 'label', 'annotate', 'top', 'auth', 'cordon', 'uncordon', 'drain', 'api-resources', 'version', 'cluster-info', 'config']
const HELM = ['repo', 'search', 'show', 'template', 'install', 'upgrade', 'rollback', 'history', 'list', 'status', 'get', 'uninstall']
const RESOURCES = ['pods', 'deployments', 'replicasets', 'statefulsets', 'services', 'endpoints', 'configmaps', 'secrets', 'pvc', 'pv', 'storageclasses', 'resourcequotas', 'limitranges', 'hpa', 'ingresses', 'ingressclasses', 'networkpolicies', 'serviceaccounts', 'roles', 'rolebindings', 'clusterroles', 'clusterrolebindings', 'namespaces', 'nodes', 'events', 'all']

/** Suggests completions for the last word of the input from known verbs, resources and object names. */
export function complete(input: string, view: ClusterView | null): string[] {
  const parts = input.split(/\s+/)
  const word = parts[parts.length - 1] ?? ''
  const prev = parts.slice(0, -1)
  let pool: string[] = []
  if (prev.length === 0) pool = ['kubectl', 'helm', 'curl', 'help', 'clear', 'ls', 'cat']
  else if (prev[0] === 'helm' && prev.length === 1) pool = HELM
  else if (prev[0] === 'helm' && view && ['upgrade', 'rollback', 'history', 'status', 'uninstall'].includes(prev[1]) && prev.length === 2) pool = (view.helmReleases ?? []).map((r) => r.name)
  else if (prev[0] === 'kubectl' && prev.length === 1) pool = VERBS
  else if (prev[0] === 'kubectl' && prev.length === 2) pool = prev[1] === 'rollout' ? ['status', 'history', 'undo', 'restart'] : prev[1] === 'top' ? ['pods', 'nodes'] : prev[1] === 'auth' ? ['can-i', 'whoami'] : ['cordon', 'uncordon', 'drain'].includes(prev[1]) ? (view?.nodes ?? []).map((n) => n.name) : RESOURCES
  else if (view) {
    const res = prev[2] ?? ''
    if (prev[1] === 'apply' || prev[0] === 'cat' || prev[prev.length - 1] === '-f') pool = view.files
    else if (/^(po|pod|pods)$/.test(res) || prev[1] === 'logs' || prev[1] === 'exec') pool = view.pods.map((p) => p.name)
    else if (/^(deploy|deployment|deployments)$/.test(res)) pool = view.deployments.map((d) => d.name)
    else if (/^(svc|service|services)$/.test(res)) pool = view.services.map((s) => s.name)
    else if (/^(cm|configmap|configmaps)$/.test(res)) pool = view.configMaps.map((c) => c.name)
    else if (/^(secret|secrets)$/.test(res)) pool = view.secrets.map((c) => c.name)
    else if (/^(no|node|nodes)$/.test(res)) pool = view.nodes.map((n) => n.name)
    else if (/^(sts|statefulset|statefulsets)$/.test(res)) pool = (view.statefulSets ?? []).map((s) => s.name)
    else if (/^(pvc|persistentvolumeclaims?)$/.test(res)) pool = (view.persistentVolumeClaims ?? []).map((c) => c.name)
    else if (/^(pv|persistentvolumes?)$/.test(res)) pool = (view.persistentVolumes ?? []).map((v) => v.name)
    else if (/^(sc|storageclass|storageclasses)$/.test(res)) pool = (view.storageClasses ?? []).map((s) => s.name)
    else if (/^(quota|resourcequotas?)$/.test(res)) pool = (view.resourceQuotas ?? []).map((q) => q.name)
    else if (/^(limits|limitranges?)$/.test(res)) pool = (view.limitRanges ?? []).map((l) => l.name)
    else if (/^(hpa|horizontalpodautoscalers?)$/.test(res)) pool = (view.horizontalPodAutoscalers ?? []).map((h) => h.name)
    else if (/^(ing|ingress|ingresses)$/.test(res)) pool = (view.ingresses ?? []).map((i) => i.name)
    else if (/^(netpol|networkpolic(y|ies))$/.test(res)) pool = (view.networkPolicies ?? []).map((n) => n.name)
    else if (/^(sa|serviceaccounts?)$/.test(res)) pool = (view.serviceAccounts ?? []).map((n) => n.name)
    else if (/^roles?$/.test(res)) pool = (view.roles ?? []).map((n) => n.name)
    else if (/^rolebindings?$/.test(res)) pool = (view.roleBindings ?? []).map((n) => n.name)
    else if (/^(ns|namespaces?)$/.test(res)) pool = view.namespaces
    else pool = [...view.deployments.map((d) => `deployment/${d.name}`), ...(view.statefulSets ?? []).map((s) => `statefulset/${s.name}`), ...view.pods.map((p) => p.name)]
  }
  return pool.filter((p) => p.startsWith(word) && p !== word)
}

function commonPrefix(xs: string[]) {
  if (!xs.length) return ''
  let p = xs[0]
  for (const x of xs) while (!x.startsWith(p)) p = p.slice(0, -1)
  return p
}

export function Terminal({ lines, busy, history, onRun, view, disabled, height = 'h-full', autoFocus }: {
  lines: TermLine[]; busy: boolean; history: string[]; onRun: (cmd: string) => void; view: ClusterView | null
  disabled?: boolean; height?: string; autoFocus?: boolean
}) {
  const [input, setInput] = useState('')
  const [hIdx, setHIdx] = useState<number | null>(null)
  const [suggest, setSuggest] = useState<string[]>([])
  const inputRef = useRef<HTMLInputElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (scrollRef.current) scrollRef.current.scrollTop = scrollRef.current.scrollHeight
  }, [lines, busy])

  useEffect(() => { if (autoFocus && !disabled) inputRef.current?.focus() }, [autoFocus, disabled])
  useEffect(() => { if (!busy && !disabled) inputRef.current?.focus({ preventScroll: true }) }, [busy, disabled])

  const submit = () => {
    if (busy || disabled) return
    onRun(input)
    setInput('')
    setHIdx(null)
    setSuggest([])
  }

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') { e.preventDefault(); submit() }
    else if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (!history.length) return
      const i = hIdx === null ? history.length - 1 : Math.max(0, hIdx - 1)
      setHIdx(i); setInput(history[i])
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (hIdx === null) return
      const i = hIdx + 1
      if (i >= history.length) { setHIdx(null); setInput('') } else { setHIdx(i); setInput(history[i]) }
    } else if (e.key === 'Tab') {
      e.preventDefault()
      const opts = complete(input, view)
      if (!opts.length) return
      const word = input.split(/\s+/).pop() ?? ''
      const pre = opts.length === 1 ? opts[0] + ' ' : commonPrefix(opts)
      if (pre.length > word.length) setInput(input.slice(0, input.length - word.length) + pre)
      setSuggest(opts.length > 1 ? opts.slice(0, 12) : [])
    } else if (e.key === 'l' && e.ctrlKey) {
      e.preventDefault(); onRun('clear')
    } else if (e.key === 'c' && e.ctrlKey && !window.getSelection()?.toString()) {
      e.preventDefault(); setInput(''); setSuggest([])
    } else setSuggest([])
  }

  return (
    <div className={`flex ${height} min-h-0 flex-col bg-[#060a14] font-mono text-[13px] leading-relaxed`}
      onClick={() => { if (!window.getSelection()?.toString()) inputRef.current?.focus() }}>
      <div ref={scrollRef} className="scroll-thin min-h-0 flex-1 overflow-y-auto px-3 py-2" role="log" aria-live="polite" aria-label="Terminal output">
        {lines.map((l) => (
          <div key={l.id} className="whitespace-pre-wrap break-words">
            {l.kind === 'input' ? (
              <><span className="text-ok">learner@kubelab</span><span className="text-ink-3">:~$ </span><span className="text-ink">{l.text}</span></>
            ) : l.kind === 'error' ? <span className="text-bad">{l.text}</span>
              : l.kind === 'info' ? <span className="text-ink-3">{l.text}</span>
                : <span className="text-[#d6deeb]">{l.text}</span>}
          </div>
        ))}
        {suggest.length > 0 && <div className="text-ink-3">{suggest.join('   ')}</div>}
        <div className="flex items-center">
          <label htmlFor="term-input" className="shrink-0"><span className="text-ok">learner@kubelab</span><span className="text-ink-3">:~$&nbsp;</span></label>
          <input id="term-input" ref={inputRef} value={input} onChange={(e) => setInput(e.target.value)} onKeyDown={onKey}
            disabled={disabled} spellCheck={false} autoComplete="off" autoCapitalize="off" maxLength={2000}
            aria-label="Terminal command input"
            className="min-w-0 flex-1 bg-transparent text-ink caret-accent outline-none focus-visible:outline-none" />
          {busy && <span className="ml-2 animate-pulse text-ink-3">running…</span>}
        </div>
      </div>
    </div>
  )
}
