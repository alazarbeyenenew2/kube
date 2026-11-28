import { type ReactNode, useEffect, useState } from 'react'

// Interactive teaching diagrams. Ids must match backend content.Widgets.

function Frame({ title, children, footer }: { title: string; children: ReactNode; footer?: ReactNode }) {
  return (
    <figure className="overflow-hidden rounded-xl border border-line bg-panel">
      <figcaption className="border-b border-line px-4 py-2 text-xs font-semibold uppercase tracking-wide text-ink-3">{title}</figcaption>
      <div className="p-4">{children}</div>
      {footer && <div className="border-t border-line bg-panel-2/40 px-4 py-3 text-sm text-ink-2">{footer}</div>}
    </figure>
  )
}

const C = { line: '#34446a', box: '#16213a', accent: '#38bdf8', ok: '#34d399', warn: '#fbbf24', bad: '#f87171', ink: '#e6ebf5', ink2: '#a9b4cc', ink3: '#7584a3', base: '#0b1120' }

function Box({ x, y, w, h, label, sub, active, onClick, num, dim }: {
  x: number; y: number; w: number; h: number; label: string; sub?: string; active?: boolean; onClick?: () => void; num?: string; dim?: boolean
}) {
  return (
    <g onClick={onClick} style={{ cursor: onClick ? 'pointer' : 'default', opacity: dim ? 0.45 : 1 }}
      role={onClick ? 'button' : undefined} tabIndex={onClick ? 0 : undefined}
      onKeyDown={(e) => { if (onClick && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onClick() } }} aria-label={num ? `Box ${num}` : label}>
      <rect x={x} y={y} width={w} height={h} rx={8} fill={active ? '#0c3550' : C.box} stroke={active ? C.accent : C.line} strokeWidth={active ? 2 : 1.2} />
      {num ? (
        <>
          <circle cx={x + w / 2} cy={y + h / 2} r={14} fill={C.base} stroke={C.accent} />
          <text x={x + w / 2} y={y + h / 2 + 5} textAnchor="middle" fill={C.accent} fontSize={14} fontWeight={700}>{num}</text>
        </>
      ) : (
        <>
          <text x={x + w / 2} y={y + h / 2 + (sub ? -2 : 4)} textAnchor="middle" fill={C.ink} fontSize={12} fontWeight={600}>{label}</text>
          {sub && <text x={x + w / 2} y={y + h / 2 + 13} textAnchor="middle" fill={C.ink3} fontSize={10}>{sub}</text>}
        </>
      )}
    </g>
  )
}

// ---- cluster architecture ----------------------------------------------------------

const archInfo: Record<string, string> = {
  apiserver: 'kube-apiserver — the front door. Every request from kubectl, controllers and kubelets goes through its REST API. It validates objects and stores them in etcd.',
  etcd: 'etcd — a consistent key-value store that holds the entire cluster state. Only the API server talks to it. Back it up!',
  scheduler: 'kube-scheduler — watches for Pods without a node and picks the best node based on free resources and constraints. It does not start containers.',
  controllers: 'kube-controller-manager — runs reconciliation loops (Deployment, ReplicaSet, Node, Endpoints controllers…) that make actual state match desired state.',
  kubelet: 'kubelet — the agent on every node. It sees Pods assigned to its node, asks the container runtime to start them and reports their status.',
  runtime: 'Container runtime — containerd or CRI-O. Pulls images and runs containers on behalf of the kubelet, through the CRI.',
  kubectl: 'kubectl — your client. It reads kubeconfig and sends HTTPS requests to the API server. It never talks to nodes directly.',
}

