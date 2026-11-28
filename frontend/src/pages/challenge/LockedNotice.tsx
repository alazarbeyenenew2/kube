import { Link } from 'react-router-dom'

export function LockedNotice({ message }: { message: string }) {
  return (
    <div className="mx-auto max-w-lg p-8 text-center">
      <div className="mx-auto grid h-12 w-12 place-items-center rounded-full border border-line text-ink-3" aria-hidden>🔒</div>
      <h1 className="mt-4 text-xl font-semibold">Not unlocked yet</h1>
      <p className="mt-2 text-ink-2">{message}</p>
      <Link to="/roadmap" className="mt-5 inline-block rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-ink">See the roadmap</Link>
    </div>
  )
}
