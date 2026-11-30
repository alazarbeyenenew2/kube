import { type ReactNode, useEffect, useState } from 'react'

// Interactive, animated teaching diagrams. Ids must match backend content.Widgets.

function useReducedMotion() {
  const q = '(prefers-reduced-motion: reduce)'
  const [r, setR] = useState(() => typeof window !== 'undefined' && !!window.matchMedia?.(q).matches)
  useEffect(() => {
    const m = window.matchMedia?.(q)
    if (!m) return
    const on = () => setR(m.matches)
    m.addEventListener?.('change', on)
    return () => m.removeEventListener?.('change', on)
  }, [])
  return r
}

/** Advances a step counter on a timer while `on` is true; stops at `max`. */
function useAutoplay(on: boolean, step: number, max: number, setStep: (n: number) => void, ms = 1800, loop = false) {
  useEffect(() => {
    if (!on) return
    const t = setTimeout(() => setStep(step >= max ? (loop ? 0 : step) : step + 1), ms)
    return () => clearTimeout(t)
  }, [on, step, max, setStep, ms, loop])
}

function Frame({ title, children, footer, live }: { title: string; children: ReactNode; footer?: ReactNode; live?: boolean }) {
  return (
    <figure className="kl-fade-up overflow-hidden rounded-xl border border-line bg-panel shadow-lg shadow-black/20">
      <figcaption className="flex items-center gap-2 border-b border-line px-4 py-2 text-xs font-semibold uppercase tracking-wide text-ink-3">
        {live && <span className="relative flex h-2 w-2"><span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-accent opacity-60" /><span className="relative inline-flex h-2 w-2 rounded-full bg-accent" /></span>}
        {title}
      </figcaption>
      <div className="bg-[radial-gradient(ellipse_at_top,rgba(56,189,248,0.06),transparent_60%)] p-4">{children}</div>
      {footer && <div className="border-t border-line bg-panel-2/40 px-4 py-3 text-sm text-ink-2" aria-live="polite">{footer}</div>}
    </figure>
  )
}

const C = { line: '#34446a', box: '#16213a', accent: '#38bdf8', ok: '#34d399', warn: '#fbbf24', bad: '#f87171', ink: '#e6ebf5', ink2: '#a9b4cc', ink3: '#7584a3', base: '#0b1120' }

/** A dot travelling along an SVG path. Re-keys to restart. */
function Packet({ d, color = C.accent, dur = 1.2, repeat = 'indefinite', begin = '0s', r = 4.5 }: {
  d: string; color?: string; dur?: number; repeat?: string; begin?: string; r?: number
}) {
  const reduced = useReducedMotion()
  if (reduced) return null
  // Before a delayed begin the circle would sit at (0,0); keep it hidden until then.
  const delayed = begin !== '0s'
  return (
    <g opacity={delayed ? 0 : 1}>
      {delayed && <set attributeName="opacity" to="1" begin={begin} fill="freeze" />}
      <circle r={r * 2.2} fill={color} opacity={0.18}>
        <animateMotion dur={`${dur}s`} repeatCount={repeat} begin={begin} path={d} fill="freeze" />
      </circle>
      <circle r={r} fill={color}>
        <animateMotion dur={`${dur}s`} repeatCount={repeat} begin={begin} path={d} fill="freeze" />
      </circle>
    </g>
  )
}

/** Animated connection. `active` makes the dashes flow. */
function Wire({ d, active, color = C.accent, width = 1.5 }: { d: string; active?: boolean; color?: string; width?: number }) {
  return (
    <>
      <path d={d} fill="none" stroke={C.line} strokeWidth={width} />
      {active && <path d={d} fill="none" stroke={color} strokeWidth={width + 0.5} className="kl-flow" strokeLinecap="round" />}
    </>
  )
}

function Box({ x, y, w, h, label, sub, active, onClick, num, dim }: {
  x: number; y: number; w: number; h: number; label: string; sub?: string; active?: boolean; onClick?: () => void; num?: string; dim?: boolean
}) {
  return (
    <g className="kl-box" onClick={onClick} style={{ cursor: onClick ? 'pointer' : 'default', opacity: dim ? 0.45 : 1, transition: 'opacity .3s' }}
      role={onClick ? 'button' : undefined} tabIndex={onClick ? 0 : undefined}
      onKeyDown={(e) => { if (onClick && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onClick() } }} aria-label={num ? `Box ${num}` : label}>
      {active && <rect x={x - 3} y={y - 3} width={w + 6} height={h + 6} rx={10} fill="none" stroke={C.accent} strokeWidth={2} className="kl-pulse" />}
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

function Btn({ children, primary, ...rest }: React.ButtonHTMLAttributes<HTMLButtonElement> & { primary?: boolean }) {
  return (
    <button {...rest}
      className={`rounded-md px-2.5 py-1 text-xs font-medium transition active:scale-95 disabled:opacity-40 ${primary ? 'bg-accent text-accent-ink hover:bg-accent-strong' : 'border border-line text-ink-2 hover:border-line-strong hover:text-ink'}`}>
      {children}
    </button>
  )
}

function Dots({ n, i, onPick }: { n: number; i: number; onPick: (k: number) => void }) {
  return (
    <div className="flex gap-1" role="tablist">
      {Array.from({ length: n }, (_, k) => (
        <button key={k} role="tab" aria-selected={k === i} aria-label={`Step ${k + 1}`} onClick={() => onPick(k)}
          className={`h-1.5 rounded-full transition-all duration-300 ${k === i ? 'w-5 bg-accent' : k < i ? 'w-1.5 bg-accent/50' : 'w-1.5 bg-line-strong'}`} />
      ))}
    </div>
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

// Paths that light up for each selected component.
const archWires: Record<string, string> = {
  etcd: 'M390 70 L450 70',
  scheduler: 'M200 63 L250 63',
  controllers: 'M200 110 L250 82',
  kubectl: 'M505 150 L390 90',
}

export function ClusterArchitecture({ numbered = false }: { numbered?: boolean }) {
  const [sel, setSel] = useState<string>(numbered ? '' : 'apiserver')
  const pick = (k: string) => (numbered ? undefined : () => setSel(k))
  const n = (k: string) => (numbered ? ({ apiserver: '1', etcd: '2', scheduler: '3', controllers: '4', kubelet: '5' } as Record<string, string>)[k] : undefined)
  const live = !numbered
  const nodeWire = (i: number) => `M${30 + i * 310 + 74} 208 L320 95`
  return (
    <Frame live={live} title={numbered ? 'Cluster diagram — labels missing' : 'Cluster architecture — click a component'}
      footer={numbered ? 'Match each numbered box to a component in the question below.' : <p key={sel} className="kl-fade">{archInfo[sel]}</p>}>
      <svg viewBox="0 0 640 330" className="w-full" role="group" aria-label="Kubernetes cluster architecture">
        <rect x={10} y={10} width={620} height={130} rx={12} fill="none" stroke={C.accent} strokeDasharray="5 4" strokeOpacity={0.5} className={live ? 'kl-flow-slow' : undefined} />
        <text x={24} y={30} fill={C.accent} fontSize={11} fontWeight={600}>CONTROL PLANE</text>
        {Object.entries(archWires).filter(([k]) => k !== 'kubectl').map(([k, d]) => (
          <Wire key={k} d={d} width={2} active={live && (sel === k || sel === 'apiserver')} />
        ))}
        {live && sel === 'etcd' && <Packet d="M390 70 L450 70" dur={0.8} />}
        {live && (sel === 'scheduler' || sel === 'controllers') && <Packet d={sel === 'scheduler' ? 'M250 63 L200 63' : 'M250 82 L200 110'} dur={0.9} />}
        <Box x={250} y={45} w={140} h={50} label="kube-apiserver" sub="REST API" num={n('apiserver')} active={sel === 'apiserver'} onClick={pick('apiserver')} />
        <Box x={450} y={45} w={150} h={50} label="etcd" sub="cluster state" num={n('etcd')} active={sel === 'etcd'} onClick={pick('etcd')} />
        <Box x={30} y={45} w={170} h={36} label="kube-scheduler" num={n('scheduler')} active={sel === 'scheduler'} onClick={pick('scheduler')} />
        <Box x={30} y={92} w={170} h={36} label="controller-manager" num={n('controllers')} active={sel === 'controllers'} onClick={pick('controllers')} />
        {[0, 1].map((i) => {
          const x = 30 + i * 310
          const nodeActive = live && (sel === 'kubelet' || sel === 'runtime' || sel === 'apiserver')
          return (
            <g key={i}>
              <rect x={x} y={180} width={290} height={140} rx={12} fill="none" stroke={C.line} />
              <text x={x + 14} y={198} fill={C.ink3} fontSize={11} fontWeight={600}>WORKER-{i + 1}</text>
              <path d={nodeWire(i)} fill="none" stroke={C.line} strokeWidth={1.5} strokeDasharray="4 3" />
              {nodeActive && <path d={nodeWire(i)} fill="none" stroke={C.accent} strokeWidth={1.5} className="kl-flow" />}
              {live && sel === 'kubelet' && <Packet d={`M${x + 74} 208 L320 95`} dur={1.4} begin={`${i * 0.7}s`} r={3.5} />}
              {live && sel === 'runtime' && <Packet d={`M${x + 134} 228 L${x + 150} 228`} dur={0.6} r={3} color={C.ok} />}
              <Box x={x + 14} y={208} w={120} h={40} label="kubelet" num={i === 0 ? n('kubelet') : numbered ? '5' : undefined} active={sel === 'kubelet'} onClick={pick('kubelet')} />
              <Box x={x + 150} y={208} w={126} h={40} label="containerd" sub="runtime" active={sel === 'runtime'} onClick={pick('runtime')} dim={numbered} />
              {[0, 1, 2].map((p) => (
                <g key={p} className="kl-pop" style={{ animationDelay: `${200 + (i * 3 + p) * 90}ms` }}>
                  <rect x={x + 14 + p * 90} y={262} width={80} height={44} rx={8} fill="#0e2a22" stroke={C.ok} strokeOpacity={0.6} />
                  <circle cx={x + 26 + p * 90} cy={274} r={3} fill={C.ok} className={live ? 'kl-glow' : undefined} style={{ animationDelay: `${p * 300}ms` }} />
                  <text x={x + 54 + p * 90} y={288} textAnchor="middle" fill={C.ok} fontSize={11}>Pod</text>
                </g>
              ))}
            </g>
          )
        })}
        {!numbered && (
          <g>
            <Wire d={archWires.kubectl} active={sel === 'kubectl' || sel === 'apiserver'} />
            {(sel === 'kubectl' || sel === 'apiserver') && <Packet d={archWires.kubectl} dur={1.1} />}
            <Box x={505} y={142} w={110} h={30} label="kubectl" active={sel === 'kubectl'} onClick={pick('kubectl')} />
          </g>
        )}
      </svg>
    </Frame>
  )
}

// ---- apply flow --------------------------------------------------------------------

const flowSteps = [
  { who: 'kubectl', text: 'You run kubectl apply -f deployment.yaml. kubectl sends the Deployment to the API server over HTTPS.', path: 'M110 100 L160 100' },
  { who: 'apiserver', text: 'The API server authenticates you, validates the object and stores it in etcd. Nothing is running yet — only the desired state is recorded.', path: 'M225 120 L225 150' },
  { who: 'controllers', text: 'The Deployment controller sees a Deployment without a ReplicaSet and creates one. The ReplicaSet controller then creates the Pod objects.', path: 'M290 90 L340 45' },
  { who: 'scheduler', text: 'The scheduler sees Pods with no node assigned and binds each one to a worker with enough free CPU and memory.', path: 'M290 110 L340 160' },
  { who: 'kubelet', text: 'The kubelet on that worker sees a new Pod for its node, asks containerd to pull the image and start the container.', path: 'M470 160 L510 110' },
  { who: 'status', text: 'The kubelet reports the Pod as Running. kubectl get pods now shows it — and controllers keep watching in case anything changes.', path: 'M510 90 L470 40' },
]
const flowEdges = ['M110 100 L160 100', 'M225 120 L225 150', 'M290 90 L340 45', 'M290 110 L340 160', 'M470 160 L510 110', 'M470 40 L510 90']

export function ApplyFlow() {
  const [i, setI] = useState(0)
  const [play, setPlay] = useState(false)
  useAutoplay(play, i, flowSteps.length - 1, (n) => { if (n === i) setPlay(false); else setI(n) }, 2600)
  const s = flowSteps[i]
  const at = (k: string) => s.who === k || (s.who === 'status' && (k === 'kubelet' || k === 'apiserver'))
  return (
    <Frame live={play} title={`From kubectl apply to a running Pod — step ${i + 1} of ${flowSteps.length}`}
      footer={
        <div className="flex flex-wrap items-center gap-3">
          <p key={i} className="kl-fade min-w-[200px] flex-1">{s.text}</p>
          <div className="flex items-center gap-2">
            <Dots n={flowSteps.length} i={i} onPick={(k) => { setPlay(false); setI(k) }} />
            <Btn disabled={i === 0} onClick={() => { setPlay(false); setI(i - 1) }}>← Back</Btn>
            <Btn onClick={() => { if (i === flowSteps.length - 1) setI(0); setPlay(!play) }}>{play ? '❚❚ Pause' : '▶ Play'}</Btn>
            <Btn primary disabled={i === flowSteps.length - 1} onClick={() => { setPlay(false); setI(i + 1) }}>Next →</Btn>
          </div>
        </div>
      }>
      <svg viewBox="0 0 640 200" className="w-full" aria-hidden>
        {flowEdges.map((d) => <Wire key={d} d={d} active={d === s.path} />)}
        <Packet key={`p${i}`} d={s.path} dur={0.9} repeat="indefinite" />
        <Box x={10} y={80} w={100} h={40} label="kubectl" active={at('kubectl')} />
        <Box x={160} y={80} w={130} h={40} label="API server" active={at('apiserver')} />
        <Box x={160} y={150} w={130} h={36} label="etcd" active={i === 1} />
        <Box x={340} y={20} w={130} h={40} label="controllers" active={at('controllers')} />
        <Box x={340} y={140} w={130} h={40} label="scheduler" active={at('scheduler')} />
        <Box x={510} y={80} w={120} h={40} label="kubelet" sub="worker-1" active={at('kubelet')} />
        {i >= 4 && (
          <g key={i} className="kl-pop">
            <rect x={530} y={135} width={80} height={36} rx={8} fill={i === 5 ? '#0e2a22' : C.box} stroke={i === 5 ? C.ok : C.warn} />
            <circle cx={544} cy={153} r={3.5} fill={i === 5 ? C.ok : C.warn} className="kl-glow" />
            <text x={576} y={158} textAnchor="middle" fontSize={11} fill={i === 5 ? C.ok : C.warn}>{i === 5 ? 'Running' : 'Creating'}</text>
          </g>
        )}
      </svg>
    </Frame>
  )
}

// ---- service traffic ---------------------------------------------------------------

export function ServiceTraffic() {
  const [labels, setLabels] = useState(['web', 'web', 'web'])
  const [hit, setHit] = useState<number | null>(null)
  const [shot, setShot] = useState(0)
  const [failed, setFailed] = useState(false)
  const [auto, setAuto] = useState(false)
  const [counts, setCounts] = useState([0, 0, 0])
  const [msg, setMsg] = useState('Click "Send request" to route traffic through the Service. Click a Pod to change its label.')
  const matching = labels.map((l, i) => (l === 'web' ? i : -1)).filter((i) => i >= 0)
  const send = () => {
    setShot((n) => n + 1)
    if (!matching.length) { setHit(null); setFailed(true); setMsg('No Pod matches the selector app=web — the Service has no endpoints, so the request fails (connection refused).'); return }
    setFailed(false)
    const t = matching[Math.floor(Math.random() * matching.length)]
    setCounts((c) => c.map((v, k) => (k === t ? v + 1 : v)))
    setHit(t); setMsg(`The Service picked pod-${t + 1} (one of ${matching.length} endpoint${matching.length > 1 ? 's' : ''}). Send again — the target can change.`)
  }
  useEffect(() => {
    if (!auto) return
    const t = setInterval(send, 1300)
    return () => clearInterval(t)
  })
  const podY = (i: number) => 15 + i * 72
  const toggle = (i: number) => { const n = [...labels]; n[i] = labels[i] === 'web' ? 'webapp' : 'web'; setLabels(n); setHit(null) }
  return (
    <Frame live={auto} title="Service → Pods: selectors decide where traffic goes"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">{msg}</p>
        <Btn onClick={() => setAuto(!auto)}>{auto ? '❚❚ Stop load' : '▶ Generate load'}</Btn>
        <Btn primary onClick={send}>Send request</Btn></div>}>
      <svg viewBox="0 0 640 230" className="w-full" role="group" aria-label="Service traffic">
        <Box x={10} y={95} w={90} h={40} label="client" />
        <Wire d="M100 115 L150 115" active={hit !== null} />
        {labels.map((l, i) => {
          const y = podY(i)
          const match = l === 'web'
          const d = `M300 115 L420 ${y + 30}`
          return (
            <g key={i}>
              <path d={d} fill="none" stroke={match ? C.line : C.line} strokeOpacity={match ? 1 : 0.35} strokeWidth={1.5} strokeDasharray={match ? undefined : '3 3'} style={{ transition: 'stroke-opacity .3s' }} />
              {hit === i && <path d={d} fill="none" stroke={C.accent} strokeWidth={2.5} className="kl-flow" />}
            </g>
          )
        })}
        {shot > 0 && (
          <g key={shot}>
            <Packet d="M100 115 L150 115" dur={0.35} repeat="1" />
            {hit !== null && <Packet d={`M300 115 L420 ${podY(hit) + 30}`} dur={0.45} repeat="1" begin="0.35s" />}
            {failed && (
              <g className="kl-pop" style={{ animationDelay: '350ms' }}>
                <circle cx={325} cy={115} r={11} fill="#2a0f12" stroke={C.bad} />
                <text x={325} y={119} textAnchor="middle" fill={C.bad} fontSize={13} fontWeight={700}>✕</text>
              </g>
            )}
          </g>
        )}
        <rect x={150} y={80} width={150} height={70} rx={10} fill="#0c3550" stroke={C.accent} strokeWidth={1.5} />
        <text x={225} y={105} textAnchor="middle" fill={C.ink} fontSize={12} fontWeight={600}>Service web</text>
        <text x={225} y={122} textAnchor="middle" fill={C.ink3} fontSize={10}>10.96.0.12:80</text>
        <text x={225} y={138} textAnchor="middle" fill={C.accent} fontSize={10}>selector: app=web</text>
        {labels.map((l, i) => {
          const y = podY(i)
          const match = l === 'web'
          return (
            <g key={i} onClick={() => toggle(i)} style={{ cursor: 'pointer' }}
              role="button" tabIndex={0} aria-label={`pod-${i + 1}, label app=${l}. Activate to toggle label.`}
              onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(i) } }}>
              {hit === i && <rect key={`h${shot}`} x={418} y={y - 2} width={204} height={64} rx={12} fill="none" stroke={C.accent} strokeWidth={2} className="kl-pulse" style={{ animationIterationCount: 1, animationDelay: '.75s' }} />}
              <rect x={420} y={y} width={200} height={60} rx={10} fill={match ? '#0e2a22' : C.box} stroke={hit === i ? C.accent : match ? C.ok : C.line} strokeWidth={hit === i ? 2.5 : 1.2} style={{ transition: 'all .3s' }} />
              <text x={440} y={y + 24} fill={C.ink} fontSize={12} fontWeight={600}>pod-{i + 1}</text>
              <text x={440} y={y + 42} fill={match ? C.ok : C.bad} fontSize={11} fontFamily="monospace">app={l}</text>
              <text x={605} y={y + 24} textAnchor="end" fill={C.ink3} fontSize={10}>10.244.{i + 1}.{7 + i}</text>
              <text x={605} y={y + 44} textAnchor="end" fill={counts[i] ? C.accent : C.ink3} fontSize={10}>{counts[i]} req</text>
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
  const stages = [[3, 0, 0], [3, 0, 1], [3, 1, 0], [2, 1, 1], [2, 2, 0], [1, 2, 1], [1, 3, 0], [0, 3, 0]] // old ready, new ready, new starting
  const last = stages.length - 1
  useAutoplay(play, step, last, (n) => { if (n === step) setPlay(false); else setStep(n) }, 1100)
  const [oldN, newN, starting] = stages[step]
  const text = step === 0 ? 'Revision 1 runs 3 Pods of nginx:1.26. You change the image to nginx:1.27.'
    : step === last ? 'Done: the new ReplicaSet runs 3 Pods, the old one is scaled to 0 but kept for rollback.'
      : starting ? 'maxSurge: the new ReplicaSet starts an extra Pod. It receives no traffic until its readiness probe passes.'
        : 'The new Pod is Ready — so the old ReplicaSet removes one of its Pods. Some Pods always serve traffic.'
  const pod = (x: number, y: number, kind: 'old' | 'new' | 'starting', k: string) => (
    <g key={k} className="kl-pop">
      <rect x={x} y={y} width={70} height={40} rx={8} fill={kind === 'old' ? C.box : kind === 'new' ? '#0e2a22' : '#2a220c'} stroke={kind === 'old' ? C.line : kind === 'new' ? C.ok : C.warn}
        strokeDasharray={kind === 'starting' ? '4 3' : undefined} className={kind === 'starting' ? 'kl-flow-slow' : undefined} />
      <circle cx={x + 10} cy={y + 10} r={2.5} fill={kind === 'old' ? C.ink3 : kind === 'new' ? C.ok : C.warn} className={kind !== 'old' ? 'kl-glow' : undefined} />
      <text x={x + 35} y={y + 24} textAnchor="middle" fontSize={10} fill={kind === 'old' ? C.ink3 : kind === 'new' ? C.ok : C.warn}>{kind === 'old' ? '1.26' : kind === 'new' ? '1.27' : 'starting…'}</text>
    </g>
  )
  const pct = (step / last) * 100
  return (
    <Frame live={play} title="Rolling update"
      footer={<div className="flex flex-wrap items-center gap-3"><p key={step} className="kl-fade flex-1">{text}</p>
        <Btn onClick={() => { setStep(0); setPlay(false) }}>Reset</Btn>
        <Btn onClick={() => { setPlay(false); setStep(Math.min(last, step + 1)) }} disabled={step === last}>Step</Btn>
        <Btn primary onClick={() => { if (step >= last) setStep(0); setPlay(!play) }}>{play ? '❚❚ Pause' : '▶ Play rollout'}</Btn></div>}>
      <svg viewBox="0 0 640 180" className="w-full" aria-label={`Old pods ${oldN}, new pods ${newN}`}>
        <text x={10} y={20} fill={C.ink3} fontSize={11}>ReplicaSet web-6b9 (revision 1) — {oldN}/{total}</text>
        {Array.from({ length: oldN }, (_, i) => pod(10 + i * 85, 30, 'old', `o${i}`))}
        <text x={10} y={105} fill={C.ink3} fontSize={11}>ReplicaSet web-7d4 (revision 2) — {newN}/{total}</text>
        {Array.from({ length: newN }, (_, i) => pod(10 + i * 85, 115, 'new', `n${i}`))}
        {Array.from({ length: starting }, (_, i) => pod(10 + (newN + i) * 85, 115, 'starting', `s${newN + i}`))}
        <g>
          <rect x={430} y={70} width={200} height={40} rx={10} fill="#0c3550" stroke={C.accent} />
          <text x={530} y={88} textAnchor="middle" fill={C.ink} fontSize={11} fontWeight={600}>Service web</text>
          <text x={530} y={102} textAnchor="middle" fill={C.accent} fontSize={10}>serving: {oldN + newN} Pods</text>
        </g>
        <rect x={10} y={168} width={620} height={4} rx={2} fill={C.line} />
        <rect x={10} y={168} width={6.2 * pct} height={4} rx={2} fill={step === last ? C.ok : C.accent} style={{ transition: 'width .6s ease, fill .3s' }} />
      </svg>
    </Frame>
  )
}

// ---- container vs VM ---------------------------------------------------------------

export function ContainerVsVm() {
  const [run, setRun] = useState(0)
  const stack = (x: number, title: string, layers: [string, string][], boot: number) => (
    <g>
      <text x={x + 130} y={18} textAnchor="middle" fill={C.ink} fontSize={13} fontWeight={600}>{title}</text>
      {layers.map(([l, color], i) => {
        const idx = layers.length - 1 - i // build bottom-up
        return (
          <g key={`${run}-${i}`} className="kl-fade-up" style={{ animationDelay: `${idx * boot}ms` }}>
            <rect x={x} y={30 + i * 38} width={260} height={32} rx={6} fill={C.box} stroke={color} />
            <text x={x + 130} y={51 + i * 38} textAnchor="middle" fill={C.ink} fontSize={11}>{l}</text>
          </g>
        )
      })}
    </g>
  )
  return (
    <Frame title="Virtual machines vs containers"
      footer={<div className="flex flex-wrap items-center gap-3"><p className="flex-1">Each VM boots its own guest OS. Containers are isolated processes sharing the host kernel — lighter, faster to start, and denser.</p>
        <Btn primary onClick={() => setRun(run + 1)}>▶ Race the boot</Btn></div>}>
      <svg viewBox="0 0 640 230" className="w-full" aria-hidden>
        {stack(20, 'Virtual machines', [['App A  |  App B', C.ok], ['Guest OS  |  Guest OS', C.warn], ['Hypervisor', C.line], ['Host OS', C.line], ['Hardware', C.line]], 520)}
        {stack(360, 'Containers', [['App A  |  App B  |  App C', C.ok], ['Container runtime', C.accent], ['Host OS kernel (shared)', C.line], ['Hardware', C.line]], 160)}
        {run > 0 && (
          <g key={run}>
            <text x={150} y={225} textAnchor="middle" fontSize={10} fill={C.warn} className="kl-fade" style={{ animationDelay: '2.6s' }}>booted in ~minutes</text>
            <text x={490} y={225} textAnchor="middle" fontSize={10} fill={C.ok} className="kl-fade" style={{ animationDelay: '.65s' }}>started in ~milliseconds ✓</text>
          </g>
        )}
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
        <Btn disabled={n <= 1} onClick={() => setN(n - 1)}>Remove container</Btn>
        <Btn primary disabled={n >= 4} onClick={() => setN(n + 1)}>Start container</Btn></div>}>
      <svg viewBox="0 0 640 220" className="w-full" aria-label={`${n} containers sharing one image`}>
        {['Base OS files (debian-slim)', 'nginx binaries', 'config + html'].map((l, i) => (
          <g key={l} className="kl-fade-up" style={{ animationDelay: `${i * 120}ms` }}>
            <rect x={150} y={180 - i * 34} width={340} height={30} rx={6} fill={C.box} stroke={C.line} />
            <text x={320} y={200 - i * 34} textAnchor="middle" fill={C.ink2} fontSize={11}>{l}</text>
          </g>
        ))}
        <text x={500} y={150} fill={C.ink3} fontSize={10}>image nginx:1.27 (read-only)</text>
        {Array.from({ length: n }, (_, i) => {
          const w = 340 / n - 8
          const cx = 150 + i * (w + 8) + 4 + w / 2
          return (
            <g key={`${n}-${i}`}>
              <line x1={cx} y1={74} x2={cx} y2={112} stroke={C.ok} strokeWidth={1.5} className="kl-flow-slow" />
              <g className="kl-pop">
                <rect x={150 + i * (w + 8) + 4} y={40} width={w} height={34} rx={6} fill="#0e2a22" stroke={C.ok} />
                <text x={cx} y={61} textAnchor="middle" fill={C.ok} fontSize={10}>container {i + 1} (rw)</text>
              </g>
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
  const [play, setPlay] = useState(false)
  useAutoplay(play, sel, phases.length - 1, setSel, 2400, true)
  return (
    <Frame live={play} title="Pod lifecycle — click a state"
      footer={<div className="flex flex-wrap items-center gap-3"><p key={sel} className="kl-fade flex-1">{phases[sel].text}</p>
        <Btn onClick={() => setPlay(!play)}>{play ? '❚❚ Pause' : '▶ Tour states'}</Btn></div>}>
      <div className="flex flex-wrap items-center gap-2">
        {phases.map((p, i) => (
          <div key={p.id} className="kl-fade-up flex items-center gap-2" style={{ animationDelay: `${i * 80}ms` }}>
            <button onClick={() => { setPlay(false); setSel(i) }} aria-pressed={sel === i}
              className={`relative rounded-lg border px-3 py-2 text-sm font-medium transition duration-300 ${sel === i ? 'scale-105' : 'opacity-70 hover:opacity-100'}`}
              style={{ borderColor: p.color, color: p.color, background: sel === i ? `${p.color}22` : 'transparent', boxShadow: sel === i ? `0 0 18px ${p.color}44` : 'none' }}>
              {sel === i && <span className="absolute -right-1 -top-1 flex h-2.5 w-2.5"><span className="absolute inline-flex h-full w-full animate-ping rounded-full opacity-70" style={{ background: p.color }} /><span className="relative inline-flex h-2.5 w-2.5 rounded-full" style={{ background: p.color }} /></span>}
              {p.id}
            </button>
            {i < 2 && <span className={`transition-colors ${sel > i ? 'text-accent' : 'text-ink-3'}`} aria-hidden>→</span>}
            {i === 2 && <span className="text-ink-3" aria-hidden>/</span>}
          </div>
        ))}
      </div>
      {sel === 4 && (
        <div className="kl-fade mt-4 flex items-end gap-2" aria-hidden>
          {[10, 20, 40, 80, 160, 300].map((s, k) => (
            <div key={s} className="flex flex-col items-center gap-1">
              <div className="kl-fade-up w-8 rounded-t bg-bad/40" style={{ height: `${Math.max(6, (s / 300) * 70)}px`, animationDelay: `${k * 120}ms` }} />
              <span className="font-mono text-[10px] text-ink-3">{s >= 60 ? `${s / 60}m` : `${s}s`}</span>
            </div>
          ))}
          <span className="ml-2 pb-4 text-xs text-ink-3">back-off between restarts</span>
        </div>
      )}
    </Frame>
  )
}

// ---- config injection --------------------------------------------------------------

export function ConfigInjection() {
  const [mode, setMode] = useState<'env' | 'volume'>('env')
  return (
    <Frame live title="Getting configuration into a container"
      footer={<div className="flex flex-wrap items-center gap-3"><p key={mode} className="kl-fade flex-1">{mode === 'env' ? 'As environment variables: read once at container start. Change the ConfigMap → restart Pods to pick it up.' : 'As files in a volume: each key becomes a file. Mounted files are refreshed in place after the ConfigMap changes.'}</p>
        <div className="flex overflow-hidden rounded-md border border-line text-xs">
          {(['env', 'volume'] as const).map((m) => <button key={m} onClick={() => setMode(m)} aria-pressed={mode === m} className={`px-2.5 py-1 transition ${mode === m ? 'bg-accent text-accent-ink' : 'text-ink-2 hover:text-ink'}`}>{m === 'env' ? 'env vars' : 'volume'}</button>)}
        </div></div>}>
      <svg viewBox="0 0 640 200" className="w-full" aria-hidden>
        <Wire d="M200 50 L350 105" active />
        <Wire d="M200 145 L350 125" active color={C.warn} />
        <Packet d="M200 50 L350 105" dur={1.4} />
        <Packet d="M200 145 L350 125" dur={1.4} begin="0.7s" color={C.warn} />
        <Box x={10} y={20} w={190} h={60} label="ConfigMap app-config" sub="APP_MODE=production" />
        <Box x={10} y={115} w={190} h={60} label="Secret api-secrets" sub="API_KEY=•••••" />
        <rect x={330} y={20} width={300} height={160} rx={12} fill="none" stroke={C.ok} />
        <text x={345} y={42} fill={C.ok} fontSize={11} fontWeight={600}>Pod shop-api</text>
        <rect x={350} y={55} width={260} height={110} rx={8} fill="#070c18" stroke={C.line} />
        <g key={mode}>
          {(mode === 'env'
            ? [['$ env', C.ink], ['APP_MODE=production', C.accent], ['API_KEY=abc123', C.warn]]
            : [['$ ls /etc/config /etc/secrets', C.ink], ['/etc/config/APP_MODE', C.accent], ['/etc/secrets/API_KEY', C.warn]]
          ).map(([t, c], k) => (
            <text key={k} x={365} y={85 + k * 21.5} fill={c} fontSize={12} fontFamily="monospace" className="kl-fade" style={{ animationDelay: `${k * 260}ms` }}>{t}</text>
          ))}
        </g>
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
