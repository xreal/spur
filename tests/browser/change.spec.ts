import { expect, test } from '@playwright/test';
import { casesOf, changeOf } from '../../resources/js/lib/change';
import { comparable, summaryOf, type Earlier, type Overview, type Slot } from '../../resources/js/overview/overview';

const euros = (cents: number) => '€' + Math.round(cents / 100);

test('a gain out of a loss points up and is told as an amount', () => {
    const rule = { cases: 5000, write: euros };
    expect(changeOf(137_000, -42_000, rule)).toEqual({ direction: 'up', text: '€1790', tone: 'positive' });
    expect(changeOf(-42_000, 137_000, rule)).toEqual({ direction: 'down', text: '€1790', tone: 'negative' });
});

test('colour waits until chance no longer explains the change', () => {
    expect(changeOf(68, 72, { cases: 72 })?.tone).toBe('neutral');
    expect(changeOf(680, 1000, { cases: 1000 })?.tone).toBe('negative');
    // A shop that stops selling is news; one that sold five times yesterday tells nothing.
    expect(changeOf(0, 40, { cases: 40 })?.tone).toBe('negative');
    expect(changeOf(9000, 100, { cases: 5 })?.tone).toBe('neutral');
    // The first day with a sale has a rate, and nothing to judge it by.
    expect(changeOf(0.02, 0, { points: true, cases: 0 })?.tone).toBe('neutral');
    // An ordinary day is no news, not even for a large shop.
    expect(changeOf(101, 100, { cases: 1e6 })?.tone).toBe('neutral');
});

test('a rate rests on the side that knows less', () => {
    expect(casesOf(80, 4000, 8000)).toBe(80);
    expect(casesOf(80, 4000, 50)).toBe(1);
    expect(casesOf(0, 0, 50)).toBe(0);
});

test('more returns are bad news, and a few pieces are counted', () => {
    expect(changeOf(200, 100, { inverse: true, cases: 5000 })?.tone).toBe('negative');
    expect(changeOf(9, 4, { pieces: true })).toEqual({ direction: 'up', text: '5', tone: 'neutral' });
    expect(changeOf(1200, 100, {})?.text).toBe('12×');
    expect(changeOf(5, 0, {})).toBeNull();
});

test('a stretch measured on fewer days than the period is left out, and the page says so', () => {
    const stretch = (from: number) => ({
        slots: Array.from({ length: 30 }, (_, i) => ({ visitors: i < from ? 0 : 50 }) as Slot),
    });
    const earlier = (comparison: 'previous' | 'year', from: number) => ({ comparison, ...stretch(from) }) as Earlier;
    const days = { from: '2026-11-01', to: '2026-11-30' };
    const overview = {
        period: days,
        hourly: false,
        running: null,
        current: stretch(0),
        against: [earlier('previous', 3), earlier('year', 18)],
    } as unknown as Overview;

    const kept = comparable(overview).against.map((stretch) => stretch.comparison);
    expect(kept).toEqual(['previous']);

    const period = { from: new Date(2026, 10, 1), to: new Date(2026, 10, 30) };
    const told = { ...overview, against: [earlier('year', 18)] };
    expect(summaryOf({ period, today: new Date(2026, 11, 29) }, told)).toContain(
        'Last year is left out: 12 of its 30 days were measured, 30 of these.',
    );

    const silent = { ...overview, current: stretch(30) } as Overview;
    expect(comparable(silent).against).toEqual([]);
});
