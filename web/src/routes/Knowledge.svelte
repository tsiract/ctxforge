<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { navigate } from '../lib/router.svelte'
  import type { DocumentInfo, Hit } from '../lib/types'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import Trash2 from '@lucide/svelte/icons/trash-2'

  // The server may return either a flat hit or one nesting the chunk; the
  // markup reads both, so the local type mirrors that defensively.
  interface SearchHit extends Hit {
    id?: string
    chunk?: { id?: string; document_id?: string; content?: string }
  }

  interface KnowledgeSettings {
    ocrEngine: string
    ocrModel: string
    plainOcrReady: boolean
    plainOcrNote: string
    cloudOcrReady: boolean
    ocrCloudUrl: string
    ocrCloudModel: string
    hasOcrCloudKey: boolean
    chatModel: string
  }

  let docs = $state<DocumentInfo[]>([])
  let loading = $state(true)
  let dragging = $state(false)
  let progress = $state(0)
  let uploading = $state(false)

  // scope inputs shared by upload + note
  let scopeId = $state('default')
  let scopeRoles = $state('')
  let fileType = $state('auto')

  // upload wizard
  let staged = $state<File[]>([])
  let ocrEngine = $state('plain')
  let delivery = $state('index') // index | queue | send

  // note editor
  let noteTitle = $state('')
  let noteBody = $state('')

  // query
  let queryText = $state('')
  let queryRoles = $state('')
  let hits = $state<SearchHit[] | null>(null)
  let querying = $state(false)

  // Document deletion confirmation
  let deleteDocId = $state<string | null>(null)
  let deleteDocOpen = $state(false)

  function confirmRemove(id: string) {
    deleteDocId = id
    deleteDocOpen = true
  }

  async function executeRemove() {
    if (!deleteDocId) return
    const id = deleteDocId
    try {
      await api.deleteDocument(id)
      docs = docs.filter((d) => d.id !== id)
      app.toast('Removed', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      deleteDocId = null
      deleteDocOpen = false
    }
  }

  let settings = $state<KnowledgeSettings>({
    ocrEngine: 'plain',
    ocrModel: '',
    plainOcrReady: true,
    plainOcrNote: '',
    cloudOcrReady: false,
    ocrCloudUrl: '',
    ocrCloudModel: '',
    hasOcrCloudKey: false,
    chatModel: ''
  })

  let hasImage = $derived(staged.some((f) => typeOf(f.name) === 'image'))
  let step = $derived(staged.length === 0 ? 1 : 2)

  async function load() {
    loading = true
    try {
      const [d, s] = await Promise.all([api.documents(), api.settings()])
      docs = d ?? []
      settings = s
      if (!ocrEngine) ocrEngine = s.ocrEngine ?? 'plain'
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  function scope() {
    return {
      id: scopeId.trim() || 'default',
      roles: scopeRoles
        .split(',')
        .map((r) => r.trim())
        .filter(Boolean)
    }
  }

  function typeOf(name: string) {
    const ext = name.slice(name.lastIndexOf('.')).toLowerCase()
    if (ext === '.pdf') return 'pdf'
    if (['.png', '.jpg', '.jpeg', '.gif', '.webp', '.bmp'].includes(ext)) return 'image'
    return 'text'
  }

  function detectType(name: string) {
    return fileType !== 'auto' ? fileType : typeOf(name)
  }

  function stageFiles(fileList: FileList | null) {
    if (!fileList?.length) return
    staged = [...staged, ...Array.from(fileList)]
  }

  function onDrop(event: DragEvent) {
    event.preventDefault()
    dragging = false
    stageFiles(event.dataTransfer!.files)
  }

  function removeStaged(i: number) {
    staged = staged.filter((_, idx) => idx !== i)
  }

  async function processFiles() {
    if (!staged.length) return
    if (delivery === 'send' && !settings.chatModel) {
      app.toast('Configure a chat model before sending now', 'error')
      return
    }
    uploading = true
    try {
      for (const file of staged) {
        const form = new FormData()
        form.append('file', file)
        form.append('type', detectType(file.name))
        form.append('scopeId', scope().id)
        form.append('scopeRoles', scope().roles.join(','))
        form.append('ocrEngine', ocrEngine)
        form.append('disposition', delivery === 'index' ? '' : delivery)
        progress = 0
        const res = await api.upload(form, (p) => (progress = p))
        const verb = delivery === 'send' ? 'Sent' : delivery === 'queue' ? 'Queued' : 'Indexed'
        app.toast(`${verb} ${file.name}`, 'success')
        void res
      }
      staged = []
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      uploading = false
      progress = 0
    }
  }

  async function addNote() {
    if (!noteBody.trim()) return
    try {
      await api.addText({ id: noteTitle.trim() || `note-${Date.now()}`, content: noteBody, scope: scope() })
      noteTitle = ''
      noteBody = ''
      app.toast('Note indexed', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  async function remove(id: string) {
    confirmRemove(id)
  }

  async function runQuery() {
    if (!queryText.trim()) return
    querying = true
    try {
      hits = await api.query({
        text: queryText,
        roles: queryRoles
          .split(',')
          .map((r) => r.trim())
          .filter(Boolean),
        limit: 8
      })
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      querying = false
    }
  }

  const typeIcon: Record<string, string> = { text: '≡', pdf: '▤', image: '▨', jira: '◆', confluence: '◇' }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Knowledge base</h1>
      <InfoTooltip text="Upload files, add notes and search everything with role-aware retrieval." />
    </div>
    <span class="chip">{docs.length} documents</span>
  </header>

  <!-- Scope -->
  <section class="card p-5">
    <h2 class="mb-4 font-semibold">Scope & Context</h2>
    <div class="grid gap-4 md:grid-cols-3">
      <label class="space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Scope ID <span class="text-danger">*</span></span>
        <input class="field" bind:value={scopeId} placeholder="default" />
      </label>
      <label class="space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Roles</span>
        <input class="field" bind:value={scopeRoles} placeholder="e.g. admin, reader (blank = public)" />
      </label>
      <label class="space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">File type</span>
        <select class="field" bind:value={fileType}>
          <option value="auto">Auto detect</option>
          <option value="text">Text</option>
          <option value="pdf">PDF</option>
          <option value="image">Image (OCR)</option>
        </select>
      </label>
    </div>
  </section>

  <section class="grid gap-4 lg:grid-cols-2">
    <!-- Upload wizard -->
    <div class="card space-y-4 p-5">
      <h2 class="font-semibold">Upload</h2>

      <!-- Step 1 -->
      <div class="space-y-2">
        <div class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-slate-400">
          <span class="grid h-5 w-5 place-items-center rounded-full bg-brand-500/20 text-[11px]">1</span>
          Add files
        </div>
        <label
          class="flex cursor-pointer flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed p-6 text-center transition {dragging
            ? 'border-brand-500 bg-brand-500/10'
            : 'border-slate-600/60 hover:border-brand-500/60'}"
          ondragover={(e) => {
            e.preventDefault()
            dragging = true
          }}
          ondragleave={() => (dragging = false)}
          ondrop={onDrop}
        >
          <input
            type="file"
            class="hidden"
            multiple
            accept=".txt,.md,.json,.csv,.pdf,.png,.jpg,.jpeg,.gif,.webp"
            onchange={(e) => stageFiles(e.currentTarget.files)}
          />
          <span class="text-3xl">⬆</span>
          <span class="font-medium">Drop files or click to browse</span>
          <span class="text-xs text-slate-400">Text, Markdown, PDF and images</span>
        </label>

        {#if staged.length}
          <ul class="space-y-1">
            {#each staged as f, i (f.name + i)}
              <li
                class="flex items-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-sm"
              >
                <span>{typeIcon[detectType(f.name)] ?? '•'}</span>
                <span class="min-w-0 flex-1 truncate">{f.name}</span>
                <button class="text-slate-400 hover:text-danger" onclick={() => removeStaged(i)} aria-label="Remove">
                  ✕
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </div>

      <!-- Step 2 -->
      {#if step >= 2}
        <div class="space-y-2">
          <div class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-slate-400">
            <span class="grid h-5 w-5 place-items-center rounded-full bg-brand-500/20 text-[11px]">2</span>
            Image handling {hasImage ? '' : '(only affects images)'}
          </div>
          <div class="grid gap-2 sm:grid-cols-3">
            <button
              type="button"
              class="card p-3 text-left text-sm transition {ocrEngine === 'plain'
                ? 'ring-2 ring-brand-500'
                : 'hover:border-brand-500/40'}"
              onclick={() => (ocrEngine = 'plain')}
            >
              <div class="flex items-center justify-between">
                <span class="font-medium">Image to text</span>
                {#if settings.plainOcrReady}<span class="chip chip-success !px-2 !py-0 text-[10px]">ready</span>{/if}
              </div>
              <p class="mt-1 text-xs text-slate-400">Local OCR — extracts literal text only.</p>
            </button>
            <button
              type="button"
              class="card p-3 text-left text-sm transition {ocrEngine === 'vision'
                ? 'ring-2 ring-brand-500'
                : 'hover:border-brand-500/40'}"
              onclick={() => (ocrEngine = 'vision')}
            >
              <span class="font-medium">Vision model</span>
              <p class="mt-1 text-xs text-slate-400">
                Describes layout &amp; UI using {settings.ocrModel || 'the configured model'}.
              </p>
            </button>
            <button
              type="button"
              class="card p-3 text-left text-sm transition {ocrEngine === 'cloud'
                ? 'ring-2 ring-brand-500'
                : 'hover:border-brand-500/40'}"
              onclick={() => (ocrEngine = 'cloud')}
            >
              <div class="flex items-center justify-between">
                <span class="font-medium">Paid vision service</span>
                {#if settings.cloudOcrReady}<span class="chip chip-success !px-2 !py-0 text-[10px]">ready</span>{/if}
              </div>
              <p class="mt-1 text-xs text-slate-400">
                Sends the image to a cloud vision API ({settings.ocrCloudModel || 'configure in Settings'}).
              </p>
            </button>
          </div>
          {#if ocrEngine === 'plain'}
            <p class="rounded-lg border callout-warn p-2.5 text-xs text-slate-300">
              {settings.plainOcrNote ||
                'Image-to-text only. Good for reading literal text, but it cannot explain how a UI looks. Use the vision model for that.'}
            </p>
          {:else if ocrEngine === 'cloud'}
            <p class="rounded-lg border callout-warn p-2.5 text-xs text-slate-300">
              The image is sent to the paid service you configured in Settings. Only use this for content you are
              allowed to share; configure the URL, key and model there first.
            </p>
          {/if}
        </div>
      {/if}

      <!-- Step 3 -->
      {#if step >= 2}
        <div class="space-y-2">
          <div class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-slate-400">
            <span class="grid h-5 w-5 place-items-center rounded-full bg-brand-500/20 text-[11px]">3</span>
            What to do with it
          </div>
          <div class="grid gap-2 sm:grid-cols-3">
            <button
              type="button"
              class="btn btn-ghost justify-center {delivery === 'index' ? 'ring-2 ring-brand-500' : ''}"
              onclick={() => (delivery = 'index')}
            >
              Index only
            </button>
            <button
              type="button"
              class="btn btn-ghost justify-center {delivery === 'queue' ? 'ring-2 ring-brand-500' : ''}"
              onclick={() => (delivery = 'queue')}
            >
              Queue (2h)
            </button>
            <button
              type="button"
              class="btn btn-ghost justify-center {delivery === 'send' ? 'ring-2 ring-brand-500' : ''}"
              onclick={() => (delivery = 'send')}
              disabled={!settings.chatModel}
            >
              Send now
            </button>
          </div>
          {#if delivery !== 'index'}
            <p class="text-xs text-slate-400">
              Adds a queued question to
              <button class="text-brand-500 underline" onclick={() => navigate('/questions')}>
                Questions remaining
              </button>.
              {#if delivery === 'send'}
                It is submitted to the AI immediately.{:else}
                It submits automatically after 2 hours.{/if}
            </p>
          {/if}
          {#if !settings.chatModel}
            <p class="text-xs text-slate-500">Set a chat model in Settings to enable “Send now”.</p>
          {/if}
        </div>
      {/if}

      {#if uploading}
        <div>
          <div class="h-1.5 overflow-hidden rounded-full bg-slate-700">
            <div class="h-full rounded-full bg-brand-500 transition-all" style="width:{progress}%"></div>
          </div>
          <div class="mt-1 text-xs text-slate-400">Processing… {progress}%</div>
        </div>
      {/if}

      <button
        class="btn btn-primary w-full justify-center"
        onclick={processFiles}
        disabled={uploading || staged.length === 0}
      >
        {#if delivery === 'send'}Send now{:else if delivery === 'queue'}Queue for submission{:else}Upload &amp; index{/if}
        {staged.length ? ` (${staged.length})` : ''}
      </button>
    </div>

    <!-- Note -->
    <div class="card p-5">
      <h2 class="mb-3 font-semibold">Add a note</h2>
      <div class="space-y-3">
        <input class="field" bind:value={noteTitle} placeholder="Note title (optional)" />
        <textarea
          class="field h-32 resize-none"
          bind:value={noteBody}
          placeholder="Paste requirements, decisions or any text to make searchable…"></textarea>
        <button class="btn btn-primary" onclick={addNote} disabled={!noteBody.trim()}>Index note</button>
      </div>
    </div>
  </section>

  <!-- Documents -->
  <section class="card p-5">
    <h2 class="mb-3 font-semibold">Indexed documents</h2>
    {#if loading}
      <p class="text-sm text-slate-400">Loading…</p>
    {:else if docs.length === 0}
      <p class="text-sm text-slate-400">Nothing indexed yet. Upload a file or add a note above.</p>
    {:else}
      <ul class="divide-y divide-[var(--border)]">
        {#each docs as doc (doc.id)}
          <li class="flex items-center gap-3 py-3">
            <span class="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-[var(--surface-2)]">
              {typeIcon[doc.type] ?? '•'}
            </span>
            <div class="min-w-0 flex-1">
              <div class="truncate font-medium">{doc.id}</div>
              <div class="truncate text-xs text-slate-400">
                {doc.type} · {doc.chunks} chunks
                {#if doc.scope?.id}
                  · scope: {doc.scope.id}{/if}
                {#if doc.scope?.roles?.length}
                  · roles: {doc.scope.roles.join(', ')}{/if}
              </div>
            </div>
            <button class="btn btn-ghost text-xs" onclick={() => confirmRemove(doc.id)}>Delete</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <!-- Query -->
  <section class="card p-5">
    <h2 class="mb-3 font-semibold">Search</h2>
    <div class="flex flex-col gap-3 sm:flex-row">
      <input
        class="field"
        bind:value={queryText}
        placeholder="Ask the knowledge base…"
        onkeydown={(e) => e.key === 'Enter' && runQuery()}
      />
      <input class="field sm:max-w-[200px]" bind:value={queryRoles} placeholder="roles" />
      <button class="btn btn-primary whitespace-nowrap" onclick={runQuery} disabled={querying || !queryText.trim()}>
        {querying ? 'Searching…' : 'Search'}
      </button>
    </div>
    {#if hits}
      <div class="mt-4 space-y-3">
        {#if hits.length === 0}
          <p class="text-sm text-slate-400">No matching chunks for the given roles.</p>
        {/if}
        {#each hits as hit (hit.chunk?.id ?? hit.id)}
          <div class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-3">
            <div class="mb-1 flex items-center justify-between text-xs text-slate-400">
              <span>{hit.chunk?.document_id ?? hit.document_id}</span>
              <span>{((hit.score ?? 0) * 100).toFixed(1)}%</span>
            </div>
            <p class="whitespace-pre-wrap text-sm text-slate-200">{hit.chunk?.content ?? hit.content}</p>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

<ConfigSheet
  bind:open={deleteDocOpen}
  title="Delete Document"
  description="Are you sure you want to remove this document from the knowledge base?"
>
  {#snippet icon()}<Trash2 class="size-4" />{/snippet}
  
  <div class="text-sm text-slate-400">
    <p>This will permanently delete the document and its chunks from the vector store. This action cannot be undone.</p>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1" onclick={() => (deleteDocOpen = false)}>Cancel</button>
    <button class="btn btn-danger flex-1" onclick={executeRemove}>Delete</button>
  {/snippet}
</ConfigSheet>
