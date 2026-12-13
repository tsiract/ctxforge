// Shared configuration for the Svelte dev tooling (Vite and Playwright).
//
// The host and ports are owned by the repository-root ctxforge.config.json —
// the same gitignored file the Go server reads (see ctxforge.config.json.example)
// — so `serve`, the Vite proxy and Playwright cannot drift apart. The ctxforge.
// prefix keeps it from colliding with a project's own config.json. Each value
// falls back to an environment variable (for CI and one-off overrides) and
// finally to the same default the Go `internal/config` package uses. A clean
// checkout with no ctxforge.config.json therefore behaves exactly as it did
// before.
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))

interface RootConfig {
  host?: string
  port?: number
  webPort?: number
  e2ePort?: number
}

function readRootConfig(): RootConfig {
  try {
    // Read the optional root file; a missing or malformed file falls back to
    // the defaults below, exactly like the Go loader's best-effort read.
    const raw = readFileSync(resolve(here, '..', 'ctxforge.config.json'), 'utf8')
    return JSON.parse(raw) as RootConfig
  } catch {
    // No ctxforge.config.json (clean checkout or CI) — use the defaults.
    return {}
  }
}

const file = readRootConfig()

function resolvePort(env: string | undefined, fromFile: number | undefined, fallback: number): number {
  const candidate = Number(env ?? fromFile ?? fallback)
  return Number.isInteger(candidate) && candidate >= 1 && candidate <= 65535 ? candidate : fallback
}

// A wildcard bind address is not a usable client target, so rewrite it to
// loopback — matching the Go server's BaseURL helper.
const configuredHost = file.host ?? ''
export const host: string =
  configuredHost === '' || configuredHost === '0.0.0.0' || configuredHost === '::' ? '127.0.0.1' : configuredHost
export const port: number = resolvePort(process.env.CTXFORGE_API_PORT, file.port, 7717)
export const webPort: number = resolvePort(process.env.CTXFORGE_WEB_PORT, file.webPort, 5173)
export const e2ePort: number = resolvePort(process.env.CTXFORGE_E2E_PORT, file.e2ePort, 7718)
export const apiTarget = `http://${host}:${port}`