export function ClusterArchitecture({ numbered = false }: { numbered?: boolean }) {
  const [sel, setSel] = useState<string>(numbered ? '' : 'apiserver')
  const pick = (k: string) => (numbered ? undefined : () => setSel(k))
  const n = (k: string) => (numbered ? ({ apiserver: '1', etcd: '2', scheduler: '3', controllers: '4', kubelet: '5' } as Record<string, string>)[k] : undefined)
  return (
    <Frame title={numbered ? 'Cluster diagram — labels missing' : 'Cluster architecture — click a component'}
      footer={numbered ? 'Match each numbered box to a component in the question below.' : archInfo[sel]}>
      <svg viewBox="0 0 640 330" className="w-full" role="group" aria-label="Kubernetes cluster architecture">
        <rect x={10} y={10} width={620} height={130} rx={12} fill="none" stroke={C.accent} strokeDasharray="5 4" strokeOpacity={0.5} />
        <text x={24} y={30} fill={C.accent} fontSize={11} fontWeight={600}>CONTROL PLANE</text>
        <Box x={250} y={45} w={140} h={50} label="kube-apiserver" sub="REST API" num={n('apiserver')} active={sel === 'apiserver'} onClick={pick('apiserver')} />
        <Box x={450} y={45} w={150} h={50} label="etcd" sub="cluster state" num={n('etcd')} active={sel === 'etcd'} onClick={pick('etcd')} />
        <Box x={30} y={45} w={170} h={36} label="kube-scheduler" num={n('scheduler')} active={sel === 'scheduler'} onClick={pick('scheduler')} />
        <Box x={30} y={92} w={170} h={36} label="controller-manager" num={n('controllers')} active={sel === 'controllers'} onClick={pick('controllers')} />
        <line x1={390} y1={70} x2={450} y2={70} stroke={C.line} strokeWidth={2} />
        <line x1={200} y1={63} x2={250} y2={63} stroke={C.line} strokeWidth={2} />
        <line x1={200} y1={110} x2={250} y2={82} stroke={C.line} strokeWidth={2} />
        {[0, 1].map((i) => {
          const x = 30 + i * 310
          return (
            <g key={i}>
              <rect x={x} y={180} width={290} height={140} rx={12} fill="none" stroke={C.line} />
              <text x={x + 14} y={198} fill={C.ink3} fontSize={11} fontWeight={600}>WORKER-{i + 1}</text>
              <Box x={x + 14} y={208} w={120} h={40} label="kubelet" num={i === 0 ? n('kubelet') : numbered ? '5' : undefined} active={sel === 'kubelet'} onClick={pick('kubelet')} />
              <Box x={x + 150} y={208} w={126} h={40} label="containerd" sub="runtime" active={sel === 'runtime'} onClick={pick('runtime')} dim={numbered} />
              {[0, 1, 2].map((p) => (
                <g key={p}>
                  <rect x={x + 14 + p * 90} y={262} width={80} height={44} rx={8} fill="#0e2a22" stroke={C.ok} strokeOpacity={0.6} />
                  <text x={x + 54 + p * 90} y={288} textAnchor="middle" fill={C.ok} fontSize={11}>Pod</text>
                </g>
              ))}
              <line x1={x + 74} y1={208} x2={320} y2={95} stroke={C.line} strokeWidth={1.5} strokeDasharray="4 3" />
            </g>
          )
        })}
        {!numbered && (
          <g>
            <Box x={505} y={142} w={110} h={30} label="kubectl" active={sel === 'kubectl'} onClick={pick('kubectl')} />
            <line x1={505} y1={150} x2={390} y2={90} stroke={C.accent} strokeWidth={1.5} />
          </g>
        )}
      </svg>
    </Frame>
  )
}

// ---- apply flow --------------------------------------------------------------------

const flowSteps = [
  { who: 'kubectl', text: 'You run kubectl apply -f deployment.yaml. kubectl sends the Deployment to the API server over HTTPS.' },
  { who: 'apiserver', text: 'The API server authenticates you, validates the object and stores it in etcd. Nothing is running yet — only the desired state is recorded.' },
  { who: 'controllers', text: 'The Deployment controller sees a Deployment without a ReplicaSet and creates one. The ReplicaSet controller then creates the Pod objects.' },
  { who: 'scheduler', text: 'The scheduler sees Pods with no node assigned and binds each one to a worker with enough free CPU and memory.' },
  { who: 'kubelet', text: 'The kubelet on that worker sees a new Pod for its node, asks containerd to pull the image and start the container.' },
  { who: 'status', text: 'The kubelet reports the Pod as Running. kubectl get pods now shows it — and controllers keep watching in case anything changes.' },
]

