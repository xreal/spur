import { bindingsOf, selector } from './bindings'
import { on } from './guard'
import type { Track } from './types'

export function listenToClicks(track: Track) {
  const trackBound = (element: Element) => {
    const { event, view, ...payload } = bindingsOf(element)
    track(event, payload)
  }

  on(document, 'click', (event) => {
    const target = event.target as Element

    // Forms report on submit, so a click on their submit button is not counted twice.
    const bound = target.closest(selector('event'))
    if (bound && bound.tagName !== 'FORM') trackBound(bound)

    const link = target.closest<HTMLAnchorElement>('a[href]')
    if (link && link.host !== location.host && /^https?:$/.test(link.protocol)) {
      track('outbound_click', { props: { domain: link.hostname } })
    }
  }, true)

  on(document, 'submit', (event) => {
    const form = event.target as Element
    if (form.matches(selector('event'))) trackBound(form)
  }, true)
}
