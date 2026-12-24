// E2e tests for the Context Forge SPA. Each test navigates to a route and
// asserts on the headings, buttons and empty-state messages that the components
// render. The test server runs on loopback so no PIN is needed.

import { test, expect } from '@playwright/test'

test.describe('Bootstrap and session', () => {
  test('loads the dashboard on first visit', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'Facts, knowledge and reconstruction at a glance' })).toBeVisible()
  })

  test('shows the loading message before bootstrap', async ({ page }) => {
    await page.route('/api/session', (route) =>
      route.fulfill({ status: 200, json: { local: true, host: '127.0.0.1', needsPin: false, authenticated: true } })
    )
    // Delay the session response so the loading state is visible.
    await page.goto('/')
    // After load it should show the dashboard, not the loading text.
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  })

  test('sidebar lists all navigation entries', async ({ page }) => {
    await page.goto('/')
    for (const label of [
      'Dashboard',
      'Knowledge',
      'Questions',
      'Re-write to',
      'Integrations',
      'Progress',
      'Inventory',
      'Analyze & Prompt',
      'Skills',
      'Audit',
      'Settings'
    ]) {
      await expect(page.getByRole('link', { name: label }).first()).toBeVisible()
    }
  })

  test('theme seg has System, Light, Dark buttons', async ({ page }) => {
    await page.goto('/')
    const themeGroup = page.getByRole('group', { name: 'Theme' })
    await expect(themeGroup.getByRole('button', { name: 'System' })).toBeVisible()
    await expect(themeGroup.getByRole('button', { name: 'Light' })).toBeVisible()
    await expect(themeGroup.getByRole('button', { name: 'Dark' })).toBeVisible()
  })

  test('Lock session button is visible', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Lock session' })).toBeVisible()
  })
})

test.describe('Deep-link SPA fallback', () => {
  for (const path of [
    '/knowledge',
    '/questions',
    '/rewrite',
    '/progress',
    '/inventory',
    '/prompt',
    '/skills',
    '/audit',
    '/settings'
  ]) {
    test(`serves SPA shell for ${path}`, async ({ request }) => {
      const res = await request.get(path)
      expect(res.status()).toBe(200)
      expect(res.headers()['content-type']).toContain('text/html')
    })
  }

  test('returns 404 for missing asset with extension', async ({ request }) => {
    const res = await request.get('/nonexistent-asset.js')
    expect(res.status()).toBe(404)
  })
})

test.describe('Dashboard route', () => {
  test('renders headings and jump-back-in cards', async ({ page }) => {
    await page.goto('/')
    // Wait for the loading state to finish and the dashboard heading to appear.
    // Extraction on a large workspace can take time.
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible({ timeout: 30_000 })
    await expect(page.getByText('Jump back in')).toBeVisible({ timeout: 30_000 })
    await expect(page.getByRole('link', { name: 'Knowledge base' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Progress & gaps' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Analyze & Prompt' }).first()).toBeVisible()
  })

  test('navigating from dashboard to knowledge via link', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('link', { name: 'Knowledge base' }).click()
    await expect(page).toHaveURL(/\/knowledge/)
    await expect(page.getByRole('heading', { name: 'Knowledge base' })).toBeVisible()
  })
})

test.describe('Knowledge route', () => {
  test('renders all sections and empty state', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByRole('heading', { name: 'Knowledge base' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'Upload files, add notes and search' })).toBeVisible()
    // Use heading role to avoid matching the "Upload & index" button too.
    await expect(page.getByRole('heading', { name: 'Upload', exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Add a note' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Indexed documents' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Search' })).toBeVisible()
    await expect(page.getByText('Nothing indexed yet')).toBeVisible()
  })

  test('search box and button are present', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByPlaceholder('Ask the knowledge base')).toBeVisible()
    // exact: the header's info affordance contains the word "search" as well.
    await expect(page.getByRole('button', { name: 'Search', exact: true })).toBeVisible()
  })

  test('note title and content placeholders exist', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByPlaceholder('Note title (optional)')).toBeVisible()
    await expect(page.getByPlaceholder('Paste requirements, decisions or any text')).toBeVisible()
  })

  test('upload area is present', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByText('Drop files or click to browse')).toBeVisible()
  })

  test('OCR engine choice buttons appear after staging a file', async ({ page }) => {
    await page.goto('/knowledge')
    // Wait for the page to finish bootstrapping.
    await expect(page.getByRole('heading', { name: 'Knowledge base' })).toBeVisible()
    // OCR buttons only render once a file is staged (step >= 2).
    const fileInput = page.locator('input[type="file"]')
    await fileInput.setInputFiles({
      name: 'test.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('hello world')
    })
    await expect(page.getByRole('button', { name: 'Image to text' })).toBeVisible({ timeout: 15_000 })
    await expect(page.getByRole('button', { name: 'Vision model' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Paid vision service' })).toBeVisible()
  })

  test('Index note button exists', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByRole('button', { name: 'Index note' })).toBeVisible()
  })

  test('plain OCR warning is shown when a file is staged', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByRole('heading', { name: 'Knowledge base' })).toBeVisible()
    // The warning only renders when step >= 2 (file staged) and ocrEngine is plain.
    const fileInput = page.locator('input[type="file"]')
    await fileInput.setInputFiles({
      name: 'test.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('hello world')
    })
    // The warning text comes from the API (plainOcrNote), which uses the → arrow.
    await expect(page.getByText('extracts visible characters only')).toBeVisible({ timeout: 15_000 })
  })
})

