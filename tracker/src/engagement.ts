import { guard, on } from './guard'
import { pageUrl } from './navigation'
import type { Track } from './types'
import { observeVitals } from './vitals'

// Measures one page view: visible+focused time, deepest scroll, and (for the
// hard load only) web vitals. Reports on demand, attributed to the page's own url.
export function createEngagement(track: Track) {
  const takeVitals = observeVitals()
  let url = pageUrl()
  let engaged = 0
  let activeSince = 0
  let scroll = 0
  let scrollPending = false

  const pause = () => {
    if (activeSince) engaged += performance.now() - activeSince
    activeSince = 0
  }

  // Time only counts while the page is both visible and focused.
  const sync = () => {
    pause()
    if (document.visibilityState === 'visible' && document.hasFocus()) activeSince = performance.now()
  }

  // Layout is read inside an animation frame only, never in the middle of a
  // host route change or scroll handler.
  const measureScroll = guard(() => {
    scrollPending = false
    const reached = ((scrollY + innerHeight) / document.documentElement.scrollHeight) * 100
    scroll = Math.max(scroll, Math.min(100, Math.round(reached)) || 0)
  })

  const scheduleScroll = () => {
    if (scrollPending) return
    scrollPending = true
    requestAnimationFrame(measureScroll)
  }

  on(document, 'visibilitychange', sync)
  on(window, 'focus', sync)
  on(window, 'blur', sync)
  on(window, 'scroll', scheduleScroll)

  return {
    restart() {
      url = pageUrl()
      engaged = scroll = 0
      sync()
      scheduleScroll()
    },

    // Reporting stops the clock until the next visibility or focus signal: on
    // unload, pagehide fires while the page still claims to be visible.
    report() {
      pause()

      const elapsed = Math.round(engaged)
      engaged = 0
      if (elapsed) track('engagement', { engaged: elapsed, scroll, ...takeVitals() }, url)
    },
  }
}