export function ApplyFlow() {
  const [i, setI] = useState(0)
  const s = flowSteps[i]
  const at = (k: string) => s.who === k || (s.who === 'status' && (k === 'kubelet' || k === 'apiserver'))
  return (
    <Frame title={`From kubectl apply to a running Pod — step ${i + 1} of ${flowSteps.length}`}
      footer={
        <div className="flex flex-wrap items-center gap-3">
          <p className="min-w-[200px] flex-1">{s.text}</p>
          <div className="flex gap-2">
            <button className="rounded border border-line px-2 py-1 text-xs disabled:opacity-40" disabled={i === 0} onClick={() => setI(i - 1)}>← Back</button>
            <button className="rounded bg-accent px-2 py-1 text-xs font-semibold text-accent-ink disabled:opacity-40" disabled={i === flowSteps.length - 1} onClick={() => setI(i + 1)}>Next →</button>
          </div>
        </div>
      }>
      <svg viewBox="0 0 640 200" className="w-full" aria-hidden>
        <Box x={10} y={80} w={100} h={40} label="kubectl" active={at('kubectl')} />
        <Box x={160} y={80} w={130} h={40} label="API server" active={at('apiserver')} />
        <Box x={160} y={150} w={130} h={36} label="etcd" active={i === 1} />
        <Box x={340} y={20} w={130} h={40} label="controllers" active={at('controllers')} />
        <Box x={340} y={140} w={130} h={40} label="scheduler" active={at('scheduler')} />
        <Box x={510} y={80} w={120} h={40} label="kubelet" sub="worker-1" active={at('kubelet')} />
        {[[110, 100, 160, 100], [225, 120, 225, 150], [290, 90, 340, 45], [290, 110, 340, 160], [470, 160, 510, 110], [470, 40, 510, 90]].map(([a, b, c, d], k) => (
          <line key={k} x1={a} y1={b} x2={c} y2={d} stroke={C.line} strokeWidth={1.5} />
        ))}
        {i >= 4 && <g><rect x={530} y={135} width={80} height={36} rx={8} fill={i === 5 ? '#0e2a22' : C.box} stroke={i === 5 ? C.ok : C.warn} /><text x={570} y={158} textAnchor="middle" fontSize={11} fill={i === 5 ? C.ok : C.warn}>{i === 5 ? 'Running' : 'Creating'}</text></g>}
      </svg>
    </Frame>
  )
}

// ---- service traffic ---------------------------------------------------------------

export function ServiceTraffic() {
  const [labels, setLabels] = useState(['web', 'web', 'web'])
  const [hit, setHit] = useState<number | null>(null)
  const [msg, setMsg] = useState('Click "Send request" to route traffic through the Service. Click a Pod to change its label.')
  const matching = labels.map((l, i) => (l === 'web' ? i : -1)).filter((i) => i >= 0)
  const send = () => {
    if (!matching.length) { setHit(null); setMsg('No Pod matches the selector app=web — the Service has no endpoints, so the request fails (connection refused).'); return }
    const t = matching[Math.floor(Math.random() * matching.length)]
    setHit(t); setMsg(`The Service picked pod-${t + 1} (one of ${matching.length} endpoint${matching.length > 1 ? 's' : ''}). Send again — the target can change.`)
  }
  return (
    <Frame title="Service → Pods: selectors decide where traffic goes"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">{msg}</p><button onClick={send} className="rounded bg-accent px-3 py-1 text-xs font-semibold text-accent-ink">Send request</button></div>}>
      <svg viewBox="0 0 640 230" className="w-full" role="group" aria-label="Service traffic">
        <Box x={10} y={95} w={90} h={40} label="client" />
        <rect x={150} y={80} width={150} height={70} rx={10} fill="#0c3550" stroke={C.accent} strokeWidth={1.5} />
        <text x={225} y={105} textAnchor="middle" fill={C.ink} fontSize={12} fontWeight={600}>Service web</text>
        <text x={225} y={122} textAnchor="middle" fill={C.ink3} fontSize={10}>10.96.0.12:80</text>
        <text x={225} y={138} textAnchor="middle" fill={C.accent} fontSize={10}>selector: app=web</text>
        <line x1={100} y1={115} x2={150} y2={115} stroke={hit !== null ? C.accent : C.line} strokeWidth={2} />
        {labels.map((l, i) => {
          const y = 15 + i * 72
          const match = l === 'web'
          return (
            <g key={i} onClick={() => { const n = [...labels]; n[i] = l === 'web' ? 'webapp' : 'web'; setLabels(n); setHit(null) }} style={{ cursor: 'pointer' }}
              role="button" tabIndex={0} aria-label={`pod-${i + 1}, label app=${l}. Activate to toggle label.`}
              onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); const n = [...labels]; n[i] = l === 'web' ? 'webapp' : 'web'; setLabels(n) } }}>
              <line x1={300} y1={115} x2={420} y2={y + 30} stroke={hit === i ? C.accent : match ? C.line : 'transparent'} strokeWidth={hit === i ? 3 : 1.5} strokeDasharray={match ? undefined : '3 3'} />
              <rect x={420} y={y} width={200} height={60} rx={10} fill={match ? '#0e2a22' : C.box} stroke={hit === i ? C.accent : match ? C.ok : C.line} strokeWidth={hit === i ? 2.5 : 1.2} />
              <text x={440} y={y + 24} fill={C.ink} fontSize={12} fontWeight={600}>pod-{i + 1}</text>
              <text x={440} y={y + 42} fill={match ? C.ok : C.bad} fontSize={11} fontFamily="monospace">app={l}</text>
              <text x={605} y={y + 24} textAnchor="end" fill={C.ink3} fontSize={10}>10.244.{i + 1}.{7 + i}</text>
            </g>
          )
        })}
      </svg>
      <p className="mt-2 text-xs text-ink-3">Endpoints: {matching.length ? matching.map((i) => `pod-${i + 1}`).join(', ') : '<none>'}</p>
    </Frame>
  )
}

