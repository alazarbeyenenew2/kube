import { type RefObject, useEffect, useRef, useState } from 'react'

const reduced = () => typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

/** True once the element has scrolled into view (immediately when observers are unavailable). */
export function useInView<T extends Element>(): [RefObject<T>, boolean] {
  const ref = useRef<T>(null)
  const [seen, setSeen] = useState(() => typeof IntersectionObserver === 'undefined')
  useEffect(() => {
    if (seen || !ref.current) return
    const io = new IntersectionObserver(([e]) => { if (e.isIntersecting) { setSeen(true); io.disconnect() } }, { threshold: 0.25 })
    io.observe(ref.current)
    return () => io.disconnect()
  }, [seen])
  return [ref, seen]
}

export interface TypedLine { text: string; typed?: boolean; className?: string }

/**
 * Plays lines like a terminal session: `typed` lines are typed character by character,
 * others appear at once after a short pause. The full text is always available to
 * assistive tech; reduced-motion users see the finished state.
 */
export function useTypedLines(lines: TypedLine[], start: boolean, { cps = 38, pause = 260 } = {}) {
  const skip = reduced() || typeof IntersectionObserver === 'undefined'
  const [pos, setPos] = useState<{ line: number; ch: number }>(skip ? { line: lines.length, ch: 0 } : { line: 0, ch: 0 })
  const done = pos.line >= lines.length
  useEffect(() => {
    if (!start || done) return
    const cur = lines[pos.line]
    if (cur.typed && pos.ch < cur.text.length) {
      const t = setTimeout(() => setPos({ line: pos.line, ch: pos.ch + 1 }), 1000 / cps + Math.random() * 25)
      return () => clearTimeout(t)
    }
    const t = setTimeout(() => setPos({ line: pos.line + 1, ch: 0 }), cur.typed ? pause * 1.6 : pause / 2)
    return () => clearTimeout(t)
  }, [start, done, pos, lines, cps, pause])
  const replay = () => setPos({ line: 0, ch: 0 })
  const shown = lines.slice(0, Math.min(pos.line + 1, lines.length)).map((l, i) => {
    if (i < pos.line) return { ...l, partial: l.text, caret: false }
    return { ...l, partial: l.typed ? l.text.slice(0, pos.ch) : '', caret: true }
  }).filter((l) => l.partial !== '' || l.caret)
  return { shown, done, replay }
}
