import { on } from './guard'

type Choice = 'granted' | 'denied'

interface ConsentManagers {
  Cookiebot?: { hasResponse?: boolean; consent?: { statistics?: boolean } }
  Shopify?: { customerPrivacy?: { analyticsProcessingAllowed?: () => boolean } }
}

const managers = window as Window & ConsentManagers

export function followConsentManagers(decide: (choice: Choice) => void) {
  followCookiebot(decide)
  followShopify(decide)
}

function followCookiebot(decide: (choice: Choice) => void) {
  const sync = () => {
    const cookiebot = managers.Cookiebot
    if (cookiebot?.hasResponse) decide(cookiebot.consent?.statistics ? 'granted' : 'denied')
  }

  on(window, 'CookiebotOnAccept', sync)
  on(window, 'CookiebotOnDecline', sync)
  sync()
}

function followShopify(decide: (choice: Choice) => void) {
  on<CustomEvent<{ analyticsAllowed?: boolean }>>(document, 'visitorConsentCollected', (event) =>
    decide(event.detail.analyticsAllowed ? 'granted' : 'denied'),
  )

  // A false here can mean "not asked yet", so only a positive answer counts.
  if (managers.Shopify?.customerPrivacy?.analyticsProcessingAllowed?.()) decide('granted')
}