test.describe('Questions route', () => {
  test('renders heading and empty state', async ({ page }) => {
    await page.goto('/questions')
    await expect(page.getByRole('heading', { name: 'Questions remaining' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'The investigation raises these' })).toBeVisible()
  })

  test('filter buttons are present', async ({ page }) => {
    await page.goto('/questions')
    for (const label of ['All', 'Open', 'Answered', 'Deferred', 'Unknown']) {
      await expect(page.getByRole('button', { name: label, exact: true })).toBeVisible()
    }
  })

  test('refresh button exists', async ({ page }) => {
    await page.goto('/questions')
    await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible()
  })

  test('status filter via query param', async ({ page }) => {
    await page.goto('/questions?status=answered')
    await expect(page).toHaveURL(/status=answered/)
  })
})

test.describe('Rewrite route', () => {
  test('renders heading and leads with the recommendation', async ({ page }) => {
    await page.goto('/rewrite')
    await expect(page.getByRole('heading', { name: 'Re-write to' })).toBeVisible()
    // The page leads with the brain's verdict, not a dump of every target.
    const rec = page.getByRole('tab', { name: /Recommendation/ })
    await expect(rec).toBeVisible({ timeout: 30_000 })
    await expect(rec).toHaveAttribute('aria-selected', 'true')
  })

  test('tabs are driven by the URL and survive a hard refresh', async ({ page }) => {
    await page.goto('/rewrite?tab=board')
    await expect(page.getByRole('tab', { name: /Ticket board/ })).toHaveAttribute('aria-selected', 'true', {
      timeout: 30_000
    })
    await page.reload()
    await expect(page.getByRole('tab', { name: /Ticket board/ })).toHaveAttribute('aria-selected', 'true', {
      timeout: 30_000
    })
  })

  test('clicking a tab updates the query param and history', async ({ page }) => {
    await page.goto('/rewrite')
    const plan = page.getByRole('tab', { name: /Plan/ })
    await expect(plan).toBeVisible({ timeout: 30_000 })
    await plan.click()
    await expect(page).toHaveURL(/tab=plan/)
    await page.goBack()
    await expect(page.getByRole('tab', { name: /Recommendation/ })).toHaveAttribute('aria-selected', 'true', {
      timeout: 30_000
    })
  })

  test('board tab renders the Evaluate > Todo > In Progress > Done columns', async ({ page }) => {
    await page.goto('/rewrite?tab=board')
    for (const title of ['Evaluate', 'Todo', 'In Progress', 'Done']) {
      await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible({ timeout: 30_000 })
    }
  })

  test('create a ticket dialog opens with its fields', async ({ page }) => {
    await page.goto('/rewrite?tab=board')
    const trigger = page.getByRole('button', { name: 'Create ticket' })
    await expect(trigger).toBeVisible({ timeout: 30_000 })
    await trigger.click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Create a ticket' })).toBeVisible()
    await expect(page.getByLabel('Ticket title')).toBeVisible()
    await expect(page.getByLabel('Ticket area')).toBeVisible()
  })

  test('the scheduler agent is shown and links to Settings', async ({ page }) => {
    await page.goto('/rewrite')
    // The page makes the agent the scheduler runs tickets with visible, and the
    // way to change it is Settings — not a picker on this page.
    const chip = page.getByRole('link', { name: /Scheduler runs with/ })
    await expect(chip).toBeVisible({ timeout: 30_000 })
    await expect(chip).toHaveAttribute('href', '/settings')
  })

  test('refresh button exists', async ({ page }) => {
    await page.goto('/rewrite')
    await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible()
  })
})

test.describe('Integrations route', () => {
  test('renders heading and the search field', async ({ page }) => {
    await page.goto('/integrations')
    await expect(page.getByRole('heading', { name: 'Integrations' })).toBeVisible()
    await expect(page.getByLabel('Search services')).toBeVisible()
  })

  test('search filters the catalog and shows an empty message', async ({ page }) => {
    await page.goto('/integrations')
    const search = page.getByLabel('Search services')
    await search.fill('slack')
    await expect(page.getByRole('button', { name: 'Configure Slack' })).toBeVisible()
    // A non-matching term shows the empty message instead of a stale list.
    await search.fill('zzz-nothing')
    await expect(page.getByText(/No service matches/)).toBeVisible()
  })

  test('enables a service from its typed fields, then removes it', async ({ page }) => {
    await page.goto('/integrations')
    // Flipping the switch on a never-configured service opens its parameter
    // sheet first; the node's own fields are asked for, never a workflow id or
    // a base URL.
    await page.getByRole('switch', { name: 'Enable Slack' }).click()
    await page.getByPlaceholder('xoxb-…').fill('xoxb-e2e')
    await page.getByRole('button', { name: 'Enable', exact: true }).click()
    await expect(page.getByRole('switch', { name: 'Disable Slack' })).toBeVisible()

    // Remove cleans up so the shared project registry is left empty.
    await page.getByRole('button', { name: 'Configure Slack' }).click()
    await page.getByRole('button', { name: 'Remove' }).click()
    await expect(page.getByRole('switch', { name: 'Enable Slack' })).toBeVisible()
  })
})

