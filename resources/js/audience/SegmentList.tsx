import type { ReactNode } from 'react';
import {
    countryName,
    deviceName,
    languageName,
    stands,
    type Dimension,
    type Segment,
    type Segments,
} from '@/admin/audience';
import { bounceRate, conversion, measureName } from '@/admin/sources';
import BarList from '@/charts/BarList';
import Delta from '@/components/Delta';
import Flag from '@/components/Flag';
import { PanelMessage } from '@/components/Panel';
import { moneyIn, number, percent } from '@/lib/format';

const names: Record<Dimension, string> = {
    countries: 'Country',
    regions: 'Region',
    cities: 'City',
    languages: 'Language',
    devices: 'Device',
    systems: 'Operating system',
    system_versions: 'Version',
    browsers: 'Browser',
    browser_versions: 'Version',
};

const empty: Record<Dimension, string> = {
    countries: 'No visit with a known country in this period.',
    regions: 'No visit with a known region in this period.',
    cities: 'No visit with a known city in this period.',
    languages: 'No browser named its language in this period.',
    devices: 'No visits in this period.',
    systems: 'No visit with a known operating system in this period.',
    system_versions: 'No visit with a known version in this period.',
    browsers: 'No visit with a known browser in this period.',
    browser_versions: 'No visit with a known version in this period.',
};

/** A row the way merchants say it: Germany, German (Switzerland), Mobile, iOS 17. */
export function segmentName({ by, filter }: Pick<Segments, 'by' | 'filter'>, key: string): ReactNode {
    switch (by) {
        case 'countries':
            return (
                <>
                    <Flag code={key} />
                    {countryName(key)}
                </>
            );
        case 'languages':
            return (
                <>
                    {languageName(key)}
                    <small>{key}</small>
                </>
            );
        case 'devices':
            return deviceName(key);
        case 'system_versions':
            return filter.os + ' ' + key;
        case 'browser_versions':
            return filter.browser + ' ' + key;
        default:
            return key;
    }
}

/** The conversion rate, and its distance from the average where chance can't explain it. */
function Conversion({ row, average }: { row: Segment; average: number | null }) {
    const rate = conversion(row.visits);
    if (rate === null) return '–';
    return (
        <>
            {average !== null && stands(row.visits, average) && (
                <Delta current={rate} previous={average} baseline="the average" />
            )}
            <span>{percent(rate)}</span>
        </>
    );
}

/**
 * One audience report ranked by visits. Each conversion rate is measured against the report's average; only a
 * difference beyond normal variation gets an arrow and a colour. Brief lists (teasers) keep visits, conversion and
 * money; full ones add bounces and orders where there is room.
 */
export default function SegmentList({
    segments,
    select,
    brief = false,
}: {
    segments: Segments;
    select?: (row: Segment) => void;
    brief?: boolean;
}) {
    const { by, rows, currency, netSales, total } = segments;
    const { compactMoney } = moneyIn(currency);
    if (!rows.length) return <PanelMessage>{empty[by]}</PanelMessage>;

    const average = conversion(total);
    const rate = (value: number | null) => (value === null ? '–' : percent(value));
    const visits = { label: 'Visits', value: (r: Segment) => number(r.visits.count) };
    const converted = { label: 'Conv.', value: (r: Segment) => <Conversion row={r} average={average} /> };
    const revenue = { label: measureName(netSales), value: (r: Segment) => compactMoney(r.revenue), strong: true };
    const columns = brief
        ? [visits, converted, revenue]
        : [
              visits,
              { label: 'Bounce', value: (r: Segment) => rate(bounceRate(r.visits)), needs: 'full' as const },
              converted,
              { label: 'Orders', value: (r: Segment) => number(r.orders), needs: 'full' as const },
              revenue,
          ];

    return (
        <BarList
            caption={names[by] + ' by visits'}
            name={names[by]}
            rows={rows}
            rowKey={(r) => r.key}
            measure={(r) => r.visits.count}
            label={(r) => segmentName(segments, r.key)}
            onSelect={select}
            columns={columns}
        />
    );
}
