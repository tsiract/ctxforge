<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { DocumentInfo, Facts, Progress, SetupStatus } from '../lib/types'
  import type { Component } from 'svelte'
  import Link from '../components/Link.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import { Button } from '$lib/components/ui/button'
  import * as Card from '$lib/components/ui/card'
  import * as Dialog from '$lib/components/ui/dialog'

  import FileStack from '@lucide/svelte/icons/file-stack'
  import Library from '@lucide/svelte/icons/library'
  import Gauge from '@lucide/svelte/icons/gauge'
  import PenLine from '@lucide/svelte/icons/pen-line'
  import Zap from '@lucide/svelte/icons/zap'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'

  let facts = $state<Facts | null>(null)
  let progress = $state<Progress | null>(null)
  let docs = $state<DocumentInfo[]>([])
  let setup = $state<SetupStatus | null>(null)
  let loading = $state(true)
  let initializing = $state(false)
  let initOpen = $state(false)

  async function load() {
    loading = true
    try {
      const [f, p, d, s] = await Promise.allSettled([api.facts(), api.progress(), api.documents(), api.setupStatus()])
      if (f.status === 'fulfilled') facts = f.value
      if (p.status === 'fulfilled') progress = p.value
      if (d.status === 'fulfilled') docs = d.value ?? []
      if (s.status === 'fulfilled') setup = s.value
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }

  void load()

  // Initialize runs the same server-side setup `ctxforge init` runs, so the
  // project ends up initialized exactly as it would from the terminal.
  async function initialize() {
    initializing = true
    try {
      setup = await api.initialize()
      initOpen = false
      app.toast(`Project initialized${setup.agent ? ` for ${setup.agent}` : ''}.`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      initializing = false
    }
  }

  let purpose = $derived(facts?.purpose ?? null)

  // The explanation lives in an (i) tooltip instead of a paragraph so the card
  // stays scannable.
  let languages = $derived(
    (facts?.languages ?? [])
      .slice()
      .sort((a, b) => b.count - a.count)
      .slice(0, 8)
  )
  let frameworks = $derived((facts?.frameworks ?? []).slice(0, 8))
  let doneCount = $derived((progress?.documents ?? []).filter((d) => d.status === 'present').length)
  let totalDocs = $derived((progress?.documents ?? []).length)
  let pct = $derived(totalDocs ? Math.round((doneCount / totalDocs) * 100) : 0)

  // The explanation lives in an (i) tooltip instead of a paragraph so the card
  // stays scannable.
  let purposeHint = $derived(
    purpose
      ? `Inferred with ${purpose.confidence} confidence.${purpose.reasons.length ? ` ${purpose.reasons.join(' ')}` : ''}`
      : 'No purpose could be inferred from the project yet.'
  )

  type JumpIcon = Component<{ class?: string }>
  const jumps: { href: string; label: string; hint: string; icon: JumpIcon }[] = [
    { href: '/knowledge', label: 'Knowledge base', hint: 'Upload files, connect your trackers', icon: Library },
    { href: '/progress', label: 'Progress & gaps', hint: 'What is documented, what is missing', icon: Gauge },
    { href: '/prompt', label: 'Prompt studio', hint: 'One prompt, every AI tool', icon: PenLine },
    { href: '/analyze', label: 'Analyze', hint: 'Pick a model and run the investigation', icon: Zap }
  ]
</script>

<div class="space-y-6">
  <header class="flex items-center gap-2">
    <h1 class="text-2xl font-semibold">Dashboard</h1>
    <InfoTooltip
      text="Facts, knowledge and reconstruction at a glance. Everything here is extracted from the project without running its code. Anything unknown is labelled unknown, never guessed."
    />
  </header>

  {#if setup && !setup.initialized}
    <div
      class="flex w-full flex-wrap items-center gap-3 rounded-xl border border-amber-400/30 bg-amber-400/5 px-4 py-3 text-sm"
    >
      <FileStack class="size-4 shrink-0 text-amber-500" />
      <span class="flex-1">
        This project isn't initialized yet — install the analysis skill and scaffold the config.
      </span>
      <Dialog.Root bind:open={initOpen}>
        <Dialog.Trigger>
          {#snippet child({ props })}
            <Button {...props} size="sm" class="shrink-0">Initialize now</Button>
          {/snippet}
        </Dialog.Trigger>
        <Dialog.Content class="sm:max-w-md">
          <Dialog.Title>Initialize this project</Dialog.Title>
          <Dialog.Description>
            Installs the <code class="text-foreground">ctxforge-analyze</code> skill into the detected AI tool and
            scaffolds <code class="text-foreground">ctxforge.config.json</code>. Identical to running
            <code class="text-foreground">ctxforge init</code> in the project.
          </Dialog.Description>
          <footer class="flex justify-end gap-2">
            <Dialog.Close>
              {#snippet child({ props })}
                <Button {...props} variant="outline">Cancel</Button>
              {/snippet}
            </Dialog.Close>
            <Button onclick={initialize} disabled={initializing}>
              {initializing ? 'Initializing…' : 'Initialize now'}
            </Button>
          </footer>
        </Dialog.Content>
      </Dialog.Root>
    </div>
  {/if}

  {#if loading}
    <Card.Root>
      <Card.Content class="p-6 text-muted-foreground">Loading project facts…</Card.Content>
    </Card.Root>
  {:else}
    <div class="space-y-4">
        <section class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <Card.Root>
            <Card.Content class="p-5">
              <div class="flex items-center gap-1.5 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                Purpose
                <InfoTooltip text={purposeHint} />
              </div>
              <div class="mt-2 text-2xl font-semibold capitalize">{purpose?.kind ?? 'unknown'}</div>
              <div class="mt-1 text-xs text-muted-foreground">confidence: {purpose?.confidence ?? 'unknown'}</div>
            </Card.Content>
          </Card.Root>

          <Card.Root>
            <Card.Content class="p-5">
              <div class="flex items-center gap-1.5 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                Files scanned
                <InfoTooltip text="Deterministic extraction only — the project's code is never executed." />
              </div>
              <div class="mt-2 text-2xl font-semibold">{facts?.totals?.files ?? 0}</div>
              <div class="mt-1 text-xs text-muted-foreground">
                {facts?.totals?.truncated ? 'scan truncated' : 'full scan'}
              </div>
            </Card.Content>
          </Card.Root>

          <Card.Root>
            <Card.Content class="p-5">
              <div class="flex items-center gap-1.5 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                Indexed documents
                <InfoTooltip
                  text="Documents in the RAG store. Each is chunked and embedded so retrieval can cite it."
                />
              </div>
              <div class="mt-2 text-2xl font-semibold">{docs.length}</div>
              <div class="mt-1 text-xs text-muted-foreground">
                {docs.reduce((a, d) => a + (d.chunks ?? 0), 0)} chunks
              </div>
            </Card.Content>
          </Card.Root>

          <Card.Root>
            <Card.Content class="p-5">
              <div class="flex items-center gap-1.5 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                Docs covered
                <InfoTooltip text="Reconstruction documents present out of the expected catalog." />
              </div>
              <div class="mt-2 text-2xl font-semibold">{pct}%</div>
              <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-muted">
                <div class="h-full rounded-full bg-brand-500 transition-all" style="width:{pct}%"></div>
              </div>
            </Card.Content>
          </Card.Root>
        </section>

        <Card.Root>
          <Card.Header>
            <Card.Title class="text-base">Jump back in</Card.Title>
            <Card.Description>Pick up where the investigation left off.</Card.Description>
          </Card.Header>
          <Card.Content class="grid gap-3 pt-0 sm:grid-cols-2">
            {#each jumps as j (j.href)}
              {@const JumpIcon = j.icon}
              <Link
                href={j.href}
                class="group flex items-start gap-3 rounded-lg border border-border p-4 transition-colors hover:border-brand-500/50 hover:bg-accent/40"
              >
                <JumpIcon class="mt-0.5 size-5 shrink-0 text-brand-500" />
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-1 font-medium">
                    {j.label}
                    <ArrowRight class="size-3.5 opacity-0 transition-opacity group-hover:opacity-60" />
                  </div>
                  <div class="text-xs text-muted-foreground">{j.hint}</div>
                </div>
              </Link>
            {/each}
          </Card.Content>
        </Card.Root>

      <div class="grid gap-4 lg:grid-cols-2">
        <Card.Root>
          <Card.Header>
            <Card.Title class="text-base">Languages</Card.Title>
            <Card.Description>{languages.length} detected, by file count.</Card.Description>
          </Card.Header>
          <Card.Content class="pt-0">
            {#if languages.length}
              <ul class="divide-y divide-border">
                {#each languages as l (l.name)}
                  <li class="flex items-center justify-between py-2 text-sm">
                    <span>{l.name}</span>
                    <span class="tabular-nums text-muted-foreground">{l.count}</span>
                  </li>
                {/each}
              </ul>
            {:else}
              <span class="text-sm text-muted-foreground">No language files detected.</span>
            {/if}
          </Card.Content>
        </Card.Root>

        <Card.Root>
          <Card.Header>
            <Card.Title class="text-base">Frameworks</Card.Title>
            <Card.Description>Declared in manifests that extraction could read.</Card.Description>
          </Card.Header>
          <Card.Content class="pt-0">
            {#if frameworks.length}
              <p class="text-sm leading-relaxed">{frameworks.map((f) => f.name).join(' · ')}</p>
            {:else}
              <span class="text-sm text-muted-foreground">No declared frameworks detected.</span>
            {/if}
          </Card.Content>
        </Card.Root>
      </div>
    </div>
  {/if}
</div>
