import type { Device } from './health';
import type { Reported } from './scope';

// The contract of handlers/content, analytics/pages.go and analytics/searches.go.

export type PageFilter = { device: Device; prefix: string };

/** What the page's links narrow its lists by. Searches know no device or page. */
export type ContentFilter = PageFilter & { goal: string; zero: boolean };

/**
 * What visitors did on one path. Engagements count the page views that reported how long the page was looked at
 * and how far it was scrolled; averages divide the sums by them, never by all views.
 */
export type Page = {
    path: string;
    views: number;
    visitors: number;
    engagements: number;
    engagedMillis: number;
    scroll: number;
    outboundClicks: number;
};

export type Pages = Reported & { filter: PageFilter; pages: Page[] };

export type Exits = Reported & { filter: PageFilter; exits: { domain: string; clicks: number; visitors: number }[] };

/** Query text appears only on days on which at least two sessions searched it; the totals count every search. */
export type Searches = Reported & {
    zeroOnly: boolean;
    total: { searches: number; zeroResults: number };
    terms: { query: string; searches: number; zeroResults: number }[];
};

export type Goal = { key: string; events: number; visitors: number };

/**
 * A merchant's own events, and the visits that began in the period under the same device filter. With a goal
 * chosen, sources and pages break it down by channel group and by page.
 */
export type Goals = Reported & {
    filter: PageFilter & { goal: string };
    visits: number;
    goals: Goal[];
    sources: Goal[];
    pages: Goal[];
};

export const average = (sum: number, count: number) => (count > 0 ? sum / count : null);
