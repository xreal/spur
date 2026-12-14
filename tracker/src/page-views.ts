import type { createEngagement } from './engagement'
import type { createProductViews } from './product-views'
import type { Track } from './types'

type Engagement = ReturnType<typeof createEngagement>
type ProductViews = ReturnType<typeof createProductViews>

// A page view closes the previous page's engagement, announces itself, and
// starts measuring afresh. Only the landing view knows referrer and ttfb.
export function createPageViews(track: Track, engagement: Engagement, productViews: ProductViews) {
  let landing = true

  return () => {
    if (landing) track('page_view', arrival())
    else {
      engagement.report()
      track('page_view')
    }

    landing = false
    engagement.restart()
    productViews.restart()
  }
}

function arrival() {
  const [navigation] = performance.getEntriesByType('navigation') as PerformanceNavigationTiming[]

  return {
    referrer: document.referrer || undefined,
    ttfb: Math.round(navigation?.responseStart || 0) || undefined,
  }
}
