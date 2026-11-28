import { expect, test, type APIRequestContext } from '@playwright/test'

// Sprint acceptance test: a new learner signs up, completes the first lesson,
// opens the terminal, creates the requested Pod, submits the challenge, gets
// a passing result, refreshes, and sees progress saved with the next item unlocked.
//
// Answers for the lessons between the first lesson and the Pod challenge are
// read through the admin API (KUBELAB_ADMIN_EMAIL / KUBELAB_ADMIN_PASSWORD).

const ADMIN_EMAIL = process.env.KUBELAB_ADMIN_EMAIL ?? 'admin@kubelab.local'
const ADMIN_PASSWORD = process.env.KUBELAB_ADMIN_PASSWORD ?? 'change-me-admin'

type Q = { id: string; kind: string; options?: string[]; answer?: number[]; matches?: Record<string, string> }

function answersFor(qs: Q[] = []) {
  const out: Record<string, unknown> = {}
  for (const q of qs) {
    if (q.kind === 'single' || q.kind === 'multi') out[q.id] = { selected: q.answer }
    else if (q.kind === 'order') out[q.id] = { order: q.answer!.map((i) => q.options![i]) }
    else out[q.id] = { matches: q.matches }
  }
  return out
}

const exerciseCommands: Record<string, string[]> = {
  'creating-pods': ['kubectl run hello --image=httpd --port=80', 'kubectl get pods', 'APPLY'],
  'pod-errors': ['kubectl run typo --image=ngnix', 'kubectl delete pod typo', 'kubectl run fixed --image=nginx', 'kubectl get pods'],
}
const cachePod = 'apiVersion: v1\nkind: Pod\nmetadata:\n  name: cache\n  labels:\n    tier: backend\nspec:\n  containers:\n    - name: redis\n      image: redis\n'

async function adminContent(request: APIRequestContext) {
  const login = await request.post('/api/v1/auth/login', { data: { email: ADMIN_EMAIL, password: ADMIN_PASSWORD } })
  expect(login.ok(), 'admin login (set KUBELAB_ADMIN_EMAIL/PASSWORD)').toBeTruthy()
  const res = await request.get('/api/v1/admin/content')
  const body = await res.json()
  const lessons: Record<string, { body: { knowledge_check?: Q[] } }> = {}
  const challenges: Record<string, { definition: { questions?: Q[] } }> = {}
  for (const c of body.courses) for (const m of c.modules) {
    for (const l of m.lessons) lessons[l.id] = l
    for (const ch of m.challenges) challenges[ch.id] = ch
  }
  return { lessons, challenges }
}

test('new learner completes the Pod challenge and progress persists', async ({ page, playwright, baseURL }) => {
  const adminReq = await playwright.request.newContext({ baseURL })
  const content = await adminContent(adminReq)
  await adminReq.dispose()

  // 1. Register.
  const email = `e2e-${Date.now()}@example.test`
  await page.goto('/register')
  await page.getByLabel('Display name').fill('E2E Learner')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill('e2e-password-123')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: /Welcome, E2E Learner/ })).toBeVisible()

  // 2. Open the course and complete the first lesson through the UI.
  await page.getByRole('link', { name: /Start the first lesson/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Containers and images' })).toBeVisible()
  const kc = content.lessons['containers-and-images'].body.knowledge_check!
  for (const q of kc) {
    const fs = page.locator('fieldset').filter({ hasText: q.id === 'q-tag' ? 'Which tag does the reference' : q.id === 'q-image-vs-container' ? 'How many copies' : 'Which statements about containers' })
    for (const i of q.answer!) await fs.getByText(q.options![i], { exact: true }).click()
  }
  await page.getByRole('button', { name: 'Check answers' }).click()
  await expect(page.getByText('All correct — nice work.')).toBeVisible()
  await page.getByRole('button', { name: /Mark complete/ }).click()
  await expect(page).toHaveURL(/\/lessons\/runtimes-and-orchestration/)

  // 3. Fast-forward through the remaining items before the Pod challenge
  //    using the same API the UI uses (shares the browser session).
  const req = page.request
  for (let i = 0; i < 40; i++) {
    const next = (await (await req.get('/api/v1/me/roadmap')).json()).next
    if (next.id === 'create-web-pod') break
    if (next.kind === 'lesson') {
      await req.get(`/api/v1/lessons/${next.id}`)
      const cmds = exerciseCommands[next.id]
      if (cmds) {
        const lab = (await (await req.post('/api/v1/labs', { data: { context: `lesson:${next.id}` } })).json()).lab
        for (const c of cmds) {
          if (c === 'APPLY') await req.post(`/api/v1/labs/${lab.id}/apply`, { data: { filename: 'pod.yaml', content: cachePod } })
          else await req.post(`/api/v1/labs/${lab.id}/commands`, { data: { command: c } })
        }
        await req.post(`/api/v1/labs/${lab.id}/commands`, { data: { command: 'kubectl get pods' } })
      }
      const qs = content.lessons[next.id].body.knowledge_check
      if (qs?.length) expect((await (await req.post(`/api/v1/lessons/${next.id}/check`, { data: { answers: answersFor(qs) } })).json()).passed).toBe(true)
      expect((await req.post(`/api/v1/lessons/${next.id}/complete`, { data: {} })).ok()).toBeTruthy()
    } else {
      await req.post(`/api/v1/challenges/${next.id}/start`, { data: {} })
      const r = await (await req.post(`/api/v1/challenges/${next.id}/submit`, { data: { answers: answersFor(content.challenges[next.id].definition.questions) } })).json()
      expect(r.attempt.passed).toBe(true)
    }
  }

  // 4. The Pod challenge, in the real terminal.
  await page.goto('/challenges/create-web-pod')
  await expect(page.getByRole('heading', { level: 1, name: 'Run a web Pod' })).toBeVisible()
  const term = page.getByLabel('Terminal command input')
  await expect(term).toBeEnabled()
  await expect(page.getByText(/Connected to the simulated cluster/)).toBeVisible()
  await term.fill('kubectl run web --image=nginx --port=80')
  await term.press('Enter')
  await expect(page.getByText('pod/web created')).toBeVisible()
  await term.fill('kubectl get pods')
  await term.press('Enter')
  await page.getByRole('button', { name: 'Submit challenge' }).click()

  // 5. Passing result with feedback.
  await expect(page.getByRole('heading', { name: 'Challenge passed!' })).toBeVisible()
  await expect(page.getByText('Every requirement is met in the cluster.')).toBeVisible()

  // 6. Refresh: progress is saved and the next item is unlocked.
  await page.reload()
  await expect(page.getByText('✓ Passed').first()).toBeVisible()
  await page.goto('/dashboard')
  await expect(page.getByRole('heading', { name: /Welcome back/ })).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: 'Troubleshoot: a Pod that won\'t start' })).toBeVisible()
  await page.goto('/roadmap')
  await expect(page.getByRole('link', { name: /Troubleshoot: a Pod that won't start/ })).toBeVisible()
})