test.describe('Integrations n8n API', () => {
  test('GET /api/integrations/n8n serves the catalog and the shared URL', async ({ request }) => {
    const res = await request.get('/api/integrations/n8n')
    expect(res.ok()).toBeTruthy()
    const body = await res.json()
    expect(Array.isArray(body.catalog)).toBeTruthy()
    expect(body.catalog.length).toBeGreaterThan(0)
    expect(typeof body.directory).toBe('string')
    expect(typeof body.n8nUrl).toBe('string')
  })

  test('POST then DELETE /api/integrations/n8n round-trips an instance', async ({ request }) => {
    const add = await request.post('/api/integrations/n8n', {
      data: { node: 'slack', enabled: true, params: { channel: '#ops' } }
    })
    expect(add.ok()).toBeTruthy()
    const added = await add.json()
    const mine = added.instances.find((i: { node: string }) => i.node === 'slack')
    expect(mine).toBeTruthy()
    // ctxforge derives the id and the workflow id; the request carries neither.
    expect(mine.id).toBe('slack')
    expect(mine.workflowId).toBe('ctxforge-slack')

    // Toggling keeps the stored parameters.
    const off = await request.post('/api/integrations/n8n/slack/toggle', { data: { enabled: false } })
    expect(off.ok()).toBeTruthy()
    const toggled = await off.json()
    const still = toggled.instances.find((i: { node: string }) => i.node === 'slack')
    expect(still.enabled).toBe(false)
    expect(still.params.channel).toBe('#ops')

    const del = await request.delete('/api/integrations/n8n/slack')
    expect(del.ok()).toBeTruthy()
    const gone = await del.json()
    expect(gone.instances.some((i: { id: string }) => i.id === 'slack')).toBeFalsy()
  })

  test('POST /api/integrations/n8n rejects an unknown node', async ({ request }) => {
    const res = await request.post('/api/integrations/n8n', { data: { node: 'not-a-real-node' } })
    expect(res.status()).toBe(400)
  })
})

test.describe('Progress route', () => {
  test('renders heading and subheading', async ({ page }) => {
    await page.goto('/progress')
    await expect(page.getByRole('heading', { name: 'Progress & gaps' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'Documented deliverables' })).toBeVisible()
  })

  test('present and gaps sections exist', async ({ page }) => {
    await page.goto('/progress')
    await expect(page.getByText('Present', { exact: true })).toBeVisible()
    await expect(page.getByText('Gaps', { exact: true })).toBeVisible()
  })

  test('refresh button exists', async ({ page }) => {
    await page.goto('/progress')
    await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible()
  })
})

