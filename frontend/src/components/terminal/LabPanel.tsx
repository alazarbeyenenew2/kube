import { useState } from 'react'
import type { LabHandle } from '../../hooks/useLab'
import { Button, ConfirmDialog, ErrorState, SimBadge, Spinner } from '../ui/ui'
import { Terminal } from './Terminal'
import { YamlEditor } from './YamlEditor'

/** Terminal + YAML editor tabs with a confirmed lab reset. */
export function LabPanel({ handle, autoFocus }: { handle: LabHandle; autoFocus?: boolean }) {
  const [tab, setTab] = useState<'terminal' | 'yaml'>('terminal')
  const [confirm, setConfirm] = useState(false)
  if (handle.error) return <ErrorState message={handle.error} onRetry={handle.reload} />
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-1 border-b border-line bg-panel px-2 py-1">
        <div role="tablist" aria-label="Lab tools" className="flex gap-1">
          {(['terminal', 'yaml'] as const).map((t) => (
            <button key={t} role="tab" aria-selected={tab === t} onClick={() => setTab(t)}
              className={`rounded px-2.5 py-1 text-xs font-medium ${tab === t ? 'bg-panel-2 text-ink' : 'text-ink-3 hover:text-ink'}`}>
              {t === 'terminal' ? 'Terminal' : 'YAML editor'}
            </button>
          ))}
        </div>
        <div className="ml-auto flex items-center gap-2">
          <SimBadge />
          <Button size="sm" variant="ghost" onClick={() => setConfirm(true)} disabled={!handle.lab || handle.busy}>Reset lab</Button>
        </div>
      </div>
      <div className="min-h-0 flex-1">
        {!handle.lab ? (
          <div className="flex h-full items-center justify-center gap-2 bg-[#060a14] text-sm text-ink-3"><Spinner /> Starting your lab…</div>
        ) : tab === 'terminal' ? (
          <Terminal lines={handle.lines} busy={handle.busy} history={handle.history} onRun={handle.run} view={handle.lab.view} autoFocus={autoFocus} />
        ) : (
          <YamlEditor key={handle.lab.id + handle.lab.reset_count} handle={handle} />
        )}
      </div>
      <ConfirmDialog open={confirm} title="Reset this lab?" confirmLabel="Reset lab"
        body={<>Every resource and file you created in this lab will be deleted and the cluster returns to its starting state. Your course progress, attempts and hints are kept.</>}
        onCancel={() => setConfirm(false)} onConfirm={() => { setConfirm(false); handle.reset() }} />
    </div>
  )
}
