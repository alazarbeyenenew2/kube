import { useState } from 'react'
import type { ClusterView, PodView } from '../../types/api'

const statusColor = (s: string) => {
  if (s === 'Running' || s === 'Completed' || s === 'Bound') return 'text-ok'
  if (/Err|BackOff|Error|Failed|CrashLoop|Unschedulable|Lost/.test(s)) return 'text-bad'
  return 'text-warn'
}

function Labels({ labels }: { labels: Record<string, string> | null }) {
  const e = Object.entries(labels ?? {})
  if (!e.length) return null
  return (
    <div className="mt-1 flex flex-wrap gap-1">
      {e.map(([k, v]) => <span key={k} className="rounded bg-panel-2 px-1.5 py-px font-mono text-[10px] text-ink-2">{k}={v}</span>)}
    </div>
  )
}

function PodCard({ p }: { p: PodView }) {
  return (
    <div className="rounded-lg border border-line bg-panel-2/50 p-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate font-mono text-xs text-ink" title={p.name}>{p.name}</span>
        <span className={`shrink-0 text-[11px] font-medium ${statusColor(p.status)}`}>{p.status}</span>
      </div>
      <div className="mt-0.5 text-[11px] text-ink-3">
        {p.readyText} ready · {p.node || 'unscheduled'}{p.ip ? ` · ${p.ip}` : ''}{p.restarts ? ` · ${p.restarts} restarts` : ''}
      </div>
      {p.claims && p.claims.length > 0 && <div className="mt-0.5 text-[11px] text-ink-3">claims: <span className="font-mono">{p.claims.join(', ')}</span></div>}
      <Labels labels={p.labels} />
    </div>
  )
}

const TABS = ['Overview', 'Pods', 'Workloads', 'Network', 'Config', 'Storage', 'Events'] as const
type Tab = (typeof TABS)[number]