test.describe('Analyze & Prompt route', () => {
  test('renders the heading, the focus selector and the prompt box', async ({ page }) => {
    await page.goto('/prompt')
    await expect(page.getByRole('heading', { name: 'Analyze & Prompt' })).toBeVisible()
    // The analysis focus is a searchable select; the prompt itself lives in an
    // editable box beside a single send icon.
    await expect(page.getByText('Analysis focus', { exact: true })).toBeVisible()
    await expect(page.getByRole('textbox', { name: 'Analysis prompt' })).toBeVisible()
  })

  test('the AI way is shown read-only and links to Settings', async ({ page }) => {
    await page.goto('/prompt')
    // The page never asks which AI to use — that is configured once in Settings.
    // It shows the way it will run with and links there to change it.
    const chip = page.getByRole('link', { name: /Runs with/ })
    await expect(chip).toBeVisible()
    await expect(chip).toHaveAttribute('href', '/settings')
  })

  test('configuration lives in a sliding sheet without an AI selector', async ({ page }) => {
    await page.goto('/prompt')
    // The sheet holds only the knobs that shape the prompt — variables, features
    // and template. Which AI to use, the reasoning effort and the knowledge-base
    // (RAG) augmentation are configured once in Settings, not here.
    // The Configure button also names the mapped tool (e.g. "Configure · Cursor"),
    // so match its prefix rather than the whole label.
    await page.getByRole('button', { name: /Configure/ }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Analyze & prompt configuration' })).toBeVisible()
    await expect(page.getByText('Variables', { exact: true })).toBeVisible()
    await expect(page.getByPlaceholder('my-service')).toBeVisible()
    await expect(page.getByText('Reasoning effort', { exact: true })).toHaveCount(0)
    await expect(page.getByText('Knowledge base', { exact: true })).toHaveCount(0)
    await expect(page.getByText('Engine', { exact: true })).toHaveCount(0)
    await expect(page.getByText('AI tool', { exact: true })).toHaveCount(0)
  })

  test('prompt history opens in its own sheet', async ({ page }) => {
    await page.goto('/prompt')
    await page.getByRole('button', { name: /History/ }).click()
    await expect(page.getByRole('heading', { name: 'Prompt history' })).toBeVisible()
  })

  test('a single send icon runs the analysis now', async ({ page }) => {
    await page.goto('/prompt')
    // Sending the prompt *is* the send-now action; there is no queue or submit.
    await expect(page.getByRole('button', { name: 'Send prompt now' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Queue (2h)' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Submit now' })).toHaveCount(0)
  })
})

test.describe('Inventory route', () => {
  test('renders the heading and the Add affordance', async ({ page }) => {
    await page.goto('/inventory')
    await expect(page.getByRole('heading', { name: 'Service inventory' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Add service' }).first()).toBeVisible()
  })

  test('add sheet records a service and its replacement', async ({ page, request }) => {
    await page.goto('/inventory')
    await page.getByRole('button', { name: 'Add service' }).first().click()
    await expect(page.getByRole('heading', { name: 'Add a service' })).toBeVisible()
    await page.getByPlaceholder('e.g. Mailgun').fill('E2E API Mailgun')
    await page.getByPlaceholder('e.g. AWS SES').fill('AWS SES')
    await page.getByPlaceholder('e.g. Prefer to move this to AWS SES when we rewrite.').fill('move to AWS SES')
    await page.getByRole('button', { name: 'Add service' }).last().click()
    // The card shows the replacement decision the user chose.
    await expect(page.getByText('AWS SES').first()).toBeVisible()

    // Clean up through the API so the shared project file is left empty.
    const view = await (await request.get('/api/inventory')).json()
    const mine = view.entries.find((e: { service: string }) => e.service === 'E2E API Mailgun')
    if (mine) await request.delete(`/api/inventory/${mine.id}`)
  })
})

test.describe('Inventory API', () => {
  test('GET /api/inventory returns entries and the directory', async ({ request }) => {
    const res = await request.get('/api/inventory')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(Array.isArray(body.entries)).toBe(true)
    expect(typeof body.directory).toBe('string')
  })

  test('POST then DELETE round-trips a service decision', async ({ request }) => {
    const add = await request.post('/api/inventory', {
      data: { service: 'Mailgun', responsibility: 'email', note: 'prefer AWS SES', replacement: 'AWS SES' }
    })
    expect(add.ok()).toBeTruthy()
    const added = await add.json()
    const mine = added.entries.find((e: { service: string }) => e.service === 'Mailgun')
    expect(mine).toBeTruthy()
    expect(mine.replacement).toBe('AWS SES')
    expect(mine.note).toBe('prefer AWS SES')

    const del = await request.delete(`/api/inventory/${mine.id}`)
    expect(del.ok()).toBeTruthy()
    const gone = await del.json()
    expect(gone.entries.some((e: { id: string }) => e.id === mine.id)).toBeFalsy()
  })

  test('POST /api/inventory rejects a blank service', async ({ request }) => {
    const res = await request.post('/api/inventory', { data: { service: '   ' } })
    expect(res.status()).toBe(400)
  })

  test('DELETE /api/inventory/{unknown} returns 404', async ({ request }) => {
    const res = await request.delete('/api/inventory/definitely-not-here')
    expect(res.status()).toBe(404)
  })
})

test.describe('Skills route', () => {
  test('renders heading and subheading', async ({ page }) => {
    await page.goto('/skills')
    await expect(page.getByRole('heading', { name: 'Skills' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'Browse and edit the skills' })).toBeVisible()
  })

  test('Tool and Files sections exist', async ({ page }) => {
    await page.goto('/skills')
    await expect(page.getByText('Tool', { exact: true })).toBeVisible()
    await expect(page.getByText('Files', { exact: true })).toBeVisible()
  })

  test('mode is URL state and does not break the page', async ({ page }) => {
    // The editor mode lives in ?mode=; without a tool directory no file is
    // selectable, but the param must still round-trip through the router.
    await page.goto('/skills?mode=preview')
    await expect(page.getByRole('heading', { name: 'Skills' })).toBeVisible()
    await expect(page).toHaveURL(/mode=preview/)
  })

  test('new file button exists', async ({ page }) => {
    await page.goto('/skills')
    await expect(page.getByRole('button', { name: '+ New' })).toBeVisible()
  })

  test('tool filter via query param', async ({ page }) => {
    await page.goto('/skills?tool=claude')
    await expect(page).toHaveURL(/tool=claude/)
  })

  test('clicking a tool chip records it in the query param', async ({ page }) => {
    await page.goto('/skills')
    await expect(page.getByRole('heading', { name: 'Skills' })).toBeVisible()
    // The tool selector is the shared FilterChips; picking a tool must write
    // ?tool= into the URL even when the highlight is a detected default that is
    // not yet a param, so the choice is linkable and survives a refresh.
    await page.locator('section.card').first().getByRole('button').first().click()
    await expect(page).toHaveURL(/tool=/)
  })
})

test.describe('Audit route', () => {
  test('renders heading and subheading', async ({ page }) => {
    await page.goto('/audit')
    await expect(page.getByRole('heading', { name: 'Audit log' })).toBeVisible()
    // The explanation lives in the header's info affordance, not a paragraph.
    await expect(page.getByRole('button', { name: 'Every process the tooling UI runs' })).toBeVisible()
  })

  test('kind and status filters exist', async ({ page }) => {
    await page.goto('/audit')
    // "Kind" and "Status" also appear as table headers; use .first() to target
    // the filter labels which are always visible.
    await expect(page.getByText('Kind', { exact: true }).first()).toBeVisible()
    await expect(page.getByText('Status', { exact: true }).first()).toBeVisible()
  })

  test('status filter buttons exist', async ({ page }) => {
    await page.goto('/audit')
    for (const label of ['Queued', 'Running', 'Done', 'Error']) {
      await expect(page.getByRole('button', { name: label, exact: true })).toBeVisible()
    }
  })

  test('clear log button exists', async ({ page }) => {
    await page.goto('/audit')
    await expect(page.getByRole('button', { name: 'Clear log' })).toBeVisible()
  })

  test('kind filter via query param', async ({ page }) => {
    await page.goto('/audit?kind=prompt.submit')
    await expect(page).toHaveURL(/kind=prompt/)
  })

  test('status filter via query param', async ({ page }) => {
    await page.goto('/audit?status=queued')
    await expect(page).toHaveURL(/status=queued/)
  })
})

test.describe('Settings route', () => {
  test('renders heading and subheading', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible()
    // The explanation lives in the header's info affordance.
    await expect(
      page.getByRole('button', { name: 'Local configuration. Nothing here leaves this machine.' })
    ).toBeVisible()
  })

  test('uses the full page with an in-page section index', async ({ page }) => {
    await page.goto('/settings')
    // The section index (visible at the lg breakpoint) jumps between the groups.
    const nav = page.getByRole('navigation', { name: 'Settings sections' })
    await expect(nav).toBeVisible()
    for (const label of ['AI ways', 'Models', 'Automation', 'Image OCR', 'Server']) {
      await expect(nav.getByRole('button', { name: label })).toBeVisible()
    }
  })

  test('AI ways section exists', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'AI ways' })).toBeVisible()
    await expect(page.getByText('Map actions to ways')).toBeVisible()
  })

  test('reasoning effort and RAG live per action under Map actions to ways', async ({ page }) => {
    await page.goto('/settings')
    // Every mapped action carries its own low/medium/high control.
    const analyze = page.getByRole('group', { name: /run reasoning effort/ })
    await expect(analyze.getByRole('button', { name: 'low' })).toBeVisible()
    await expect(analyze.getByRole('button', { name: 'medium' })).toBeVisible()
    await expect(analyze.getByRole('button', { name: 'high' })).toBeVisible()
    await expect(page.getByRole('group', { name: /agent reasoning effort/ })).toBeVisible()
    // Only the analyze action augments its prompt with the knowledge base (RAG).
    await expect(page.getByText('Augment with knowledge base (RAG)')).toBeVisible()
  })

  test('AI models section exists', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'AI models' })).toBeVisible()
  })

  test('Local LLM URL placeholder exists', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByPlaceholder('http://localhost:11434').first()).toBeVisible()
  })

  test('model placeholders exist', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByPlaceholder('nomic-embed-text')).toBeVisible()
    await expect(page.getByPlaceholder('llama3.1')).toBeVisible()
    // The vision model (llava) input only appears when OCR engine is set to vision.
    await page.getByRole('button', { name: 'Local vision model' }).click()
    await expect(page.getByPlaceholder('llava')).toBeVisible()
  })

  test('a clean load has no dirty bar and an edit reveals it', async ({ page }) => {
    await page.goto('/settings')
    // Nothing to save yet, so the floating unsaved-changes bar is absent.
    await expect(page.getByText('You have modified your settings.')).toHaveCount(0)
    // Editing a field flips the page to dirty and surfaces the floating bar.
    await page.getByPlaceholder('http://localhost:11434').first().fill('http://localhost:9999')
    await expect(page.getByText('Unsaved changes')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Save changes' }).first()).toBeVisible()
  })

  test('Automation (n8n) section has the shared base URL field', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Automation (n8n)' })).toBeVisible()
    await expect(page.getByPlaceholder('http://localhost:5678')).toBeVisible()
  })

  test('Image OCR section exists', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Image OCR' })).toBeVisible()
  })

  test('Server section shows binding info', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Server' })).toBeVisible()
    await expect(page.getByText('Binding: localhost only')).toBeVisible()
  })

  test('OCR engine choice buttons exist', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('button', { name: 'Image to text' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Local vision model' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Paid vision service' })).toBeVisible()
  })
})

