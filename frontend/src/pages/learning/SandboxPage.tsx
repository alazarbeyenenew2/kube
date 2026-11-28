import { useLab } from '../../hooks/useLab'
import { ClusterExplorer } from '../../components/terminal/ClusterExplorer'
import { LabPanel } from '../../components/terminal/LabPanel'
import { Workspace } from '../../components/navigation/Workspace'
import { Markdown } from '../../components/lesson/Markdown'

const intro = `## Sandbox

A free-play cluster that belongs only to you. Nothing here is graded — try commands from any lesson,
break things and reset when you're done.

Ideas:

- \`kubectl create deployment demo --image=nginx --replicas=3\`, then delete a Pod and watch it come back
- expose it with \`kubectl expose deployment demo --port=80\` and \`kubectl exec\` into a Pod to \`curl http://demo\`
- write a manifest in the **YAML editor** tab, try **Dry run**, then **Apply**
- \`kubectl get events\` after each change to see what the controllers did

Available images: \`nginx\`, \`httpd\`, \`redis\`, \`postgres\` (needs \`POSTGRES_PASSWORD\`), \`busybox\`, \`rabbitmq\`,
\`kubelab/hello-api\` (needs \`APP_MODE\`, listens on 8080) and \`kubelab/web-frontend\` (port 3000).`

export function SandboxPage() {
  const lab = useLab('sandbox')
  return (
    <Workspace
      contentLabel="About"
      outline={<div className="p-4 text-sm text-ink-2"><p className="font-semibold text-ink">Sandbox</p><p className="mt-1">Type <code className="font-mono text-accent">help</code> in the terminal for every supported command.</p></div>}
      content={<div className="mx-auto max-w-3xl px-5 py-6"><Markdown>{intro}</Markdown></div>}
      explorer={<ClusterExplorer view={lab.lab?.view ?? null} />}
      lab={<LabPanel handle={lab} autoFocus />}
    />
  )
}
