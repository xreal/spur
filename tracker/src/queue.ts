import type { Config } from './config'
import { guard } from './guard'
import type { Payload } from './types'
import { send } from './transport'

const BATCH_SIZE = 25
const BATCH_WINDOW_MS = 400

export function createQueue(config: Config, consent: () => boolean | undefined) {
  let events: Payload[] = []
  let timer: ReturnType<typeof setTimeout> | undefined

  const flush = () => {
    clearTimeout(timer)
    timer = undefined
    if (!events.length) return

    send(
      config.endpoint,
      JSON.stringify({ site: config.site, sent: Date.now(), consent: consent(), channel: config.channel, events }),
    )
    events = []
  }

  const push = (event: Payload) => {
    // Snapshot now: later mutations by the host page must not leak into the
    // batch, and an unserializable payload fails here instead of at flush.
    events.push(JSON.parse(JSON.stringify(event)))

    if (events.length >= BATCH_SIZE) flush()
    else if (!timer) timer = setTimeout(guard(flush), BATCH_WINDOW_MS)
  }

  return { push, flush }
}
