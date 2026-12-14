import { bindingsOf, selector } from './bindings'
import { guard, whenReady } from './guard'
import type { Track } from './types'

// Gives client-rendered routes a moment to paint their product markup.
const RENDER_DELAY_MS = 300

export function createProductViews(track: Track) {
  let seen = new Set<string>()
  let pending: ReturnType<typeof setTimeout> | undefined

  const scan = () => {
    document.querySelectorAll(selector('view')).forEach((element) => {
      const { view: sku, event, ...details } = bindingsOf(element)
      if (!sku || seen.has(sku)) return

      seen.add(sku)
      track('product_view', { ...details, sku })
    })
  }

  return {
    restart() {
      seen = new Set()
      // A route left within the delay must not scan the next one's markup.
      clearTimeout(pending)
      whenReady(() => (pending = setTimeout(guard(scan), RENDER_DELAY_MS)))
    },
  }
}