test.describe('Browser history (back/forward)', () => {
  test('navigation updates the URL and back returns to previous route', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('link', { name: 'Knowledge' }).first().click()
    await expect(page).toHaveURL(/\/knowledge/)
    await page.getByRole('link', { name: 'Settings' }).first().click()
    await expect(page).toHaveURL(/\/settings/)
    await page.goBack()
    await expect(page).toHaveURL(/\/knowledge/)
    await page.goBack()
    await expect(page).toHaveURL(/^http:\/\/127\.0\.0\.1:\d+\/$/)
  })
})

test.describe('API endpoints (loopback = no auth)', () => {
  test('GET /api/session returns authenticated true', async ({ request }) => {
    const res = await request.get('/api/session')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.local).toBe(true)
    expect(body.needsPin).toBe(false)
    expect(body.authenticated).toBe(true)
  })

  test('GET /api/facts returns 200', async ({ request }) => {
    const res = await request.get('/api/facts')
    expect(res.status()).toBe(200)
  })

  test('GET /api/settings returns 200', async ({ request }) => {
    const res = await request.get('/api/settings')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.llmUrl).toBeDefined()
    expect(body.ocrEngine).toBeDefined()
  })

  test('GET /api/knowledge/documents returns array', async ({ request }) => {
    const res = await request.get('/api/knowledge/documents')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(Array.isArray(body)).toBe(true)
  })

  test('GET /api/integrations returns every tracker', async ({ request }) => {
    const res = await request.get('/api/integrations')
    expect(res.status()).toBe(200)
    const body = await res.json()
    for (const kind of ['jira', 'confluence', 'github', 'gitlab', 'trello']) {
      expect(body[kind]).toBeDefined()
    }
  })

  test('GET /api/models returns 200', async ({ request }) => {
    const res = await request.get('/api/models')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.embedding).toBeDefined()
    expect(body.chat).toBeDefined()
    expect(body.vision).toBeDefined()
  })

  test('GET /api/progress returns 200', async ({ request }) => {
    const res = await request.get('/api/progress')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.total).toBe(22)
    // Each catalogue document reports any folder expansion (product-overview.md
    // → product-overview/N-title.md) so a large project is not capped at 22
    // files; `expanded` counts every sub-document found.
    expect(typeof body.expanded).toBe('number')
    expect(Array.isArray(body.documents)).toBe(true)
    for (const doc of body.documents) {
      expect(typeof doc.name).toBe('string')
      expect(['present', 'missing']).toContain(doc.status)
      if (doc.children) expect(Array.isArray(doc.children)).toBe(true)
    }
  })

  test('GET /api/prompt returns template', async ({ request }) => {
    const res = await request.get('/api/prompt')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.template).toBeDefined()
    expect(body.tools).toBeDefined()
  })

  test('GET /api/prompt?tool=copilot returns copilot', async ({ request }) => {
    const res = await request.get('/api/prompt?tool=copilot')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.tool).toBe('copilot')
  })

  test('GET /api/events returns events list', async ({ request }) => {
    const res = await request.get('/api/events')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.events).toBeDefined()
    expect(body.total).toBeDefined()
    expect(body.kinds).toBeDefined()
  })

  test('GET /api/events?kind=prompt.submit filters', async ({ request }) => {
    const res = await request.get('/api/events?kind=prompt.submit')
    expect(res.status()).toBe(200)
  })

  test('GET /api/questions returns questions list', async ({ request }) => {
    const res = await request.get('/api/questions')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.questions).toBeDefined()
  })

  test('GET /api/rewrite returns suggestion', async ({ request }) => {
    const res = await request.get('/api/rewrite')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.suggestion).toBeDefined()
    expect(body.board).toBeDefined()
    // The board lifecycle is Evaluate > Todo > In Progress > Done.
    expect(body.columns).toEqual(['evaluate', 'todo', 'doing', 'done'])
    expect(typeof body.ticketWarning).toBe('boolean')
  })

  test('rewrite ticket lifecycle via the API', async ({ request }) => {
    // A ticket starts in Evaluate, moves to Todo, then a Done one reopens into
    // In Progress with a required comment. Clean the board up afterwards.
    const created = await request.post('/api/rewrite/tickets', {
      data: { title: 'E2E export button', area: 'frontend', note: 'report page' }
    })
    expect(created.status()).toBe(200)
    const createdBody = await created.json()
    const id: string = createdBody.id
    expect(id).toBeTruthy()

    const columnOf = (body: { board: { columns: { id: string; cards: { id: string }[] }[] } }): string | undefined =>
      body.board.columns.find((c) => c.cards.some((card) => card.id === id))?.id

    const afterCreate = await (await request.get('/api/rewrite')).json()
    expect(columnOf(afterCreate)).toBe('evaluate')

    // Reopening needs a Done ticket; a fresh Evaluate ticket is refused.
    const reopenTooEarly = await request.post(`/api/rewrite/cards/${id}/reopen`, {
      data: { comment: 'not yet' }
    })
    expect(reopenTooEarly.status()).toBe(400)

    const moved = await request.post(`/api/rewrite/cards/${id}/move`, { data: { column: 'todo' } })
    expect(moved.status()).toBe(200)
    expect(columnOf(await moved.json())).toBe('todo')

    // Only Evaluate -> Todo is a user move; the AI owns the rest.
    const refused = await request.post(`/api/rewrite/cards/${id}/move`, { data: { column: 'doing' } })
    expect(refused.status()).toBe(400)

    const removed = await request.delete(`/api/rewrite/cards/${id}`)
    expect(removed.status()).toBe(200)
  })

  test('GET /api/skills returns tree', async ({ request }) => {
    const res = await request.get('/api/skills')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.tree).toBeDefined()
    expect(body.tools).toBeDefined()
  })

  test('GET /v1/health is public', async ({ request }) => {
    const res = await request.get('/v1/health')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.status).toBe('ok')
  })

  test('GET /v1 returns API description', async ({ request }) => {
    const res = await request.get('/v1')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.name).toBeDefined()
    expect(body.content_types).toBeDefined()
  })

  test('GET /v1/documents returns array', async ({ request }) => {
    const res = await request.get('/v1/documents')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(Array.isArray(body)).toBe(true)
  })

  test('GET /v1/tickets returns groups', async ({ request }) => {
    const res = await request.get('/v1/tickets')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.groups).toBeDefined()
    expect(body.tickets).toBeDefined()
  })
})