/** Read-only, always-current picture of the virtual cluster. */
export function ClusterExplorer({ view }: { view: ClusterView | null }) {
  const [tab, setTab] = useState<Tab>('Overview')
  const [ns, setNs] = useState<string>('default')
  if (!view) return <div className="p-4 text-sm text-ink-3">Starting the lab…</div>
  const inNs = <T extends { namespace: string }>(xs: T[]) => xs.filter((x) => ns === '*' || x.namespace === ns)
  const pods = inNs(view.pods ?? [])
  const deps = inNs(view.deployments ?? [])
  const rss = inNs(view.replicaSets ?? [])
  const svcs = inNs(view.services ?? [])
  const cms = inNs(view.configMaps ?? [])
  const secrets = inNs(view.secrets ?? [])
  const stss = inNs(view.statefulSets ?? [])
  const claims = inNs(view.persistentVolumeClaims ?? [])
  const volumes = view.persistentVolumes ?? []
  const classes = view.storageClasses ?? []
  const events = inNs(view.events ?? []).slice().reverse()

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-line px-3 py-2">
        <h2 className="text-xs font-semibold uppercase tracking-wide text-ink-3">Cluster explorer</h2>
        <select value={ns} onChange={(e) => setNs(e.target.value)} aria-label="Namespace"
          className="ml-auto rounded border border-line bg-panel px-1.5 py-0.5 text-xs text-ink-2">
          {(view.namespaces ?? []).map((n) => <option key={n} value={n}>{n}</option>)}
          <option value="*">all namespaces</option>
        </select>
      </div>
      <div className="flex gap-1 overflow-x-auto border-b border-line px-2 py-1 scroll-thin" role="tablist">
        {TABS.map((t) => (
          <button key={t} role="tab" aria-selected={tab === t} onClick={() => setTab(t)}
            className={`shrink-0 rounded px-2 py-1 text-xs ${tab === t ? 'bg-panel-2 text-ink' : 'text-ink-3 hover:text-ink'}`}>
            {t}{t === 'Events' && events.some((e) => e.type === 'Warning') ? ' ⚠' : ''}
          </button>
        ))}
      </div>
      <div className="scroll-thin min-h-0 flex-1 space-y-2 overflow-y-auto p-3 text-sm">
        {tab === 'Overview' && (
          <>
            {(view.nodes ?? []).map((n) => (
              <div key={n.name} className="rounded-lg border border-line p-2">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs">{n.name}</span>
                  <span className={`text-[11px] ${n.ready ? 'text-ok' : 'text-bad'}`}>{n.ready ? 'Ready' : 'NotReady'}</span>
                </div>
                <div className="text-[11px] text-ink-3">{n.roles === '<none>' ? 'worker' : n.roles}{!n.schedulable ? ' · no workloads' : ''}</div>
                <div className="mt-1.5 flex flex-wrap gap-1">
                  {(view.pods ?? []).filter((p) => p.node === n.name).map((p) => (
                    <span key={p.name} title={`${p.name} — ${p.status}`}
                      className={`h-3 w-3 rounded-sm ${p.status === 'Running' && p.ready ? 'bg-ok' : /Err|BackOff|Crash|Error/.test(p.status) ? 'bg-bad' : 'bg-warn'}`} />
                  ))}
                </div>
              </div>
            ))}
            <p className="text-[11px] text-ink-3">Each square is a Pod: green = running and ready, amber = starting, red = failing.</p>
          </>
        )}
        {tab === 'Pods' && (pods.length ? pods.map((p) => <PodCard key={p.name} p={p} />) : <Empty what="Pods" />)}
        {tab === 'Workloads' && (
          <>
            {deps.length + stss.length === 0 && <Empty what="Deployments or StatefulSets" />}
            {deps.map((d) => (
              <div key={d.name} className="rounded-lg border border-line p-2">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs">deploy/{d.name}</span>
                  <span className={`text-[11px] ${d.stuck ? 'text-bad' : d.available === d.replicas ? 'text-ok' : 'text-warn'}`}>
                    {d.available}/{d.replicas} available{d.stuck ? ' · stuck' : d.progressing ? ' · rolling out' : ''}
                  </span>
                </div>
                <div className="text-[11px] text-ink-3">{d.images.join(', ')} · revision {d.revision}</div>
                <div className="mt-1 space-y-0.5 border-l border-line pl-2">
                  {rss.filter((r) => r.deployment === d.name).map((r) => (
                    <div key={r.name} className="text-[11px] text-ink-2"><span className="font-mono">rs/{r.name}</span> · {r.ready}/{r.desired} · {r.image}</div>
                  ))}
                </div>
              </div>
            ))}
            {stss.map((s) => (
              <div key={s.name} className="rounded-lg border border-line p-2">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs">sts/{s.name}</span>
                  <span className={`text-[11px] ${s.stuck ? 'text-bad' : s.ready === s.replicas ? 'text-ok' : 'text-warn'}`}>
                    {s.ready}/{s.replicas} ready{s.stuck ? ' · stuck' : s.progressing ? ' · in progress' : ''}
                  </span>
                </div>
                <div className="text-[11px] text-ink-3">
                  {s.images.join(', ')}{s.serviceName ? ` · service ${s.serviceName}` : ''}{(s.claimTemplates ?? []).length ? ` · claims: ${(s.claimTemplates ?? []).join(', ')}` : ''}
                </div>
                <div className="mt-1 space-y-0.5 border-l border-line pl-2">
                  {pods.filter((p) => p.owner === `StatefulSet/${s.name}`).map((p) => (
                    <div key={p.name} className="text-[11px] text-ink-2">
                      <span className="font-mono">{p.name}</span> · <span className={statusColor(p.status)}>{p.status}</span>{p.claims?.length ? ` · ${p.claims.join(', ')}` : ''}
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </>
        )}
        {tab === 'Network' && (svcs.length ? svcs.map((s) => (
          <div key={s.name} className="rounded-lg border border-line p-2">
            <div className="flex items-center justify-between">
              <span className="font-mono text-xs">svc/{s.name}</span>
              <span className="text-[11px] text-ink-3">{s.type} · {s.clusterIP}</span>
            </div>
            <div className="text-[11px] text-ink-3">ports: {(s.ports ?? []).map((p) => `${p.port}→${p.targetPort ?? p.port}${p.nodePort ? ` (node ${p.nodePort})` : ''}`).join(', ')}</div>
            {s.selector && Object.keys(s.selector).length > 0 && <div className="text-[11px] text-ink-3">selector: <Labels labels={s.selector} /></div>}
            <div className={`mt-1 text-[11px] ${(s.endpoints ?? []).length ? 'text-ok' : 'text-bad'}`}>
              {(s.endpoints ?? []).length ? `→ ${(s.endpoints ?? []).map((e) => `${e.podName} (${e.ip}:${e.port})`).join(', ')}` : '→ no endpoints'}
            </div>
          </div>
        )) : <Empty what="Services" />)}
        {tab === 'Config' && (
          <>
            {cms.map((c) => <div key={c.name} className="rounded-lg border border-line p-2"><span className="font-mono text-xs">cm/{c.name}</span><div className="text-[11px] text-ink-3">keys: {(c.keys ?? []).join(', ') || '—'}</div></div>)}
            {secrets.map((c) => <div key={c.name} className="rounded-lg border border-line p-2"><span className="font-mono text-xs">secret/{c.name}</span><div className="text-[11px] text-ink-3">keys: {(c.keys ?? []).join(', ') || '—'} (values hidden)</div></div>)}
            {cms.length + secrets.length === 0 && <Empty what="ConfigMaps or Secrets" />}
          </>
        )}
        {tab === 'Storage' && (
          <>
            <h3 className="text-[11px] font-semibold uppercase tracking-wide text-ink-3">Claims</h3>
            {claims.length === 0 && <Empty what="PersistentVolumeClaims" />}
            {claims.map((c) => (
              <div key={`${c.namespace}/${c.name}`} className="rounded-lg border border-line p-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs">pvc/{c.name}</span>
                  <span className={`shrink-0 text-[11px] font-medium ${statusColor(c.status)}`}>{c.status}</span>
                </div>
                <div className="text-[11px] text-ink-3">
                  {c.capacity || c.request} · {c.accessModes} · class {c.storageClass || '<none>'}
                </div>
                <div className="text-[11px] text-ink-3">
                  {c.volume ? <>→ <span className="font-mono">{c.volume}</span></> : 'no volume yet'}{c.usedBy.length ? ` · used by ${c.usedBy.join(', ')}` : ' · not used by any Pod'}
                </div>
              </div>
            ))}
            <h3 className="pt-1 text-[11px] font-semibold uppercase tracking-wide text-ink-3">Volumes (cluster-wide)</h3>
            {volumes.length === 0 && <p className="text-xs text-ink-3">No PersistentVolumes yet.</p>}
            {volumes.map((v) => (
              <div key={v.name} className="rounded-lg border border-line p-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs" title={v.name}>pv/{v.name}</span>
                  <span className={`shrink-0 text-[11px] font-medium ${statusColor(v.status)}`}>{v.status}</span>
                </div>
                <div className="text-[11px] text-ink-3">
                  {v.capacity} · {v.accessModes} · {v.reclaimPolicy}{v.node ? ` · on ${v.node}` : ''}{v.claim ? ` · claim ${v.claim}` : ''}
                </div>
                {v.files > 0 && <div className="text-[11px] text-ink-3">{v.files} file{v.files === 1 ? '' : 's'} stored</div>}
              </div>
            ))}
            <h3 className="pt-1 text-[11px] font-semibold uppercase tracking-wide text-ink-3">Storage classes</h3>
            {classes.map((sc) => (
              <div key={sc.name} className="text-[11px] text-ink-2">
                <span className="font-mono">{sc.name}</span>{sc.default ? ' (default)' : ''} · {sc.provisioner} · {sc.volumeBindingMode} · {sc.reclaimPolicy}
              </div>
            ))}
          </>
        )}
        {tab === 'Events' && (events.length ? (
          <ol className="space-y-1.5">
            {events.map((e, i) => (
              <li key={i} className="border-l-2 pl-2 text-[11px]" style={{ borderColor: e.type === 'Warning' ? 'var(--color-warn)' : 'var(--color-line-strong)' }}>
                <span className={e.type === 'Warning' ? 'font-medium text-warn' : 'text-ink-2'}>{e.reason}</span>
                <span className="text-ink-3"> · {e.kind.toLowerCase()}/{e.name}{e.count > 1 ? ` ×${e.count}` : ''}</span>
                <div className="text-ink-2">{e.message}</div>
              </li>
            ))}
          </ol>
        ) : <Empty what="events" />)}
      </div>
    </div>
  )
}

function Empty({ what }: { what: string }) {
  return <p className="text-xs text-ink-3">No {what} in this namespace yet.</p>
}