// ---- deployment rollout ------------------------------------------------------------

export function DeploymentRollout() {
  const [step, setStep] = useState(0)
  const [play, setPlay] = useState(false)
  const total = 3
  const stages = [[3, 0, 0], [3, 1, 0], [2, 1, 1], [2, 2, 0], [1, 2, 1], [1, 3, 0], [0, 3, 0]] // old ready, new ready, new starting
  useEffect(() => {
    if (!play) return
    if (step >= stages.length - 1) { setPlay(false); return }
    const t = setTimeout(() => setStep((s) => s + 1), 900)
    return () => clearTimeout(t)
  }, [play, step, stages.length])
  const [oldN, newN, starting] = stages[step]
  const text = step === 0 ? 'Revision 1 runs 3 Pods of nginx:1.26. You change the image to nginx:1.27.'
    : step === stages.length - 1 ? 'Done: the new ReplicaSet runs 3 Pods, the old one is scaled to 0 but kept for rollback.'
      : 'The new ReplicaSet starts a Pod; once it is Ready, the old ReplicaSet removes one. Some Pods always serve traffic.'
  const pod = (x: number, y: number, kind: 'old' | 'new' | 'starting', k: string) => (
    <g key={k}>
      <rect x={x} y={y} width={70} height={40} rx={8} fill={kind === 'old' ? C.box : kind === 'new' ? '#0e2a22' : '#2a220c'} stroke={kind === 'old' ? C.line : kind === 'new' ? C.ok : C.warn} />
      <text x={x + 35} y={y + 24} textAnchor="middle" fontSize={10} fill={kind === 'old' ? C.ink3 : kind === 'new' ? C.ok : C.warn}>{kind === 'old' ? '1.26' : kind === 'new' ? '1.27' : 'starting'}</text>
    </g>
  )
  return (
    <Frame title="Rolling update"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">{text}</p>
        <button className="rounded border border-line px-2 py-1 text-xs" onClick={() => { setStep(0); setPlay(false) }}>Reset</button>
        <button className="rounded bg-accent px-2 py-1 text-xs font-semibold text-accent-ink" onClick={() => { if (step >= stages.length - 1) setStep(0); setPlay(true) }}>{play ? 'Playing…' : 'Play rollout'}</button></div>}>
      <svg viewBox="0 0 640 170" className="w-full" aria-label={`Old pods ${oldN}, new pods ${newN}`}>
        <text x={10} y={20} fill={C.ink3} fontSize={11}>ReplicaSet web-6b9 (revision 1) — {oldN}/{total}</text>
        {Array.from({ length: oldN }, (_, i) => pod(10 + i * 85, 30, 'old', `o${i}`))}
        <text x={10} y={105} fill={C.ink3} fontSize={11}>ReplicaSet web-7d4 (revision 2) — {newN}/{total}</text>
        {Array.from({ length: newN }, (_, i) => pod(10 + i * 85, 115, 'new', `n${i}`))}
        {Array.from({ length: starting }, (_, i) => pod(10 + (newN + i) * 85, 115, 'starting', `s${i}`))}
        <text x={630} y={90} textAnchor="end" fill={C.accent} fontSize={12}>serving: {oldN + newN} Pods</text>
      </svg>
    </Frame>
  )
}