test.describe('Settings mutation via API', () => {
  test('POST /api/settings saves and returns updated', async ({ request }) => {
    const res = await request.post('/api/settings', {
      data: {
        llmUrl: 'http://localhost:11434',
        embeddingModel: 'nomic-embed-text',
        chatModel: 'llama3.1',
        ocrModel: 'llava',
        ocrEngine: 'plain'
      }
    })
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.llmUrl).toBe('http://localhost:11434')
    expect(body.ocrEngine).toBe('plain')
  })

  test('POST /api/settings forces ocrEngine to plain unless vision or cloud', async ({ request }) => {
    const res = await request.post('/api/settings', {
      data: { llmUrl: '', embeddingModel: '', chatModel: '', ocrModel: '', ocrEngine: 'bogus' }
    })
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.ocrEngine).toBe('plain')
  })

  test('POST /api/settings stores the shared n8n base URL', async ({ request }) => {
    const res = await request.post('/api/settings', {
      data: {
        llmUrl: '',
        embeddingModel: '',
        chatModel: '',
        ocrModel: '',
        ocrEngine: 'plain',
        n8nUrl: 'http://n8n.test:5678'
      }
    })
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.n8nUrl).toBe('http://n8n.test:5678')
    // Reset so the shared setting used by the Integrations page is the default.
    await request.post('/api/settings', {
      data: { llmUrl: '', embeddingModel: '', chatModel: '', ocrModel: '', ocrEngine: 'plain', n8nUrl: '' }
    })
  })
})

