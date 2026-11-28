import { type ReactNode, useState } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { useAuth } from '../../app/auth'
import { Logo } from '../ui/ui'

const linkCls = ({ isActive }: { isActive: boolean }) =>
  `rounded-md px-3 py-1.5 text-sm transition ${isActive ? 'bg-panel-2 text-ink' : 'text-ink-2 hover:text-ink'}`

export function AppShell({ children }: { children: ReactNode }) {
  const { user, logout } = useAuth()
  const nav = useNavigate()
  const [open, setOpen] = useState(false)
  const links = (
    <>
      <NavLink to="/dashboard" className={linkCls} onClick={() => setOpen(false)}>Dashboard</NavLink>
      <NavLink to="/roadmap" className={linkCls} onClick={() => setOpen(false)}>Roadmap</NavLink>
      <NavLink to="/sandbox" className={linkCls} onClick={() => setOpen(false)}>Sandbox</NavLink>
      {user?.role === 'admin' && <NavLink to="/admin" className={linkCls} onClick={() => setOpen(false)}>Admin</NavLink>}
    </>
  )
  return (
    <div className="flex min-h-full flex-col">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded focus:bg-accent focus:px-3 focus:py-1 focus:text-accent-ink">Skip to content</a>
      <header className="sticky top-0 z-30 border-b border-line bg-base/90 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-[1600px] items-center gap-4 px-4">
          <Link to="/dashboard" aria-label="KubeLab home"><Logo /></Link>
          <nav className="hidden items-center gap-1 md:flex" aria-label="Main">{links}</nav>
          <div className="ml-auto flex items-center gap-2">
            <Link to="/profile" className="hidden items-center gap-2 rounded-md px-2 py-1 text-sm text-ink-2 hover:text-ink sm:flex">
              <span className="grid h-7 w-7 place-items-center rounded-full bg-accent/15 text-xs font-semibold text-accent">
                {user?.display_name.slice(0, 1).toUpperCase()}
              </span>
              {user?.display_name}
            </Link>
            <button className="hidden rounded-md px-3 py-1.5 text-sm text-ink-3 hover:text-ink md:block"
              onClick={async () => { await logout(); nav('/') }}>Sign out</button>
            <button className="rounded-md p-2 text-ink-2 md:hidden" aria-label="Menu" aria-expanded={open} onClick={() => setOpen(!open)}>
              <svg className="h-5 w-5" viewBox="0 0 20 20" fill="currentColor"><path d="M3 5h14v2H3zM3 9h14v2H3zM3 13h14v2H3z" /></svg>
            </button>
          </div>
        </div>
        {open && (
          <nav className="flex flex-col gap-1 border-t border-line px-4 py-2 md:hidden" aria-label="Main">
            {links}
            <NavLink to="/profile" className={linkCls} onClick={() => setOpen(false)}>Profile</NavLink>
            <button className="rounded-md px-3 py-1.5 text-left text-sm text-ink-3" onClick={async () => { await logout(); nav('/') }}>Sign out</button>
          </nav>
        )}
      </header>
      <main id="main" className="flex-1">{children}</main>
    </div>
  )
}
