import { Link } from 'react-router-dom'
import { Logo, SimBadge } from '../components/ui/ui'
import { useInView, useTypedLines } from '../components/ui/motion'

const path = [
  ['Container foundations', 'Images, runtimes and why orchestration exists'],
  ['Kubernetes fundamentals', 'Clusters, the control plane and kubectl'],
  ['Pods', 'Create, inspect and troubleshoot the smallest unit'],
  ['Deployments', 'Replicas, self-healing, rolling updates and rollbacks'],
  ['Services & networking', 'Stable names, selectors, DNS and port debugging'],
  ['Configuration & Secrets', 'ConfigMaps, Secrets and config troubleshooting'],
  ['Storage & StatefulSets', 'Volumes, PersistentVolumeClaims, StorageClasses and stateful workloads'],
  ['Namespaces & resources', 'Namespaces, requests and limits, quotas and OOM troubleshooting'],
  ['…and on to production', 'Health checks, Ingress, RBAC, Helm, observability and a capstone'],
]

const demo = [
  ['$ kubectl create deployment web --image=nginx --replicas=3', ''],
  ['deployment.apps/web created', 'out'],
  ['$ kubectl get pods', ''],
  ['NAME                   READY   STATUS    RESTARTS   AGE', 'out'],
  ['web-7d4b9c6f5-2kx8q    1/1     Running   0          4s', 'ok'],
  ['web-7d4b9c6f5-9plmz    1/1     Running   0          4s', 'ok'],
  ['web-7d4b9c6f5-tq7wd    1/1     Running   0          4s', 'ok'],
]

export function LandingPage() {
  return (
    <div className="min-h-full">
      <header className="mx-auto flex max-w-6xl items-center justify-between px-5 py-5">
        <Logo />
        <nav className="flex items-center gap-2">
          <Link to="/login" className="rounded-lg px-3 py-2 text-sm text-ink-2 hover:text-ink">Sign in</Link>
          <Link to="/register" className="rounded-lg bg-accent px-3.5 py-2 text-sm font-semibold text-accent-ink hover:bg-accent-strong">Start learning</Link>
        </nav>
      </header>
      <section className="mx-auto grid max-w-6xl items-center gap-10 px-5 py-12 lg:grid-cols-2 lg:py-20">
        <div>
          <SimBadge />
          <h1 className="mt-4 text-4xl font-bold leading-tight tracking-tight sm:text-5xl">Learn Kubernetes by <span className="text-accent">doing</span>, not watching.</h1>
          <p className="mt-4 max-w-xl text-lg text-ink-2">
            Short lessons, interactive diagrams and a real terminal connected to a safe simulated cluster. Every challenge is checked against
            the cluster's actual state — so you know you can do it, not just that you read about it.
          </p>
          <div className="mt-7 flex flex-wrap gap-3">
            <Link to="/register" className="rounded-lg bg-accent px-5 py-2.5 font-semibold text-accent-ink hover:bg-accent-strong">Create a free account</Link>
            <Link to="/login" className="rounded-lg border border-line px-5 py-2.5 text-ink hover:border-line-strong">I already have one</Link>
          </div>
          <p className="mt-4 text-sm text-ink-3">Beginner → Advanced · about 14 hours · for developers and sysadmins who know basic Linux and Docker.</p>
        </div>
        <DemoTerminal />
      </section>
      <section className="mx-auto max-w-6xl px-5 pb-16">
        <h2 className="text-xl font-semibold">How it works</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-3">
          {[['Read a short lesson', 'Plain-language explanations with diagrams you can click through.'],
            ['Practise in the terminal', 'Guided exercises in a simulated cluster. Break things freely — reset any time.'],
            ['Pass the challenge', 'Structured checks validate your cluster, with progressive hints if you get stuck.']].map(([t, d], i) => (
            <div key={t} className="rounded-xl border border-line bg-panel p-5">
              <span className="font-mono text-sm text-accent">0{i + 1}</span>
              <h3 className="mt-1 font-semibold">{t}</h3>
              <p className="mt-1 text-sm text-ink-2">{d}</p>
            </div>
          ))}
        </div>
        <h2 className="mt-12 text-xl font-semibold">The learning path</h2>
        <ol className="mt-4 grid gap-2 sm:grid-cols-2">
          {path.map(([t, d], i) => (
            <li key={t} className="flex gap-3 rounded-xl border border-line bg-panel/60 p-4">
              <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full border border-line font-mono text-xs text-ink-3">{i < path.length - 1 ? i : '+'}</span>
              <div><p className="font-medium">{t}</p><p className="text-sm text-ink-3">{d}</p></div>
            </li>
          ))}
        </ol>
      </section>
      <footer className="border-t border-line py-6 text-center text-xs text-ink-3">KubeLab · The terminal talks to a simulated cluster — nothing you type runs on a real machine.</footer>
    </div>
  )
}

const demoLines = demo.map(([l, k]) => ({
  text: l.startsWith('$ ') ? l.slice(2) : l,
  typed: l.startsWith('$ '),
  className: k === 'ok' ? 'text-ok' : k === 'out' ? 'text-ink-2' : 'text-ink',
}))

function DemoTerminal() {
  const [ref, seen] = useInView<HTMLDivElement>()
  const { shown, done, replay } = useTypedLines(demoLines, seen)
  return (
    <div ref={ref} className="kl-fade-up overflow-hidden rounded-xl border border-line bg-[#060a14] shadow-2xl shadow-accent/10" aria-label="Example terminal session">
      <div className="flex items-center gap-1.5 border-b border-line px-3 py-2">
        <span className="h-2.5 w-2.5 rounded-full bg-bad/70" /><span className="h-2.5 w-2.5 rounded-full bg-warn/70" /><span className="h-2.5 w-2.5 rounded-full bg-ok/70" />
        <span className="ml-2 font-mono text-[11px] text-ink-3">learner@kubelab</span>
        {done && <button onClick={replay} className="kl-fade ml-auto rounded px-1.5 text-[11px] text-ink-3 hover:text-ink">↻ Replay</button>}
      </div>
      <pre className="sr-only">{demo.map(([l]) => l).join('\n')}</pre>
      <pre aria-hidden className="min-h-[190px] overflow-x-auto p-4 font-mono text-[12.5px] leading-relaxed">
        {shown.map((l, i) => (
          <div key={i} className={`${l.className} ${!l.typed ? 'kl-fade' : ''}`}>
            {l.typed && <span className="text-accent">$ </span>}
            <span className={l.caret && !done ? 'kl-caret' : ''}>{l.partial}</span>
          </div>
        ))}
        {done && <div className="text-ink"><span className="text-accent">$ </span><span className="kl-caret" /></div>}
      </pre>
    </div>
  )
}