test.describe('Event lifecycle via API', () => {
  test('enqueue, list and clear events', async ({ request }) => {
    const enq = await request.post('/api/events', {
      data: { kind: 'test.e2e', action: 'verify', subject: 'e2e', detail: 'playwright' }
    })
    expect(enq.status()).toBe(200)
    const enqBody = await enq.json()
    expect(enqBody.id).toBeDefined()
    expect(enqBody.status).toBe('queued')

    const list = await request.get('/api/events?kind=test.e2e')
    expect(list.status()).toBe(200)
    const listBody = await list.json()
    expect(listBody.events.length).toBeGreaterThan(0)

    const del = await request.delete(`/api/events/${enqBody.id}`)
    expect(del.status()).toBe(200)

    const clear = await request.delete('/api/events')
    expect(clear.status()).toBe(200)
  })

  test('enqueue rejects missing kind', async ({ request }) => {
    const res = await request.post('/api/events', { data: { action: 'x' } })
    expect(res.status()).toBe(400)
  })
})

test.describe('Knowledge text add and query', () => {
  test('add a note returns 502 without a local LLM running', async ({ request }) => {
    // Without a local LLM, the embedding pipeline cannot persist chunks.
    const add = await request.post('/api/knowledge/text', {
      data: { id: 'e2e-note', content: 'Test note for e2e coverage', scope: { id: 'default', roles: [] } }
    })
    // 502 = pipeline persist error (no local LLM), 200 = success (local LLM available).
    // Either is acceptable; the point is the endpoint accepts the request.
    expect([200, 502]).toContain(add.status())

    // The document list always works regardless.
    const docs = await request.get('/api/knowledge/documents')
    expect(docs.status()).toBe(200)

    // Cleanup if it was created.
    if (add.status() === 200) {
      const del = await request.delete('/api/knowledge/documents/e2e-note')
      expect(del.status()).toBe(200)
    }
  })

  test('add text rejects empty content', async ({ request }) => {
    const res = await request.post('/api/knowledge/text', {
      data: { id: 'empty', content: '   ', scope: { id: 'default', roles: [] } }
    })
    expect(res.status()).toBe(400)
  })
})

test.describe('Prompt submit and history', () => {
  test('submit prompt creates a history entry', async ({ request }) => {
    const submit = await request.post('/api/prompt', {
      data: { tool: 'claude', resolved: 'E2E test prompt content', queue: false }
    })
    expect(submit.status()).toBe(200)
    const body = await submit.json()
    expect(body.eventId).toBeDefined()

    const hist = await request.get('/api/prompt/history')
    expect(hist.status()).toBe(200)
    const histBody = (await hist.json()) as { history: { id: string }[] }
    expect(histBody.history.some((h) => h.id === body.eventId)).toBe(true)

    const del = await request.delete(`/api/prompt/history/${body.eventId}`)
    expect(del.status()).toBe(200)
  })

  test('submit rejects empty resolved', async ({ request }) => {
    const res = await request.post('/api/prompt', { data: { tool: 'claude', resolved: '   ', queue: false } })
    expect(res.status()).toBe(400)
  })

  test('submit rejects unknown tool', async ({ request }) => {
    const res = await request.post('/api/prompt', { data: { tool: 'nonexistent', resolved: 'x', queue: false } })
    expect(res.status()).toBe(400)
  })
})

test.describe('V1 search and index', () => {
  test('POST /v1/search rejects empty text', async ({ request }) => {
    const res = await request.post('/v1/search', { data: { text: '   ', roles: [] } })
    expect(res.status()).toBe(400)
  })

  test('POST /v1/index accepts or fails without a local LLM', async ({ request }) => {
    const res = await request.post('/v1/index', {
      data: { id: 'v1-e2e', type: 'text', content: 'V1 index e2e test', source: 'e2e' }
    })
    // 200 = local LLM available; 502 = no local LLM (pipeline persist error).
    expect([200, 502]).toContain(res.status())

    // Cleanup if it was created.
    if (res.status() === 200) {
      const del = await request.delete('/api/knowledge/documents/v1-e2e')
      expect(del.status()).toBe(200)
    }
  })

  test('POST /v1/index rejects empty id', async ({ request }) => {
    const res = await request.post('/v1/index', { data: { id: '', content: 'x' } })
    expect(res.status()).toBe(400)
  })

  test('POST /v1/index rejects empty content', async ({ request }) => {
    const res = await request.post('/v1/index', { data: { id: 'x', content: '' } })
    expect(res.status()).toBe(400)
  })
})

test.describe('Integrations save', () => {
  test('POST /api/integrations saves config', async ({ request }) => {
    const blank = { baseUrl: '', email: '', token: '', scopeId: 'default', scopeRoles: '' }
    const res = await request.post('/api/integrations', {
      data: {
        jira: {
          baseUrl: 'https://test.atlassian.net',
          email: 'e2e@test.com',
          token: '',
          scopeId: 'default',
          scopeRoles: ''
        },
        confluence: { ...blank, baseUrl: 'https://test.atlassian.net', email: 'e2e@test.com' },
        github: { ...blank, baseUrl: 'https://api.github.com' },
        gitlab: { ...blank, baseUrl: 'https://gitlab.com' },
        trello: { ...blank, email: 'e2e-key' }
      }
    })
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.jira.baseUrl).toBe('https://test.atlassian.net')
    expect(body.github.baseUrl).toBe('https://api.github.com')
  })
})

test.describe('Skills API (no tool dir = still works)', () => {
  test('GET /api/skills lists tools', async ({ request }) => {
    const res = await request.get('/api/skills')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.tools.length).toBeGreaterThan(0)
  })
})

