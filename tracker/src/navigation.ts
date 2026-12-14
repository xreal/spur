import { guard, on } from './guard'

// Calls `onNavigate` when an SPA moves to a new pathname or search.
// Hash-only changes stay on the same page.
export function followNavigation(onNavigate: () => void) {
  let current = route()

  const check = guard(() => {
    if (route() === current) return
    current = route()
    onNavigate()
  })

  guard(patchHistory)('pushState', check)
  guard(patchHistory)('replaceState', check)
  on(window, 'popstate', check)
}

const route = () => location.pathname + location.search

// What the tracker reports for the page: never the fragment, where shops keep
// secrets such as an order's access code.
export const pageUrl = () => location.origin + route()

function patchHistory(method: 'pushState' | 'replaceState', after: () => void) {
  const original = history[method]

  history[method] = function (this: History, ...args: Parameters<History['pushState']>) {
    const result = original.apply(this, args)
    after()
    return result
  }
}
