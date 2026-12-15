// Domain types for the ctxforge Context API (/api). They mirror the JSON the
// Go server emits so the UI is typed end to end — a field that drifts from the
// server is a compile error, not a runtime surprise. Field names follow the
// server's camelCase request/response payloads (or snake_case where a struct is
// persisted directly, e.g. documents and events).

/** Authorization scope. An empty role list means the item is public. */
export interface Scope {
  id: string
  roles: string[]
}

/** GET /api/session */
export interface SessionInfo {
  local: boolean
  host: string
  needsPin: boolean
  authenticated: boolean
}

/** GET /api/setup (and POST echo) — whether the project is initialized. */
export interface SetupStatus {
  initialized: boolean
  agent?: string
  skillPath?: string
  updated?: string
}

/** One AI way: a Local LLM (a URL and its models) or an agent/IDE-CLI (a tool). */
export interface AiWay {
  id: string
  name: string
  kind: 'llm' | 'agent'
  url?: string
  chatModel?: string
  embeddingModel?: string
  tool?: string
}

/**
 * One action's configuration under "Map actions to ways": the reasoning effort
 * its agent runs with and, for the analyze action only, whether the run augments
 * its prompt with the local knowledge base (RAG) and the scope it retrieves with.
 */
export interface AiActionSetting {
  effort?: string
  rag?: boolean
  query?: string
  roles?: string[]
}

/** GET /api/settings (and POST echo). */
export interface Settings {
  llmUrl: string
  embeddingModel: string
  chatModel: string
  ocrModel: string
  ocrEngine: string
  /** The shared n8n base URL every integration runs against. */
  n8nUrl: string
  /** The named AI ways, the default way and the action -> way mapping. */
  aiWays: AiWay[]
  defaultWay: string
  aiMapping: Record<string, string>
  /** Per-action settings under "Map actions to ways" (effort, and RAG for analyze). */
  aiActions: Record<string, AiActionSetting>
  /** The AI tools an agent way can point at. */
  agentTools?: PromptTool[]
  plainOcrReady: boolean
  plainOcrNote: string
  cloudOcrReady: boolean
  ocrCloudUrl: string
  ocrCloudModel: string
  hasOcrCloudKey: boolean
}

/** The subset the shared app store keeps in memory. */
export interface AppSettings {
  llmUrl: string
  embeddingModel: string
  chatModel: string
}

/** One language count from deterministic extraction. */
export interface Count {
  name: string
  count: number
}

/** One declared framework. */
export interface Framework {
  id: string
  name: string
}

/** The project's inferred purpose, with the evidence that produced it. */
export interface Purpose {
  kind: string
  confidence: string
  reasons: string[]
}

/** File-scan totals. */
export interface Totals {
  files: number
  truncated: boolean
}

/** GET /api/facts — deterministic project facts (an excerpt of extract.Facts). */
export interface Facts {
  schema_version: number
  classification: string
  root: string
  limitations: string[]
  languages: Count[]
  frameworks: Framework[]
  purpose: Purpose
  totals: Totals
  [key: string]: unknown
}

/** One indexed document without its payload. */
export interface DocumentInfo {
  id: string
  source: string
  type: string
  scope: Scope
  chunks: number
  created_at: string
  metadata?: Record<string, string>
}

/** One retrieval hit. */
export interface Hit {
  document_id: string
  chunk_id: string
  content: string
  score: number
  source?: string
  type?: string
  metadata?: Record<string, string>
}

/** One audit-log / queue row (the flat `events` table). */
export interface Event {
  id: string
  kind: string
  action: string
  status: string
  subject: string
  detail: string
  result: string
  created_at: string
  updated_at: string
  due_at: string
}

/** GET /api/events */
export interface EventsResponse {
  events: Event[]
  total: number
  queued: number
  kinds: string[]
}

/** Query params accepted by GET /api/events. */
export interface EventFilters {
  kind?: string
  status?: string
  limit?: number
}

/** The body of POST /api/events. */
export interface EventInput {
  kind: string
  action: string
  subject?: string
  detail?: string
  delaySeconds?: number
}

/** One clarification the analysis raised. */
export interface Question {
  id: string
  status: string
  priority: string
  question: string
  why: string
  answer: string
  respondent: string
  date: string
  affects: string
  references: string
  file?: string
}

/** GET /api/questions */
export interface QuestionsResponse {
  questions: Question[]
  open: number
  dir: string
}

/** One tracker's stored configuration (secrets are never echoed back). */
export interface IntegrationView {
  baseUrl: string
  email: string
  token: string
  hasToken: boolean
  scopeId: string
  scopeRoles: string
}

