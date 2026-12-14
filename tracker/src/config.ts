export interface Config {
  site: string
  endpoint: string
  channel?: string
}

// Reads the install snippet: <script defer src=".../s.js" data-site="pk_..." data-api? data-channel?>
export function readConfig(): Config | undefined {
  const script = ownScript()
  const site = script?.dataset.site
  if (!script || !site) return

  return {
    site,
    endpoint: script.dataset.api || new URL('/e', script.src).href,
    channel: script.dataset.channel,
  }
}

function ownScript() {
  const current = document.currentScript as HTMLScriptElement | null
  if (current?.dataset.site) return current

  const installed = document.querySelectorAll<HTMLScriptElement>('script[data-site]')
  return installed[installed.length - 1]
}
