// Only unmistakable automation: a false positive silently loses a shopper,
// so hosting networks and odd-but-human browsers are never guessed at here.
// The server repeats the User-Agent check for clients that skip this script.
const CRAWLER = /bot[\/;) ._-]|[_-]bot|crawl|spider|slurp|headless|lighthouse/i

export function isAutomated() {
  // Cubot phones name their models CUBOT_X30 and the like.
  return navigator.webdriver === true || CRAWLER.test(navigator.userAgent.replace(/cubot/gi, ''))
}
