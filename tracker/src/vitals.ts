import { guard } from './guard'

interface Vitals {
  lcp?: number
  inp?: number
  cls?: number
}

type Entry = PerformanceEntry & { value: number; hadRecentInput: boolean }

// Web vitals of the hard page load, handed out exactly once.
export function observeVitals() {
  const vitals: Vitals = {}
  let reported = false

  try {
    observe('largest-contentful-paint', (entry) => (vitals.lcp = Math.round(entry.startTime)))

    // The longest interaction: a pragmatic INP approximation without percentile bookkeeping.
    observe('event', (entry) => (vitals.inp = Math.max(vitals.inp || 0, entry.duration)), { durationThreshold: 40 })

    // Zero is a real (perfect) score, so cls is only absent where the browser cannot measure it.
    if (observe('layout-shift', (entry) => entry.hadRecentInput || (vitals.cls! += entry.value))) vitals.cls = 0
  } catch {}

  return (): Vitals => {
    if (reported) return {}
    reported = true

    return { ...vitals, cls: vitals.cls === undefined ? undefined : Math.round(vitals.cls * 1000) / 1000 }
  }
}

function observe(type: string, record: (entry: Entry) => void, options = {}) {
  if (!PerformanceObserver.supportedEntryTypes.includes(type)) return false

  const observer = new PerformanceObserver(
    guard((list: PerformanceObserverEntryList) => list.getEntries().forEach((entry) => record(entry as Entry))),
  )
  observer.observe({ type, buffered: true, ...options })
  return true
}
