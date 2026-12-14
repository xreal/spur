import { isAutomated } from './bots'
import { GLOBAL } from './brand'
import { listenToClicks } from './clicks'
import { readConfig } from './config'
import { createConsent } from './consent'
import { followConsentManagers } from './consent-managers'
import { createEngagement } from './engagement'
import { guard, on } from './guard'
import { followNavigation, pageUrl } from './navigation'
import { createPageViews } from './page-views'
import { createProductViews } from './product-views'
import { createQueue } from './queue'
import type { Payload, Track } from './types'

type Spur = ((name?: unknown, payload?: unknown) => void) & { q?: IArguments[]; ready?: boolean }

const EVENT_NAME = /^[a-z][a-z0-9_]{0,63}$/
const host = window as unknown as Record<string, Spur | undefined>

guard(start)()

function start() {
  const config = readConfig()
  if (!config || host[GLOBAL]?.ready) return
  if (isAutomated()) {
    // Bots send nothing, but the shop's own spur() calls must still work.
    host[GLOBAL] = Object.assign(() => {}, { ready: true })
    return
  }

  const consent = createConsent()
  const queue = createQueue(config, consent.state)

  // name, time and url are ours: a payload can add fields, never rewrite these.
  const track: Track = (name, payload, url = pageUrl()) => {
    if (typeof name !== 'string' || !EVENT_NAME.test(name)) return
    queue.push({ ...(typeof payload === 'object' ? (payload as Payload) : {}), name, time: Date.now(), url })
  }

  // Flushing right away lets the server set or expire its cookie early.
  const decide = (choice: unknown) => {
    consent.decide(choice)
    queue.flush()
  }

  const engagement = createEngagement(track)
  const pageview = createPageViews(track, engagement, createProductViews(track))

  const leave = () => {
    engagement.report()
    queue.flush()
  }

  pageview()
  followNavigation(pageview)
  listenToClicks(track)
  on(document, 'visibilitychange', () => document.visibilityState === 'hidden' && leave())
  on(window, 'pagehide', leave)
  on<PageTransitionEvent>(window, 'pageshow', (event) => event.persisted && pageview())

  const queued = host[GLOBAL]?.q || []
  const spur: Spur = guard((name: unknown, payload?: unknown) => {
    if (name === 'consent') decide(payload)
    else if (name === 'pageview') pageview()
    else track(name, payload)
  })
  spur.ready = true
  host[GLOBAL] = spur
  queued.forEach((args) => spur(...args))

  followConsentManagers(decide)
}