// ---- container vs VM ---------------------------------------------------------------

export function ContainerVsVm() {
  const stack = (x: number, title: string, layers: [string, string][]) => (
    <g>
      <text x={x + 130} y={18} textAnchor="middle" fill={C.ink} fontSize={13} fontWeight={600}>{title}</text>
      {layers.map(([l, color], i) => (
        <g key={i}>
          <rect x={x} y={30 + i * 38} width={260} height={32} rx={6} fill={C.box} stroke={color} />
          <text x={x + 130} y={51 + i * 38} textAnchor="middle" fill={C.ink} fontSize={11}>{l}</text>
        </g>
      ))}
    </g>
  )
  return (
    <Frame title="Virtual machines vs containers" footer="Each VM boots its own guest OS. Containers are isolated processes sharing the host kernel — lighter, faster to start, and denser.">
      <svg viewBox="0 0 640 230" className="w-full" aria-hidden>
        {stack(20, 'Virtual machines', [['App A  |  App B', C.ok], ['Guest OS  |  Guest OS', C.warn], ['Hypervisor', C.line], ['Host OS', C.line], ['Hardware', C.line]])}
        {stack(360, 'Containers', [['App A  |  App B  |  App C', C.ok], ['Container runtime', C.accent], ['Host OS kernel (shared)', C.line], ['Hardware', C.line]])}
      </svg>
    </Frame>
  )
}

// ---- image layers ------------------------------------------------------------------

export function ImageLayers() {
  const [n, setN] = useState(1)
  return (
    <Frame title="One image, many containers"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">Image layers are read-only and shared. Each container adds only a thin writable layer, which disappears with the container.</p>
        <button className="rounded border border-line px-2 py-1 text-xs disabled:opacity-40" disabled={n <= 1} onClick={() => setN(n - 1)}>Remove container</button>
        <button className="rounded bg-accent px-2 py-1 text-xs font-semibold text-accent-ink disabled:opacity-40" disabled={n >= 4} onClick={() => setN(n + 1)}>Start container</button></div>}>
      <svg viewBox="0 0 640 220" className="w-full" aria-label={`${n} containers sharing one image`}>
        {['Base OS files (debian-slim)', 'nginx binaries', 'config + html'].map((l, i) => (
          <g key={l}>
            <rect x={150} y={180 - i * 34} width={340} height={30} rx={6} fill={C.box} stroke={C.line} />
            <text x={320} y={200 - i * 34} textAnchor="middle" fill={C.ink2} fontSize={11}>{l}</text>
          </g>
        ))}
        <text x={500} y={150} fill={C.ink3} fontSize={10}>image nginx:1.27 (read-only)</text>
        {Array.from({ length: n }, (_, i) => {
          const w = 340 / n - 8
          return (
            <g key={i}>
              <rect x={150 + i * (w + 8) + 4} y={40} width={w} height={34} rx={6} fill="#0e2a22" stroke={C.ok} />
              <text x={150 + i * (w + 8) + 4 + w / 2} y={61} textAnchor="middle" fill={C.ok} fontSize={10}>container {i + 1} (rw)</text>
              <line x1={150 + i * (w + 8) + 4 + w / 2} y1={74} x2={150 + i * (w + 8) + 4 + w / 2} y2={112} stroke={C.ok} strokeDasharray="3 3" />
            </g>
          )
        })}
      </svg>
    </Frame>
  )
}

// ---- pod lifecycle -----------------------------------------------------------------

const phases = [
  { id: 'Pending', color: C.warn, text: 'Accepted by the cluster, but not running yet: waiting to be scheduled, or images are still being pulled (ContainerCreating).' },
  { id: 'Running', color: C.ok, text: 'Bound to a node and at least one container is running. Ready means it also passes its readiness checks and receives Service traffic.' },
  { id: 'Succeeded', color: C.accent, text: 'All containers exited with code 0 and will not restart — typical for one-off jobs.' },
  { id: 'Failed', color: C.bad, text: 'All containers have stopped and at least one failed. With restartPolicy Always you usually see CrashLoopBackOff instead.' },
  { id: 'CrashLoopBackOff', color: C.bad, text: 'Not a phase but a common status: the container keeps exiting, and the kubelet waits longer before each restart (10s, 20s, 40s… up to 5 min).' },
]

