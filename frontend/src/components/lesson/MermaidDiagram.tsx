import { useEffect, useId, useState } from 'react'

let mermaidPromise: Promise<typeof import('mermaid').default> | null = null

function loadMermaid() {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid').then((m) => {
      m.default.initialize({
        startOnLoad: false,
        securityLevel: 'strict', // no HTML labels with scripts, no click handlers
        theme: 'dark',
        themeVariables: {
          background: '#111a2e', primaryColor: '#16213a', primaryBorderColor: '#38bdf8', primaryTextColor: '#e6ebf5',
          lineColor: '#7584a3', secondaryColor: '#0b1120', tertiaryColor: '#111a2e', fontFamily: 'Inter, system-ui, sans-serif',
        },
      })
      return m.default
    })
  }
  return mermaidPromise
}

export function MermaidDiagram({ source, title }: { source: string; title?: string }) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, '')
  const [svg, setSvg] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    loadMermaid()
      .then((m) => m.render(`mmd${id}`, source))
      .then((r) => alive && setSvg(r.svg))
      .catch((e) => alive && setErr(String(e?.message ?? e)))
    return () => { alive = false }
  }, [source, id])
  return (
    <figure className="my-4 rounded-xl border border-line bg-panel p-4">
      {err ? (
        <pre className="overflow-x-auto text-xs text-ink-3">{source}</pre>
      ) : svg ? (
        // Output of mermaid in strict mode (sanitised by mermaid with DOMPurify).
        <div className="mermaid-box flex justify-center" role="img" aria-label={title ?? 'Diagram'} dangerouslySetInnerHTML={{ __html: svg }} />
      ) : (
        <div className="h-32 animate-pulse rounded bg-panel-2" />
      )}
      {title && <figcaption className="mt-2 text-center text-xs text-ink-3">{title}</figcaption>}
    </figure>
  )
}
