import { type FormEvent, useState } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../../app/auth'
import { ApiError } from '../../services/api'
import { Button, Logo } from '../../components/ui/ui'

export function AuthPage({ mode }: { mode: 'login' | 'register' }) {
  const { user, login, register } = useAuth()
  const [params] = useSearchParams()
  const nav = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [name, setName] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const next = params.get('next')?.startsWith('/') ? params.get('next')! : '/dashboard'
  if (user) return <Navigate to={next} replace />

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null); setBusy(true)
    try {
      if (mode === 'login') await login(email, password)
      else await register(email, password, name)
      nav(next, { replace: true })
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : 'Something went wrong.')
    } finally { setBusy(false) }
  }

  const input = 'mt-1 w-full rounded-lg border border-line bg-panel-2 px-3 py-2 text-ink placeholder:text-ink-3 focus:border-accent'
  return (
    <div className="grid min-h-full place-items-center px-4 py-10">
      <div className="w-full max-w-sm">
        <Link to="/" className="mb-6 flex justify-center"><Logo /></Link>
        <form onSubmit={submit} className="rounded-xl border border-line bg-panel p-6" noValidate>
          <h1 className="text-xl font-semibold">{mode === 'login' ? 'Welcome back' : 'Create your account'}</h1>
          <p className="mt-1 text-sm text-ink-3">{mode === 'login' ? 'Sign in to continue learning.' : 'Free, and your progress is saved automatically.'}</p>
          {mode === 'register' && (
            <label className="mt-4 block text-sm">Display name
              <input className={input} value={name} onChange={(e) => setName(e.target.value)} autoComplete="nickname" required maxLength={60} />
            </label>
          )}
          <label className="mt-4 block text-sm">Email
            <input className={input} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
          </label>
          <label className="mt-4 block text-sm">Password
            <input className={input} type="password" value={password} onChange={(e) => setPassword(e.target.value)}
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'} required minLength={8} />
            {mode === 'register' && <span className="mt-1 block text-xs text-ink-3">At least 8 characters.</span>}
          </label>
          {err && <p className="mt-4 rounded-lg border border-bad/40 bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{err}</p>}
          <Button type="submit" variant="primary" className="mt-5 w-full" busy={busy}>{mode === 'login' ? 'Sign in' : 'Create account'}</Button>
          <p className="mt-4 text-center text-sm text-ink-3">
            {mode === 'login' ? <>New here? <Link className="text-accent underline" to={`/register${next !== '/dashboard' ? `?next=${encodeURIComponent(next)}` : ''}`}>Create an account</Link></>
              : <>Already registered? <Link className="text-accent underline" to="/login">Sign in</Link></>}
          </p>
        </form>
      </div>
    </div>
  )
}