/** Every tracker connector ctxforge supports. */
export type TrackerKind = 'jira' | 'confluence' | 'github' | 'gitlab' | 'trello'

/** GET /api/integrations — every tracker connector ctxforge supports. */
export interface Integrations {
  jira: IntegrationView
  confluence: IntegrationView
  github: IntegrationView
  gitlab: IntegrationView
  trello: IntegrationView
}

/** The body of a tracker import. */
export interface ImportRequest {
  key?: string
  id?: string
  scope?: Scope
}

/** One typed field an n8n catalog node needs. */
export interface N8nParam {
  key: string
  label: string
  type: string
  required?: boolean
  secret?: boolean
  placeholder?: string
  options?: string[]
  help?: string
}

/** One n8n marketplace integration in the catalog. */
export interface N8nNode {
  id: string
  name: string
  category: string
  docs: string
  params: N8nParam[]
}

/**
 * One configured n8n integration: a catalog node, whether it is enabled, and the
 * parameters its node needs. The workflow id and the shared n8n base URL are
 * managed by ctxforge, so neither is part of the request.
 */
export interface N8nInstance {
  id: string
  node: string
  workflowId: string
  enabled: boolean
  params?: Record<string, string>
  note?: string
  addedAt?: string
}

/** GET /api/integrations/n8n — the catalog, the project's instances, the URL. */
export interface N8nView {
  catalog: N8nNode[]
  instances: N8nInstance[]
  directory: string
  n8nUrl: string
}

/** The body of POST /api/integrations/n8n (one configuration per node). */
export interface N8nAddRequest {
  node: string
  enabled: boolean
  params?: Record<string, string>
  note?: string
}

/**
 * One third-party service the analysis found, with the user's note and the
 * replacement they want for it. The note and replacement are the user's and are
 * never invented; the rewrite hand-off (`BRIEF.md`) honours them.
 */
export interface InventoryEntry {
  id: string
  service: string
  responsibility?: string
  source?: string
  note?: string
  replacement?: string
  updatedAt?: string
}

/** GET /api/inventory — the recorded services plus the file's directory. */
export interface InventoryView {
  entries: InventoryEntry[]
  directory: string
}

/** The body of POST /api/inventory (add when id is blank, else edit in place). */
export interface InventoryUpsert {
  id?: string
  service: string
  responsibility?: string
  source?: string
  note?: string
  replacement?: string
}

/** The body of POST /api/knowledge/text (index a free-form note). */
export interface AddTextRequest {
  id?: string
  content: string
  scope: Scope
}

/** The body of POST /api/knowledge/query (a role-scoped retrieval). */
export interface QueryRequest {
  text: string
  roles?: string[]
  limit?: number
}

/** The body of POST /api/knowledge/upload (sent as multipart form fields). */
export interface UploadFields {
  type?: string
  scopeId?: string
  scopeRoles?: string
  ocrEngine?: string
}

/** GET /api/models */
export interface Models {
  embedding: string[]
  chat: string[]
  vision: string[]
  warning?: string
}

/** One expected reconstruction document. */
export interface ProgressDoc {
  name: string
  status: string
  why?: string
  bytes?: number
  /** Sub-documents when a catalog entry is expanded into a folder. */
  children?: string[]
}

/** GET /api/progress */
export interface Progress {
  outputDir: string
  documents: ProgressDoc[]
  present: number
  total: number
  /** Total sub-documents produced across every expanded catalog entry. */
  expanded?: number
}

/** One selectable AI tool in the prompt studio. */
export interface PromptTool {
  id: string
  label: string
  hint: string
  cli: string
  /** Official install/docs URL for the tool's CLI, shown as the safeguard. */
  install?: string
}

/** One togglable capability of the selected tool. */
export interface PromptFeature {
  id: string
  label: string
  detail: string
  snippet: string
  supported: boolean
}

/** One selectable analysis pre-text (a short, focused investigation brief). */
export interface PromptBrief {
  id: string
  label: string
  text: string
}

/** GET /api/prompt */
export interface PromptView {
  tool: string
  label: string
  cli: string
  template: string
  tools: PromptTool[]
  features: PromptFeature[]
  briefs: PromptBrief[]
}

/** The body of POST /api/prompt. */
export interface PromptSubmit {
  tool: string
  resolved: string
  queue?: boolean
  delaySeconds?: number
}

/** The body of POST /api/analyze. The reasoning effort and the RAG augmentation
 * for this run come from the "analyze" action's setting under "Map actions to
 * ways", not from the request. */