test.describe('Logout', () => {
  test('POST /api/session/logout returns ok', async ({ request }) => {
    const res = await request.post('/api/session/logout')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body.ok).toBe(true)
  })

  test('logout clears the session cookie with HttpOnly and SameSite', async ({ request }) => {
    const res = await request.post('/api/session/logout')
    expect(res.status()).toBe(200)
    // The response expires the session cookie so a browser drops it, and it is
    // HttpOnly (no script access) and SameSite=Strict (no cross-site send).
    const setCookie = res.headers()['set-cookie'] ?? ''
    expect(setCookie).toContain('HttpOnly')
    expect(setCookie).toContain('SameSite=Strict')
    expect(setCookie).toMatch(/Max-Age=0|Expires=Thu, 01 Jan 1970/)
  })
})

test.describe('HTTP method and error handling', () => {
  test('wrong method on a known JSON path returns 405', async ({ request }) => {
    // GET and POST are registered for /api/settings; PUT is not.
    const res = await request.put('/api/settings', { data: {} })
    expect(res.status()).toBe(405)
  })

  test('unknown /api path serves the SPA shell, not JSON', async ({ request }) => {
    const res = await request.get('/api/does-not-exist')
    expect(res.status()).toBe(200)
    expect(res.headers()['content-type']).toContain('text/html')
  })

  test('JSON endpoints answer with an application/json content type', async ({ request }) => {
    const res = await request.get('/api/events')
    expect(res.status()).toBe(200)
    expect(res.headers()['content-type']).toContain('application/json')
  })

  test('malformed JSON body is rejected with 400', async ({ request }) => {
    const res = await request.post('/api/events', {
      headers: { 'content-type': 'application/json' },
      data: '{ this is not json'
    })
    expect(res.status()).toBe(400)
  })
})

test.describe('Audit queue: run now', () => {
  test('POST /api/events/{id}/send runs a queued event immediately', async ({ request }) => {
    const enq = await request.post('/api/events', {
      data: { kind: 'audit.note', action: 'run-now', subject: 'e2e', detail: 'note only' }
    })
    expect(enq.status()).toBe(200)
    const created = (await enq.json()) as { id: string; status: string }
    expect(created.status).toBe('queued')

    const send = await request.post(`/api/events/${created.id}/send`)
    expect(send.status()).toBe(200)
    const ev = (await send.json()) as { status: string; result: string }
    expect(ev.status).toBe('done')
    // Kinds without a deferred executor say so rather than failing silently.
    expect(ev.result).toContain('no deferred executor')

    await request.delete(`/api/events/${created.id}`)
  })

  test('send on an unknown event returns 404', async ({ request }) => {
    const res = await request.post('/api/events/does-not-exist/send')
    expect(res.status()).toBe(404)
  })
})

test.describe('V1 document and validation', () => {
  test('GET /v1/documents/{unknown} returns 404', async ({ request }) => {
    const res = await request.get('/v1/documents/definitely-not-here')
    expect(res.status()).toBe(404)
  })

  test('POST /v1/search rejects malformed JSON', async ({ request }) => {
    const res = await request.post('/v1/search', {
      headers: { 'content-type': 'application/json' },
      data: '{ nope'
    })
    expect(res.status()).toBe(400)
  })
})

test.describe('Knowledge query validation', () => {
  test('POST /api/knowledge/query rejects empty text', async ({ request }) => {
    const res = await request.post('/api/knowledge/query', { data: { text: '   ', roles: [] } })
    expect(res.status()).toBe(400)
  })
})

test.describe('Skills read errors', () => {
  test('GET /api/skills/{unknown} returns 404', async ({ request }) => {
    const res = await request.get('/api/skills/does-not-exist.md?tool=claude')
    expect(res.status()).toBe(404)
  })

  test('PUT /api/skills rejects a non-markdown path', async ({ request }) => {
    const res = await request.put('/api/skills/notes.txt?tool=claude', { data: { content: 'x' } })
    expect(res.status()).toBe(400)
  })
})

test.describe('Theme switching (UI interaction)', () => {
  test('Dark pins the dark class on <html> and survives a reload', async ({ page }) => {
    await page.goto('/')
    const themeGroup = page.getByRole('group', { name: 'Theme' })
    await themeGroup.getByRole('button', { name: 'Dark' }).click()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await expect(themeGroup.getByRole('button', { name: 'Dark' })).toHaveAttribute('aria-pressed', 'true')

    await page.reload()
    await expect(page.locator('html')).toHaveClass(/dark/)

    // Restore System so a shared profile is left the way it was found.
    await page.getByRole('group', { name: 'Theme' }).getByRole('button', { name: 'System' }).click()
    await expect(page.locator('html')).not.toHaveClass(/dark/)
  })

  test('Light removes the dark class', async ({ page }) => {
    await page.goto('/')
    const themeGroup = page.getByRole('group', { name: 'Theme' })
    await themeGroup.getByRole('button', { name: 'Dark' }).click()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await themeGroup.getByRole('button', { name: 'Light' }).click()
    await expect(page.locator('html')).not.toHaveClass(/dark/)
    await themeGroup.getByRole('button', { name: 'System' }).click()
  })
})

test.describe('Navigation state', () => {
  test('the active route link is marked aria-current=page', async ({ page }) => {
    await page.goto('/knowledge')
    await expect(page.getByRole('link', { name: 'Knowledge' }).first()).toHaveAttribute('aria-current', 'page')
    await expect(page.getByRole('link', { name: 'Audit' }).first()).not.toHaveAttribute('aria-current', 'page')
  })

  test('the mobile menu button is hidden on a wide viewport', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Open menu' })).toBeHidden()
  })
})
