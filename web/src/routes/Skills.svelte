<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { renderMarkdown } from '../lib/markdown'
  import { untrack } from 'svelte'
  import { router, navigate } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import FilterChips from '../lib/components/FilterChips.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import type { SkillNode, SkillsView } from '../lib/types'

  // The skills editor is a window onto the project's real AI-tool directory,
  // not a ctxforge-owned copy. The tool is detected (or chosen via ?tool=) and
  // its whole skills folder is browsed, so a project's own skills sit beside
  // the ctxforge-analyze bundle. Nothing is stored inside ctxforge.
  let info = $state<SkillsView | null>(null)
  let content = $state('')
  let saved = $state('')
  let editable = $state(false)
  let loading = $state(true)
  let busy = $state(false)
  let deleteSkillOpen = $state(false)
  let expanded = $state<Record<string, boolean>>({})
  let newFile = $state('')
  let showNew = $state(false)
  let ta = $state<HTMLTextAreaElement | null>(null)

  // The chosen tool (?tool=), the open file (?file=) and the editor mode
  // (?mode=) all live in the URL, so every click that changes the view is
  // linkable and survives a hard refresh or back/forward.
  let tool = $derived(new SvelteURLSearchParams(router.search).get('tool') ?? '')

  const MODES = ['split', 'edit', 'preview']
  let mode = $derived.by(() => {
    const m = new SvelteURLSearchParams(router.search).get('mode') ?? 'split'
    return MODES.includes(m) ? m : 'split'
  })

  let selected = $derived(new SvelteURLSearchParams(router.search).get('file') ?? '')

  // Update one or more query params at once, dropping empty ones, and push a
  // history entry so back/forward works.
  function setParams(updates: Record<string, string | null>) {
    const p = new SvelteURLSearchParams(router.search)
    for (const [key, value] of Object.entries(updates)) {
      if (value === null || value === '') p.delete(key)
      else p.set(key, value)
    }
    const qs = p.toString()
    navigate('/skills' + (qs ? `?${qs}` : ''))
  }

  function setMode(m: string) {
    setParams({ mode: m === 'split' ? null : m })
  }

  let dirty = $derived(content !== saved)
  let preview = $derived(renderMarkdown(content))

  // Flatten the tree into rows, honouring which folders are expanded.
  let rows = $derived.by(() => {
    const out: { node: SkillNode; depth: number }[] = []
    const walk = (nodes: SkillNode[] | undefined, depth: number) => {
      for (const n of nodes ?? []) {
        out.push({ node: n, depth })
        if (n.dir && expanded[n.path]) walk(n.children, depth + 1)
      }
    }
    walk(info?.tree ?? [], 0)
    return out
  })

  async function loadList() {
    loading = true
    try {
      info = await api.skills(tool)
      const open: Record<string, boolean> = {}
      for (const n of info.tree ?? []) if (n.dir) open[n.path] = true
      // A deep link (?file=a/b/c.md) must expand every ancestor folder so the
      // selected row is actually rendered on a hard refresh. `untrack` keeps the
      // selection out of this effect's dependencies, so picking another file in
      // the tree does not reload the list or collapse what the user opened.
      const want = untrack(() => selected)
      const parts = want.split('/')
      let prefix = ''
      for (let i = 0; i < parts.length - 1; i++) {
        prefix = prefix ? `${prefix}/${parts[i]}` : parts[i]
        open[prefix] = true
      }
      expanded = open
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }

  // Reload the tree whenever the tool in the URL changes (including
  // back/forward); loadList() reads `tool` synchronously so it re-subscribes.
  $effect(() => {
    void loadList()
  })

  // Load the selected file whenever `?file=` changes. The guard drops a stale
  // response if the user has already moved on to another file.
  $effect(() => {
    const path = selected
    if (!path) {
      content = ''
      saved = ''
      editable = false
      return
    }
    void loadFile(path)
  })

  async function loadFile(path: string) {
    try {
      const doc = await api.skill(path, tool)
      if (selected !== path) return
      editable = !!doc.editable
      content = doc.content
      saved = doc.content
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  // The tool selector is the shared FilterChips: picking a tool writes ?tool=
  // and drops a stale ?file= in one place. `active` falls back to the detected
  // tool so the current choice is highlighted even before ?tool= is set.
  let toolOptions = $derived((info?.tools ?? []).map((t) => ({ value: t.id, label: t.label })))

  function toggle(node: SkillNode) {
    if (!node.dir) return
    expanded = { ...expanded, [node.path]: !expanded[node.path] }
  }

  // Picking a file records the selection in the URL (?file=) so it survives a
  // refresh and participates in browser history.
  function pickFile(path: string) {
    setParams({ file: path })
  }

  async function save() {
    if (!selected || !editable) return
    busy = true
    try {
      await api.saveSkill(selected, content, tool)
      saved = content
      await loadList()
      app.toast('Saved to ' + info!.directory, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function executeRemove() {
    if (!selected) return
    busy = true
    try {
      await api.deleteSkill(selected, tool)
      app.toast('Removed', 'success')
      setParams({ file: null })
      await loadList()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
      deleteSkillOpen = false
    }
  }

  function remove() {
    deleteSkillOpen = true
  }

  async function createFile() {
    let name = newFile.trim().replace(/^\/+/, '')
    if (!name) return
    if (!name.toLowerCase().endsWith('.md')) name += '.md'
    busy = true
    try {
      await api.saveSkill(name, `# ${name.replace(/\.md$/i, '')}\n`, tool)
      newFile = ''
      showNew = false
      await loadList()
      setParams({ file: name })
      app.toast('File created', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  function insert(before: string, after = '') {
    if (!ta) return
    const el = ta
    const start = el.selectionStart
    const end = el.selectionEnd
    const sel = content.slice(start, end)
    content = content.slice(0, start) + before + sel + after + content.slice(end)
    requestAnimationFrame(() => {
      el.focus()
      el.setSelectionRange(start + before.length, start + before.length + sel.length)
    })
  }

  const toolbar = [
    { label: 'H2', title: 'Heading 2', run: () => insert('## ') },
    { label: 'H3', title: 'Heading 3', run: () => insert('### ') },
    { label: 'B', title: 'Bold', run: () => insert('**', '**') },
    { label: 'I', title: 'Italic', run: () => insert('*', '*') },
    { label: '‹›', title: 'Inline code', run: () => insert('`', '`') },
    { label: '•', title: 'Bullet list', run: () => insert('- ') },
    { label: '1.', title: 'Numbered list', run: () => insert('1. ') },
    { label: '❝', title: 'Quote', run: () => insert('> ') },
    { label: '🔗', title: 'Link', run: () => insert('[', '](https://)') },
    { label: '{}', title: 'Code block', run: () => insert('```\n', '\n```') },
    { label: '—', title: 'Divider', run: () => insert('\n---\n') }
  ]

  function onKeydown(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      void save()
    }
  }
</script>

<div class="flex h-[calc(100vh-3rem)] flex-col gap-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Skills</h1>
      <InfoTooltip
        text="Browse and edit the skills in your tool's own directory. The ctxforge-analyze bundle is installed there by ctxforge init; any other skill the project has sits alongside it."
      />
    </div>
    {#if info?.directory}<span class="chip">📁 {info.directory}</span>{/if}
  </header>

  <!-- Tool selector: which CLI/IDE directory to browse (?tool=). -->
  <section class="card p-3">
    <FilterChips
      param="tool"
      base="/skills"
      label="Tool"
      options={toolOptions}
      active={tool || info?.tool || ''}
      clearParams={['file']}
    />
  </section>

  {#if info && !info.present}
    <div class="card callout-warn p-4 text-sm">
      This project has no <code class="rounded bg-[var(--surface-2)] px-1">{info.directory}</code> yet. Run
      <code class="rounded bg-[var(--surface-2)] px-1">ctxforge init</code>
      for {info.label} to install the bundle, then files appear here.
    </div>
  {/if}

  <div class="grid min-h-0 flex-1 gap-4 lg:grid-cols-[18rem_1fr]">
    <!-- Folder tree -->
    <aside class="card flex min-h-0 flex-col p-3">
      <div class="mb-2 flex items-center justify-between px-1">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Files</span>
        <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => (showNew = !showNew)} disabled={!info?.present}>
          + New
        </button>
      </div>
      {#if showNew}
        <div class="mb-2 space-y-2 px-1">
          <input
            class="field text-sm"
            bind:value={newFile}
            placeholder="ctxforge-analyze/notes.md"
            onkeydown={(e) => e.key === 'Enter' && createFile()}
          />
          <button
            class="btn btn-primary w-full justify-center text-xs"
            onclick={createFile}
            disabled={busy || !newFile.trim()}
          >
            Create
          </button>
        </div>
      {/if}
      <div class="min-h-0 flex-1 overflow-y-auto">
        {#if loading}
          <p class="p-2 text-sm text-slate-400">Loading…</p>
        {:else if rows.length === 0}
          <p class="p-2 text-sm text-slate-400">No skills found.</p>
        {:else}
          {#each rows as row (row.node.path)}
            <button
              class="flex w-full items-center gap-1 rounded-lg py-1.5 pr-2 text-left text-sm transition {row.node
                .path === selected
                ? 'bg-[var(--nav-hover)] text-brand-600 dark:text-white'
                : 'hover:bg-[var(--nav-hover)]'}"
              style="padding-left:{0.5 + row.depth * 0.9}rem"
              onclick={() => (row.node.dir ? toggle(row.node) : pickFile(row.node.path))}
            >
              <span class="w-4 shrink-0 text-center text-xs text-slate-400">
                {row.node.dir ? (expanded[row.node.path] ? '▾' : '▸') : '·'}
              </span>
              <span class="min-w-0 flex-1 truncate">{row.node.name}</span>
            </button>
          {/each}
        {/if}
      </div>
    </aside>

    <!-- Editor -->
    <section class="card flex min-h-0 flex-col">
      {#if !selected}
        <div class="grid flex-1 place-items-center text-sm text-slate-400">Select a file to edit.</div>
      {:else}
        <div class="flex flex-wrap items-center gap-2 border-b border-[var(--border)] p-3">
          <span class="min-w-0 flex-1 truncate font-medium">{selected}</span>
          {#if !editable}<span class="chip chip-warn">read-only</span>{/if}
          {#if dirty}<span class="chip chip-warn">unsaved</span>{/if}
          <div class="seg">
            <button aria-pressed={mode === 'edit'} onclick={() => setMode('edit')}>Edit</button>
            <button aria-pressed={mode === 'split'} onclick={() => setMode('split')}>Split</button>
            <button aria-pressed={mode === 'preview'} onclick={() => setMode('preview')}>Preview</button>
          </div>
          <button class="btn btn-primary text-xs" onclick={save} disabled={busy || !dirty || !editable}>
            {busy ? 'Saving…' : 'Save'}
          </button>
          <button class="btn btn-danger text-xs" onclick={remove} disabled={busy}>Delete</button>
        </div>

        {#if editable}
          <div class="flex flex-wrap items-center gap-1 border-b border-[var(--border)] px-3 py-2">
            {#each toolbar as t (t.label)}
              <button
                class="btn btn-ghost px-2 py-1 text-xs"
                title={t.title}
                onclick={t.run}
                disabled={mode === 'preview'}
              >
                {t.label}
              </button>
            {/each}
          </div>
        {/if}

        <div class="grid min-h-0 flex-1 {mode === 'split' ? 'md:grid-cols-2' : ''}">
          {#if mode !== 'preview'}
            <textarea
              bind:this={ta}
              class="min-h-0 h-full w-full resize-none border-0 bg-transparent p-4 font-mono text-sm leading-relaxed outline-none"
              bind:value={content}
              onkeydown={onKeydown}
              readonly={!editable}
              spellcheck="false"></textarea>
          {/if}
          {#if mode !== 'edit'}
            <div
              class="min-h-0 h-full overflow-y-auto border-[var(--border)] p-4 {mode === 'split' ? 'md:border-l' : ''}"
            >
              <!-- eslint-disable-next-line svelte/no-at-html-tags -- renderMarkdown() escapes all HTML -->
              <article class="md">{@html preview}</article>
            </div>
          {/if}
        </div>
      {/if}
    </section>
  </div>
</div>

<ConfigSheet
  bind:open={deleteSkillOpen}
  title="Delete Skill"
  description={`Are you sure you want to delete ${selected}?`}
>
  {#snippet icon()}<Trash2 class="size-4" />{/snippet}

  <div class="text-sm text-slate-400">
    <p>This will permanently delete the file from the disk. This action cannot be undone.</p>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1" onclick={() => (deleteSkillOpen = false)}>Cancel</button>
    <button class="btn btn-danger flex-1" onclick={executeRemove}>Delete</button>
  {/snippet}
</ConfigSheet>