export interface AnalyzeRequest {
  engine: string
  model: string
  embeddingModel?: string
  prompt?: string
}

/** One comment recorded against a card (a reopen reason, with optional images). */
export interface RewriteComment {
  text: string
  images?: string[]
  at: string
}

/** One card on the rewrite Kanban. A curated migration has a target; a
 * user-created ticket has Custom and its own Title. */
export interface RewriteCard {
  id: string
  target?: string
  title?: string
  area?: string
  custom?: boolean
  note?: string
  agent?: string
  state?: string
  outDir?: string
  comments?: RewriteComment[]
  updated?: string
}

/** One Kanban column. */
export interface RewriteColumn {
  id: string
  title: string
  cards: RewriteCard[]
}

/** The rewrite board (stored as a project file). */
export interface RewriteBoard {
  project: string
  columns: RewriteColumn[]
}

/** One curated optimized target. */
export interface RewriteTarget {
  id: string
  label: string
  area: string
  language: string
  toolchain: string
  level: number
  parts: string[]
  strengths: string[]
  tradeoffs: string[]
  docs: string
}

/** The project's detected stack in one area. */
export interface RewriteSource {
  area: string
  stack: string
  tier: number
}

/** An offered (upgrade) target. */
export interface RewriteOffer {
  target: RewriteTarget
  reason: string
  upgrade: boolean
}

/** A target refused because the project already meets or beats it. */
export interface RewriteBlocked {
  target: RewriteTarget
  reason: string
}

/** One optional, non-rewrite gain offered under an improvement verdict. */
export interface RewriteImprovement {
  title: string
  area: string
  detail: string
  target?: RewriteTarget
}

/** The curated brain's single verdict for the project, derived from the facts. */
export interface RewriteRecommendation {
  verdict: 'rewrite' | 'improvement' | 'unknown'
  area?: string
  from?: string
  target?: RewriteTarget
  rationale: string
  alternatives: RewriteOffer[]
  improvements: RewriteImprovement[]
}

/** The whole offer set for a project, plus the recommendation the UI leads with. */
export interface RewriteSuggestion {
  source: RewriteSource[]
  offers: RewriteOffer[]
  blocked: RewriteBlocked[]
  recommendation: RewriteRecommendation
}

/** One entry in the plan of record. */
export interface RewritePlanEntry {
  id: string
  column: string
  title: string
  custom: boolean
  area?: string
  target: RewriteTarget
  note?: string
  agent?: string
  state?: string
  outDir?: string
  comments?: RewriteComment[]
  steps: string[]
}

/** One AI tool a card can be handed to. */
export interface RewriteAgent {
  id: string
  label: string
  present: boolean
}

/** GET /api/rewrite */
export interface RewriteView {
  suggestion: RewriteSuggestion
  catalog: RewriteTarget[]
  board: RewriteBoard
  plan: RewritePlanEntry[]
  agents: RewriteAgent[]
  defaultAgent: string
  /** True when creating a ticket would alter an unfinished plan. */
  ticketWarning: boolean
  columns: string[]
  /** Recorded third-party services and the replacement the user chose for each. */
  inventory?: InventoryEntry[]
}

/** The board + plan returned by every rewrite mutation. */
export interface RewriteMutation {
  board: RewriteBoard
  plan: RewritePlanEntry[]
}

/** POST /api/rewrite/tickets */
export interface RewriteTicketInput {
  title: string
  area?: string
  note?: string
}

/** POST /api/rewrite/tickets result — the new ticket's id plus the board. */
export interface RewriteTicketResult extends RewriteMutation {
  id: string
}

/** One image attached to a reopen (base64 or a data: URL). */
export interface RewriteImage {
  name: string
  data: string
}

/** POST /api/rewrite/cards/:id/reopen */
export interface RewriteReopenInput {
  comment: string
  images?: RewriteImage[]
}

/** One folder or file in a tool's skills tree. */
export interface SkillNode {
  name: string
  path: string
  dir: boolean
  size?: number
  children?: SkillNode[]
}

/** One selectable tool and whether the project uses it. */
export interface SkillToolView {
  id: string
  label: string
  directory: string
  present: boolean
  installed: boolean
}

/** GET /api/skills */
export interface SkillsView {
  tool: string
  label: string
  directory: string
  present: boolean
  tree: SkillNode[]
  tools: SkillToolView[]
}

/** GET /api/skills/:path */
export interface SkillFile {
  path: string
  tool: string
  editable: boolean
  content: string
}

/** The bare `{ ok: true }` acknowledgement. */
export interface OkResponse {
  ok: boolean
}
