// The host shop must never see an error or a stall caused by us, so every
// callback we hand to the browser runs through `guard`.
export function guard<A extends unknown[]>(callback: (...args: A) => void) {
  return (...args: A): void => {
    try {
      callback(...args)
    } catch {}
  }
}

export function on<E extends Event = Event>(
  target: EventTarget,
  type: string,
  listener: (event: E) => void,
  capture = false,
) {
  target.addEventListener(type, guard(listener) as EventListener, { capture, passive: true })
}

export function whenReady(callback: () => void) {
  if (document.readyState === 'loading') on(document, 'DOMContentLoaded', callback)
  else callback()
}
