// Types mirror the Go API (backend/internal/api). Keep in sync with api/openapi.yaml.

export type ItemState = 'locked' | 'available' | 'in_progress' | 'completed' | 'coming_soon'

export interface User {
  id: string
  email: string
  display_name: string
  role: 'learner' | 'admin'
  created_at: string
}

export interface Course {
  id: string
  title: string
  description: string
  level: string
  est_hours: number
  published: boolean
}

export interface LessonItem {
  id: string
  title: string
  est_minutes: number
  state: ItemState
  has_lab: boolean
  published: boolean
}

export interface ChallengeItem {
  id: string
  title: string
  kind: 'lab' | 'quiz'
  summary: string
  state: ItemState
  attempts: number
  best_score: number
  published: boolean
}

export interface ModuleItem {
  id: string
  title: string
  position: number
  goal: string
  summary: string
  coming_soon: boolean
  planned: string[]
  published: boolean
  state: ItemState
  unlock_hint?: string
  lessons: LessonItem[]
  challenges: ChallengeItem[]
  done: number
  total: number
}

export interface NextItem {
  kind: 'lesson' | 'challenge'
  id: string
  title: string
  module_id: string
}

export interface Roadmap {
  course: Course
  modules: ModuleItem[]
  next: NextItem | null
}

export interface Requirement {
  type: string
  name?: string
  [k: string]: unknown
}

export interface Section {
  type: 'markdown' | 'diagram' | 'code' | 'callout' | 'terminal_exercise' | 'widget'
  title?: string
  content?: string
  language?: string
  diagram_type?: string
  variant?: 'info' | 'tip' | 'warning' | 'limitation' | 'usecase' | 'mistake'
  widget?: string
  id?: string
  instructions?: string
  commands?: string[]
  check_items?: string[]
  optional?: boolean
}

export interface PublicQuestion {
  id: string
  kind: 'single' | 'multi' | 'order' | 'match'
  prompt: string
  options?: string[]
  slots?: string[]
}

export interface Answer {
  selected?: number[]
  order?: string[]
  matches?: Record<string, string>
}

export interface CheckResult {
  id: string
  description: string
  passed: boolean
  feedback: string
}

export interface LessonProgress {
  lesson_id: string
  completed_at: string | null
  time_spent_sec: number
  exercises_done: string[]
  check_passed: boolean
}

export interface NavItem {
  kind: 'lesson' | 'challenge'
  id: string
  title: string
  state: ItemState
}

export interface LessonResponse {
  lesson: {
    id: string
    title: string
    module_id: string
    est_minutes: number
    published: boolean
    summary: string
    objectives: string[]
    sections: Section[]
    knowledge_check: PublicQuestion[]
    lab_template: string
    has_lab: boolean
    required_exercises: string[]
  }
  state: ItemState
  progress: LessonProgress
  module: ModuleItem
  prev: NavItem | null
  next: NavItem | null
  preview: boolean
}

export interface ExerciseResult {
  id: string
  done: boolean
  checks: CheckResult[]
}

// ---- simulator view -----------------------------------------------------------------

export interface NodeView {
  name: string
  roles: string
  ready: boolean
  schedulable: boolean
  ip: string
  cpuUsed: number
  cpuCap: number
  memUsed: number
  memCap: number
}

export interface PodView {
  name: string
  namespace: string
  phase: string
  status: string
  ready: boolean
  readyText: string
  restarts: number
  node: string
  ip: string
  labels: Record<string, string> | null
  owner: string
  deployment: string
  images: string[]
  message?: string
  claims?: string[]
}

export interface StatefulSetView {
  name: string
  namespace: string
  replicas: number
  ready: number
  updated: number
  serviceName: string
  images: string[]
  selector: Record<string, string> | null
  claimTemplates: string[] | null
  progressing: boolean
  stuck: boolean
}

export interface ClaimView {
  name: string
  namespace: string
  status: string
  volume: string
  request: string
  capacity: string
  accessModes: string
  storageClass: string
  usedBy: string[]
}

export interface VolumeView {
  name: string
  capacity: string
  accessModes: string
  reclaimPolicy: string
  status: string
  claim: string
  storageClass: string
  node: string
  files: number
}

export interface QuotaItemView {
  resource: string
  used: string
  hard: string
  full: boolean
}

export interface QuotaView {
  name: string
  namespace: string
  items: QuotaItemView[]
}

export interface LimitRangeItem {
  type: string
  default?: Record<string, string>
  defaultRequest?: Record<string, string>
  min?: Record<string, string>
  max?: Record<string, string>
  maxLimitRequestRatio?: Record<string, string>
}

export interface LimitRangeView {
  name: string
  namespace: string
  limits: LimitRangeItem[]
}

export interface HPAView {
  name: string
  namespace: string
  target: string
  metrics: string
  min: number
  max: number
  current: number
  desired: number
  problem?: string
}

export interface IngressRouteView {
  host: string
  path: string
  service: string
  port: string
  ready: boolean
}

