import { type FormEvent, useState } from 'react'
import { useAuth } from '../../app/auth'
import { api, ApiError } from '../../services/api'
import { Button, Card } from '../../components/ui/ui'

export function ProfilePage() {
  const { user, setUser } = useAuth()
  const [name, setName] = useState(user?.display_name ?? '')
  const [msg, setMsg] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const save = async (e: FormEvent) => {
    e.preventDefault(); setBusy(true); setMsg(null)
    try { setUser((await api.updateMe(name)).user); setMsg('Saved.') } catch (e) { setMsg(e instanceof ApiError ? e.message : String(e)) } finally { setBusy(false) }
  }
  return (
    <div className="mx-auto max-w-lg px-5 py-8">
      <h1 className="text-2xl font-bold tracking-tight">Profile</h1>
      <Card className="mt-5 p-5">
        <form onSubmit={save}>
          <label className="block text-sm">Display name
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={60}
              className="mt-1 w-full rounded-lg border border-line bg-panel-2 px-3 py-2 text-ink" />
          </label>
          <p className="mt-3 text-sm text-ink-3">Email: {user?.email}</p>
          <p className="text-sm text-ink-3">Role: {user?.role}</p>
          <p className="text-sm text-ink-3">Member since {user && new Date(user.created_at).toLocaleDateString()}</p>
          <div className="mt-4 flex items-center gap-3">
            <Button type="submit" variant="primary" busy={busy}>Save</Button>
            {msg && <span className="text-sm text-ink-2" role="status">{msg}</span>}
          </div>
        </form>
      </Card>
    </div>
  )
}
