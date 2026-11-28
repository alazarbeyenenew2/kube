import type {
  Answer, Attempt, ChallengeResponse, CheckResult, CommandResult, ExerciseResult, HistoryEntry, Lab,
  LessonResponse, ModuleItem, NavItem, NextItem, ProgressSummary, Roadmap, User, ValidationIssue,
} from '../types/api'

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string, public details?: Record<string, unknown>) {
    super(message)
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: 'include', headers: {} }
  if (method !== 'GET') {
    // The API requires JSON on every state-changing request (CSRF guard).
    ;(init.headers as Record<string, string>)['Content-Type'] = 'application/json'
    init.body = JSON.stringify(body ?? {})
  }
  let res: Response
  try {
    res = await fetch(`/api/v1${path}`, init)
  } catch {
    throw new ApiError(0, 'network', 'Cannot reach the server. Check your connection and try again.')
  }
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (!res.ok) {
    const e = data?.error ?? {}
    throw new ApiError(res.status, e.code ?? 'error', e.message ?? `Request failed (${res.status})`, e.details)
  }
  return data as T
}

export interface CommandResponse {
  result: CommandResult
  lab: Lab
  exercises?: ExerciseResult[]
  exercises_done?: string[]
  validation?: ValidationIssue[]
}

export const api = {
  register: (email: string, password: string, display_name: string) =>
    request<{ user: User }>('POST', '/auth/register', { email, password, display_name }),
  login: (email: string, password: string) => request<{ user: User }>('POST', '/auth/login', { email, password }),
  logout: () => request<{ ok: boolean }>('POST', '/auth/logout'),
  me: () => request<{ user: User }>('GET', '/me'),
  updateMe: (display_name: string) => request<{ user: User }>('PATCH', '/me', { display_name }),

  roadmap: () => request<Roadmap>('GET', '/me/roadmap'),
  progress: () => request<ProgressSummary>('GET', '/me/progress'),
  attempts: () => request<{ attempts: Attempt[] }>('GET', '/me/attempts'),

  lesson: (id: string) => request<LessonResponse>('GET', `/lessons/${encodeURIComponent(id)}`),
  heartbeat: (id: string, seconds: number) => request('POST', `/lessons/${encodeURIComponent(id)}/heartbeat`, { seconds }),
  knowledgeCheck: (id: string, answers: Record<string, Answer>) =>
    request<{ results: CheckResult[]; passed: boolean; score: number }>('POST', `/lessons/${encodeURIComponent(id)}/check`, { answers }),
  checkExercises: (id: string) =>
    request<{ exercises: ExerciseResult[]; exercises_done: string[] }>('POST', `/lessons/${encodeURIComponent(id)}/exercises/check`),
  completeLesson: (id: string) =>
    request<{ state: string; next: NavItem | null; module: ModuleItem; continue: NextItem | null }>('POST', `/lessons/${encodeURIComponent(id)}/complete`),

  challenge: (id: string) => request<ChallengeResponse>('GET', `/challenges/${encodeURIComponent(id)}`),
  startChallenge: (id: string) =>
    request<{ started: boolean; lab?: Lab; history?: HistoryEntry[] }>('POST', `/challenges/${encodeURIComponent(id)}/start`),
  hint: (id: string) => request<{ hints: string[]; hints_total: number }>('POST', `/challenges/${encodeURIComponent(id)}/hint`),
  submit: (id: string, answers?: Record<string, Answer>) =>
    request<ChallengeResponse>('POST', `/challenges/${encodeURIComponent(id)}/submit`, answers ? { answers } : {}),

  openLab: (context: string) => request<{ lab: Lab; history: HistoryEntry[] }>('POST', '/labs', { context }),
  command: (labId: string, command: string) => request<CommandResponse>('POST', `/labs/${labId}/commands`, { command }),
  apply: (labId: string, filename: string, content: string, dry_run = false) =>
    request<CommandResponse>('POST', `/labs/${labId}/apply`, { filename, content, dry_run }),
  saveFile: (labId: string, filename: string, content: string) =>
    request<{ lab: Lab; validation: ValidationIssue[] }>('PUT', `/labs/${labId}/files`, { filename, content }),
  deleteFile: (labId: string, name: string) => request<{ lab: Lab }>('DELETE', `/labs/${labId}/files/${encodeURIComponent(name)}`),
  validateYaml: (labId: string, content: string) =>
    request<{ validation: ValidationIssue[] }>('POST', `/labs/${labId}/validate`, { content }),
  resetLab: (labId: string) => request<{ lab: Lab }>('POST', `/labs/${labId}/reset`),

  admin: {
    content: () => request<{ courses: AdminCourse[] }>('GET', '/admin/content'),
    meta: () => request<AdminMeta>('GET', '/admin/meta'),
    validate: (kind: 'lesson' | 'challenge', body: unknown) =>
      request<{ ok: boolean; errors?: string[] }>('POST', '/admin/validate', { kind, body }),
    create: (kind: 'courses' | 'modules' | 'lessons' | 'challenges', body: unknown) => request('POST', `/admin/${kind}`, body),
    update: (kind: 'courses' | 'modules' | 'lessons' | 'challenges', id: string, body: unknown) =>
      request('PATCH', `/admin/${kind}/${encodeURIComponent(id)}`, body),
    publish: (kind: string, id: string, published: boolean) =>
      request('POST', `/admin/content/${kind}/${encodeURIComponent(id)}/publish`, { published }),
    remove: (kind: string, id: string) => request('DELETE', `/admin/content/${kind}/${encodeURIComponent(id)}`),
    reorder: (kind: 'module' | 'lesson' | 'challenge', ids: string[]) => request('POST', '/admin/reorder', { kind, ids }),
    analytics: () => request<AdminAnalytics>('GET', '/admin/analytics'),
    audit: () => request<{ events: AuditEvent[] }>('GET', '/admin/audit'),
  },
}

// ---- admin types ----------------------------------------------------------------------

export interface AdminLesson {
  id: string
  module_id: string
  position: number
  title: string
  est_minutes: number
  body: Record<string, unknown>
  published: boolean
  updated_at: string
}

export interface AdminChallenge {
  id: string
  module_id: string
  position: number
  title: string
  definition: Record<string, unknown>
  published: boolean
  updated_at: string
}

export interface AdminModule {
  id: string
  course_id: string
  position: number
  title: string
  goal: string
  summary: string
  coming_soon: boolean
  planned: string[]
  published: boolean
  lessons: AdminLesson[]
  challenges: AdminChallenge[]
}

export interface AdminCourse {
  id: string
  title: string
  description: string
  level: string
  est_hours: number
  published: boolean
  modules: AdminModule[]
}

export interface AdminMeta {
  requirement_types: string[]
  lab_templates: { id: string; description: string }[]
  section_types: string[]
  widgets: string[]
  known_images: string[]
  question_kinds: string[]
}

export interface AdminAnalytics {
  learners: number
  active_learners_7d: number
  challenges: {
    challenge_id: string
    learners: number
    attempts: number
    passed_learners: number
    pass_rate: number
    avg_best_score: number
    avg_hints: number
    avg_attempts_to_pass: number
  }[]
  lessons: { lesson_id: string; started: number; completed: number; avg_minutes: number }[]
}

export interface AuditEvent {
  id: number
  actor: string
  action: string
  target: string
  detail: Record<string, unknown>
  created_at: string
}