export function PodLifecycle() {
  const [sel, setSel] = useState(0)
  return (
    <Frame title="Pod lifecycle — click a state" footer={phases[sel].text}>
      <div className="flex flex-wrap items-center gap-2">
        {phases.map((p, i) => (
          <div key={p.id} className="flex items-center gap-2">
            <button onClick={() => setSel(i)} aria-pressed={sel === i}
              className="rounded-lg border px-3 py-2 text-sm font-medium transition"
              style={{ borderColor: p.color, color: p.color, background: sel === i ? `${p.color}22` : 'transparent' }}>
              {p.id}
            </button>
            {i < 2 && <span className="text-ink-3" aria-hidden>→</span>}
            {i === 2 && <span className="text-ink-3" aria-hidden>/</span>}
          </div>
        ))}
      </div>
    </Frame>
  )
}

// ---- config injection --------------------------------------------------------------

export function ConfigInjection() {
  const [mode, setMode] = useState<'env' | 'volume'>('env')
  return (
    <Frame title="Getting configuration into a container"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">{mode === 'env' ? 'As environment variables: read once at container start. Change the ConfigMap → restart Pods to pick it up.' : 'As files in a volume: each key becomes a file. Mounted files are refreshed in place after the ConfigMap changes.'}</p>
        <div className="flex rounded border border-line text-xs">
          {(['env', 'volume'] as const).map((m) => <button key={m} onClick={() => setMode(m)} aria-pressed={mode === m} className={`px-2 py-1 ${mode === m ? 'bg-accent text-accent-ink' : 'text-ink-2'}`}>{m === 'env' ? 'env vars' : 'volume'}</button>)}
        </div></div>}>
      <svg viewBox="0 0 640 200" className="w-full" aria-hidden>
        <Box x={10} y={20} w={190} h={60} label="ConfigMap app-config" sub="APP_MODE=production" />
        <Box x={10} y={115} w={190} h={60} label="Secret api-secrets" sub="API_KEY=•••••" />
        <rect x={330} y={20} width={300} height={160} rx={12} fill="none" stroke={C.ok} />
        <text x={345} y={42} fill={C.ok} fontSize={11} fontWeight={600}>Pod shop-api</text>
        <rect x={350} y={55} width={260} height={110} rx={8} fill={C.box} stroke={C.line} />
        {mode === 'env' ? (
          <>
            <text x={365} y={85} fill={C.ink} fontSize={12} fontFamily="monospace">$ env</text>
            <text x={365} y={108} fill={C.accent} fontSize={12} fontFamily="monospace">APP_MODE=production</text>
            <text x={365} y={128} fill={C.warn} fontSize={12} fontFamily="monospace">API_KEY=abc123</text>
          </>
        ) : (
          <>
            <text x={365} y={85} fill={C.ink} fontSize={12} fontFamily="monospace">$ ls /etc/config /etc/secrets</text>
            <text x={365} y={108} fill={C.accent} fontSize={12} fontFamily="monospace">/etc/config/APP_MODE</text>
            <text x={365} y={128} fill={C.warn} fontSize={12} fontFamily="monospace">/etc/secrets/API_KEY</text>
          </>
        )}
        <line x1={200} y1={50} x2={350} y2={105} stroke={C.accent} strokeWidth={1.5} />
        <line x1={200} y1={145} x2={350} y2={125} stroke={C.warn} strokeWidth={1.5} />
      </svg>
    </Frame>
  )
}

export function Widget({ id, numbered }: { id: string; numbered?: boolean }) {
  switch (id) {
    case 'cluster-architecture': return <ClusterArchitecture numbered={numbered} />
    case 'apply-flow': return <ApplyFlow />
    case 'service-traffic': return <ServiceTraffic />
    case 'deployment-rollout': return <DeploymentRollout />
    case 'container-vs-vm': return <ContainerVsVm />
    case 'image-layers': return <ImageLayers />
    case 'pod-lifecycle': return <PodLifecycle />
    case 'config-injection': return <ConfigInjection />
  }
  return <p className="text-sm text-ink-3">Unknown diagram “{id}”.</p>
}