export interface IngressView {
  name: string
  namespace: string
  class: string
  address: string
  tls: string[] | null
  routes: IngressRouteView[] | null
}

export interface NetPolView {
  name: string
  namespace: string
  podSelector: Record<string, string> | null
  types: string[] | null
  selected: number
}

export interface NamedView {
  name: string
  namespace: string
}

export interface BindingView {
  name: string
  namespace: string
  role: string
  subjects: string[] | null
}

export interface ReleaseView {
  name: string
  namespace: string
  revision: number
  status: string
  chart: string
  appVersion: string
}

export interface StorageClassView {
  name: string
  provisioner: string
  default: boolean
  reclaimPolicy: string
  volumeBindingMode: string
}

export interface DeploymentView {
  name: string
  namespace: string
  replicas: number
  ready: number
  available: number
  updated: number
  images: string[]
  selector: Record<string, string> | null
  revision: number
  progressing: boolean
  stuck: boolean
}

export interface ReplicaSetView {
  name: string
  namespace: string
  deployment: string
  desired: number
  current: number
  ready: number
  revision: number
  image: string
}

export interface ServicePort {
  name?: string
  protocol?: string
  port: number
  targetPort?: number
  nodePort?: number
}

export interface Endpoint {
  podName: string
  ip: string
  port: number
  node: string
}

export interface ServiceView {
  name: string
  namespace: string
  type: string
  clusterIP: string
  ports: ServicePort[] | null
  selector: Record<string, string> | null
  endpoints: Endpoint[] | null
  matching: number
}

export interface DataView {
  name: string
  namespace: string
  keys: string[] | null
}

export interface SimEvent {
  tick: number
  time: string
  namespace: string
  type: 'Normal' | 'Warning'
  reason: string
  kind: string
  name: string
  message: string
  count: number
}

export interface ClusterView {
  tick: number
  namespace: string
  settled: boolean
  namespaces: string[]
  nodes: NodeView[]
  pods: PodView[]
  deployments: DeploymentView[]
  replicaSets: ReplicaSetView[]
  services: ServiceView[]
  configMaps: DataView[]
  secrets: DataView[]
  statefulSets?: StatefulSetView[] | null
  persistentVolumeClaims?: ClaimView[] | null
  persistentVolumes?: VolumeView[] | null
  storageClasses?: StorageClassView[] | null
  resourceQuotas?: QuotaView[] | null
  limitRanges?: LimitRangeView[] | null
  horizontalPodAutoscalers?: HPAView[] | null
  ingresses?: IngressView[] | null
  networkPolicies?: NetPolView[] | null
  serviceAccounts?: NamedView[] | null
  roles?: NamedView[] | null
  roleBindings?: BindingView[] | null
  helmReleases?: ReleaseView[] | null
  events: SimEvent[]
  files: string[]
}

export interface Lab {
  id: string
  context: string
  template: string
  created_at: string
  updated_at: string
  expires_at: string
  reset_count: number
  view: ClusterView
  files: Record<string, string>
  commands_count: number
  simulated: boolean
}

export interface CommandResult {
  output: string
  error: boolean
  clear?: boolean
  mutated: boolean
}

export interface HistoryEntry {
  command: string
  is_error: boolean
  created_at: string
}

export interface ValidationIssue {
  line: number
  path: string
  message: string
  text: string
}

export interface ScoreBreakdown {
  total: number
  state: number
  efficiency: number
  no_hints: number
  first_try: number
  passed: boolean
  passed_count: number
  total_count: number
}

export interface Attempt {
  id: number
  challenge_id: string
  score: number
  passed: boolean
  hints_used: number
  commands_count: number
  breakdown: ScoreBreakdown
  results: CheckResult[]
  created_at: string
}

export interface ChallengeResponse {
  challenge: {
    id: string
    title: string
    module_id: string
    published: boolean
    kind: 'lab' | 'quiz'
    summary: string
    description: string
    lab_template: string
    requirements: { id: string; description: string }[]
    questions: PublicQuestion[]
    diagram: string
    passing_score: number
    max_commands: number
    hints_total: number
  }
  hints: string[]
  state: ItemState
  attempts: Attempt[]
  summary: { attempts: number; passed: boolean; best_score: number }
  solution_notes: string
  solution_after_attempts: number
  module: ModuleItem
  prev: NavItem | null
  next: NavItem | null
  preview: boolean
  attempt?: Attempt
  unlocked_modules?: string[]
  continue?: NextItem | null
}

export interface ProgressSummary {
  course: Course
  percent: number
  lessons_done: number
  lessons_total: number
  challenges_passed: number
  challenges_total: number
  challenges_tried: number
  success_rate: number | null
  modules_done: number
  completed_modules: { id: string; title: string }[]
  current_module: ModuleItem | null
  next: NextItem | null
  recent_attempts: {
    id: number
    challenge_id: string
    challenge_title: string
    score: number
    passed: boolean
    hints_used: number
    created_at: string
    passed_count: number
    total_count: number
  }[]
  time_spent_minutes: number
}
