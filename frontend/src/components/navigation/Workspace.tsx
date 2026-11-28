import { type ReactNode, useEffect, useRef, useState } from 'react'

const KEY = 'kubelab.labHeight'

function useMedia(q: string) {
  const [m, setM] = useState(() => typeof window !== 'undefined' && window.matchMedia?.(q).matches)
  useEffect(() => {
    const mq = window.matchMedia?.(q)
    if (!mq) return
    const f = () => setM(mq.matches)
    mq.addEventListener('change', f)
    return () => mq.removeEventListener('change', f)
  }, [q])
  return m
}

/**
 * Three-area learning layout: outline | content | cluster explorer, with the
 * lab (terminal) docked at the bottom. Below 1024px the areas become tabs so
 * nothing is squeezed into an unusable column.
 */
export function Workspace({ outline, content, explorer, lab, contentLabel = 'Lesson' }: {
  outline: ReactNode; content: ReactNode; explorer?: ReactNode; lab?: ReactNode; contentLabel?: string
}) {
  const wide = useMedia('(min-width: 1024px)')
  type TabId = 'content' | 'lab' | 'cluster' | 'outline'
  const [tab, setTab] = useState<TabId>('content')
  const [h, setH] = useState(() => {
    try { return Number(localStorage.getItem(KEY)) || 300 } catch { return 300 }
  })
  const drag = useRef<{ y: number; h: number } | null>(null)

  useEffect(() => {
    const move = (e: PointerEvent) => {
      if (!drag.current) return
      const nh = Math.max(160, Math.min(window.innerHeight - 220, drag.current.h + (drag.current.y - e.clientY)))
      setH(nh)
    }
    const up = () => {
      if (drag.current) { try { localStorage.setItem(KEY, String(h)) } catch { /* ignore */ } }
      drag.current = null
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    return () => { window.removeEventListener('pointermove', move); window.removeEventListener('pointerup', up) }
  }, [h])

  if (!wide) {
    const tabs: [TabId, string][] = [['content', contentLabel], ...(lab ? [['lab', 'Terminal'] as [TabId, string]] : []), ...(explorer ? [['cluster', 'Cluster'] as [TabId, string]] : []), ['outline', 'Outline']]
    return (
      <div className="flex h-[calc(100dvh-3.5rem)] flex-col">
        <div role="tablist" className="flex shrink-0 gap-1 border-b border-line bg-panel px-2 py-1.5">
          {tabs.map(([id, label]) => (
            <button key={id} role="tab" aria-selected={tab === id} onClick={() => setTab(id)}
              className={`flex-1 rounded px-2 py-1.5 text-xs font-medium ${tab === id ? 'bg-panel-2 text-ink' : 'text-ink-3'}`}>{label}</button>
          ))}
        </div>
        <div className="min-h-0 flex-1 overflow-hidden">
          <div className={tab === 'content' ? 'h-full overflow-y-auto' : 'hidden'}>{content}</div>
          {lab && <div className={tab === 'lab' ? 'h-full' : 'hidden'}>{lab}</div>}
          {explorer && <div className={tab === 'cluster' ? 'h-full' : 'hidden'}>{explorer}</div>}
          <div className={tab === 'outline' ? 'h-full overflow-y-auto' : 'hidden'}>{outline}</div>
        </div>
      </div>
    )
  }

  return (
    <div className="flex h-[calc(100vh-3.5rem)] flex-col">
      <div className="grid min-h-0 flex-1" style={{ gridTemplateColumns: explorer ? '260px minmax(0,1fr) 320px' : '260px minmax(0,1fr)' }}>
        <aside className="scroll-thin overflow-y-auto border-r border-line bg-panel/40">{outline}</aside>
        <div className="scroll-thin min-w-0 overflow-y-auto" id="workspace-content">{content}</div>
        {explorer && <aside className="min-h-0 border-l border-line bg-panel/40">{explorer}</aside>}
      </div>
      {lab && (
        <>
          <div role="separator" aria-orientation="horizontal" aria-label="Resize terminal" tabIndex={0}
            onKeyDown={(e) => { if (e.key === 'ArrowUp') setH((x) => x + 30); if (e.key === 'ArrowDown') setH((x) => Math.max(160, x - 30)) }}
            onPointerDown={(e) => { drag.current = { y: e.clientY, h } }}
            className="h-1.5 shrink-0 cursor-row-resize border-t border-line bg-panel hover:bg-accent/30" />
          <div className="shrink-0" style={{ height: h }}>{lab}</div>
        </>
      )}
    </div>
  )
}
