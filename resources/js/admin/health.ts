import type { Days, Reported } from './scope';

// The contract of handlers/health, analytics/vitals.go and analytics/uptime.go.

export type Monitor = {
    id: number;
    name: string;
    url: string;
    method: 'GET' | 'HEAD';
    /** 0 accepts any 2xx. */
    expectedStatus: number;
    keyword: string;
    intervalSeconds: number;
    enabled: boolean;
    status: 'pending' | 'up' | 'down';
    consecutiveFailures: number;
    lastCheckedAt: string | null;
    lastLatencyMs: number | null;
    lastStatusCode: number | null;
    tlsExpiresAt: string | null;
};

export type Incident = {
    id: number;
    monitorId: number;
    startedAt: string;
    resolvedAt: string | null;
    /** The site's day it began on. */
    day: string;
    cause: 'timeout' | 'dns' | 'tls' | 'status' | 'keyword' | 'network' | 'blocked';
    statusCode: number | null;
    detail: string;
};

/** Deciding checks and the ones that failed; no checks is no availability, not 100%. */
export type Availability = { checks: number; failed: number };

export type MonitorUptime = {
    monitorId: number;
    /** The last 24 hours, 30 days and 90 days. */
    day: Availability;
    month: Availability;
    quarter: Availability;
    days: (Availability & { date: string })[];
};

/** Response times of passing checks in milliseconds; without passing checks there are none. */
export type Latency = { checks: number; p50: number; p95: number };

export type MonitorLatency = { monitorId: number; latency: Latency; days: (Latency & { date: string })[] };

export type Uptime = Reported & { history: MonitorUptime[]; latency: MonitorLatency[] };

export type Device = '' | 'desktop' | 'mobile' | 'tablet';
export type VitalsFilter = { channel: string; device: Device };

export type Rating = 'good' | 'needs_improvement' | 'poor' | '';

/** One vital over many page loads. Times in ms, layout shift unitless. Unmeasured: no rating. */
export type Reading = {
    p50: number;
    p75: number;
    p95: number;
    good: number;
    needsImprovement: number;
    poor: number;
    rating: Rating;
};

export type VitalKey = 'lcp' | 'inp' | 'cls' | 'ttfb';

export type Vitals = Record<VitalKey, Reading> & { assessment: 'passed' | 'failed' | '' };

export type VitalsSummary = Reported & {
    filter: VitalsFilter;
    current: Vitals;
    previous: Vitals;
    days: { date: string; current: Vitals; previous: Vitals }[];
};

export type PageVitals = { path: string; loads: number; lcp: number; inp: number | null; ttfb: number | null };

export type SlowPages = Reported & { filter: VitalsFilter; minSamples: number; pages: PageVitals[] };

/** Visits by their landing page's LCP in ms: above it, up to the next limit; the slowest has no upTo. */
export type SpeedBucket = { above: number; upTo?: number; visits: number; purchased: number };

export type SpeedConversion = Reported & { filter: VitalsFilter; buckets: SpeedBucket[] };

export type Tracking = Reported & {
    /** Start of the latest hour with events, ever; null for a site that never sent one. */
    lastHour: string | null;
    visitors: number;
    consentedVisitors: number;
    webhooks: { providers: string[]; lastDelivery: string | null; pending: number; retrying: number };
};

export const samples = (reading: Reading) => reading.good + reading.needsImprovement + reading.poor;

export const sameFilter = (figures: { period: Days; filter: VitalsFilter }, period: Days, device: Device) =>
    figures.period.from === period.from && figures.period.to === period.to && figures.filter.device === device;

/** A certificate this close to its end needs a look now. */
export const certificateWarningDays = 14;

const day = 24 * 60 * 60 * 1000;

export const daysUntil = (moment: string, now = Date.now()) => Math.floor((Date.parse(moment) - now) / day);

/** Monitors that are watched and confirmed down. */
export const isDown = (monitor: Monitor) => monitor.enabled && monitor.status === 'down';

export const expiresSoon = (monitor: Monitor, now = Date.now()) =>
    monitor.enabled && monitor.tlsExpiresAt !== null && daysUntil(monitor.tlsExpiresAt, now) < certificateWarningDays;
