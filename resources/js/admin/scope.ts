import { router, usePage } from '@inertiajs/react';
import { useMemo } from 'react';
import { parseDay, shift, type PeriodScope } from '@/lib/period';

export type Site = { id: number; name: string; currency: string };
export type Days = { from: string; to: string };

/** What the server shares with every admin screen: the authorized site, the resolved period and comparison. */
export type AdminProps = {
    site: Site;
    sites: Site[];
    period: Days;
    /** The site's own today, in its time zone. */
    today: string;
    compare: boolean;
    /** Whether the member is an admin, who decides where alerts go and how the team's overview looks. */
    manages: boolean;
    /** Where the screens of this site live: /admin/{site} for members, /share/{token} on a share link. */
    base: string;
    /** On a share link, the paths of the screens it opens; members reach every screen. */
    shared?: string[];
};

/** Figures that name the period they were read for. */
export type Reported = { period: Days };

/** Only figures read for the period the page asks for are current; anything else is a late answer. */
export const isCurrent = (figures: Reported, period: Days) =>
    figures.period.from === period.from && figures.period.to === period.to;

const scopeKeys = ['from', 'to', 'compare'] as const;

/**
 * The server resolves the period and the one it is compared with; the controls only ask for another. Pass the
 * period some figures were read for to describe those figures instead: a late answer for an earlier choice then
 * keeps its own dates, and its deltas never meet the totals of the current one.
 */
export function useScope(reported?: Days): PeriodScope {
    const { url, props } = usePage<AdminProps>();
    const { from, to } = reported ?? props.period;
    const { today, compare } = props;
    return useMemo(
        () => ({
            period: { from: parseDay(from), to: parseDay(to) },
            latest: shift(parseDay(today), -1),
            today: parseDay(today),
            compare,
            change(changes) {
                const next = new URL(url, location.origin);
                for (const [key, value] of Object.entries(changes)) {
                    if (value) next.searchParams.set(key, value);
                    else next.searchParams.delete(key);
                }
                router.visit(next.pathname + next.search, { preserveState: true, preserveScroll: true });
            },
        }),
        [from, to, today, compare, url],
    );
}

/** Whether the viewer can open the screen at path: members reach all, a share link only the screens it names. */
export const reaches = ({ shared }: Pick<AdminProps, 'shared'>, path: string) => !shared || shared.includes(path);

/**
 * The way to another screen of the site shown, below the share link on a shared screen, or to one panel of it. A
 * screen the viewer can't open has no way to it, so whatever would link there shows without one.
 */
export function useScreenLink() {
    const { url, props } = usePage<AdminProps>();
    return (path: string, filters?: Record<string, string>, panel?: string) =>
        reaches(props, path) ? screenUrl(props.base, path, url, filters) + (panel ? '#' + panel : '') : undefined;
}

/**
 * A screen of a site below base, such as /admin/2, keeping the period and comparison of the current URL. Anything
 * else stays behind unless named in `filters`, such as the filter a notice opens the screen with.
 */
export function screenUrl(base: string, path: string, current: string, filters: Record<string, string> = {}) {
    const params = new URL(current, location.origin).searchParams;
    const scope = new URLSearchParams();
    for (const key of scopeKeys) {
        const value = params.get(key);
        if (value) scope.set(key, value);
    }
    for (const [key, value] of Object.entries(filters)) scope.set(key, value);
    const query = scope.size ? '?' + scope : '';
    return base + (path ? '/' + path : '') + query;
}
