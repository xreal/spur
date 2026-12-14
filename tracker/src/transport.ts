// A plain string body goes out as text/plain, which is a CORS-safelisted
// request: the browser sends it without an OPTIONS preflight.
export function send(url: string, body: string) {
  try {
    if (navigator.sendBeacon(url, body)) return
  } catch {}

  fetch(url, { method: 'POST', body, keepalive: true, mode: 'no-cors', credentials: 'include' }).catch(() => {})
}
