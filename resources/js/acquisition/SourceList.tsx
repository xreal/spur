import type { ReactNode } from 'react';
import BarList from '@/charts/BarList';
import SourceIcon from './SourceIcon';
import { PanelMessage } from '@/components/Panel';
import { duration, moneyIn, number, percent } from '@/lib/format';
import {
    bounceRate,
    channelName,
    conversion,
    measureName,
    perVisit,
    tags,
    type Breakdown,
    type Source,
    type Sources,
} from '@/admin/sources';

const names: Record<Breakdown, string> = {
    channels: 'Channel',
    referrers: 'Referrer',
    campaigns: 'Campaign',
    landings: 'Landing page',
};

const empty: Record<Breakdown, string> = {
    channels: 'No visits in this period.',
    referrers: 'No visit came from another site in this period.',
    campaigns: 'No tagged campaign or ad click in this period.',
    landings: 'No visit landed on a page in this period.',
};

const rate = (value: number | null) => (value === null ? '–' : percent(value));

function label(by: Breakdown, row: Source): ReactNode {
    switch (by) {
        case 'channels':
            return channelName(row.key);
        case 'referrers':
            return (
                <>
                    <SourceIcon referrer={row.key} />
                    {row.key}
                </>
            );
        case 'campaigns':
            return (
                <>
                    {row.source && <SourceIcon source={row.source} />}
                    {row.key || <span className="quiet">Untitled</span>}
                    {tags(row) && <small>{tags(row)}</small>}
                </>
            );
        default:
            return row.key;
    }
}

/**
 * One breakdown of visits with the money their carts brought, ranked by visits. Brief lists (overview teasers)
 * keep visits, conversion and money; full ones add bounces, time, orders and money per visit where there is room.
 */
export default function SourceList({
    sources,
    select,
    brief = false,
    empty: emptyMessage,
}: {
    sources: Sources;
    select?: (row: Source) => void;
    brief?: boolean;
    empty?: ReactNode;
}) {
    const { by, rows, currency, netSales } = sources;
    const { money, compactMoney } = moneyIn(currency);
    if (!rows.length) return <PanelMessage>{emptyMessage ?? empty[by]}</PanelMessage>;

    const visits = { label: 'Visits', value: (r: Source) => number(r.visits.count) };
    const converted = { label: 'Conv.', value: (r: Source) => rate(conversion(r.visits)) };
    const revenue = { label: measureName(netSales), value: (r: Source) => compactMoney(r.revenue), strong: true };
    const columns = brief
        ? [visits, converted, revenue]
        : [
              visits,
              { label: 'Bounce', value: (r: Source) => rate(bounceRate(r.visits)), needs: 'half' as const },
              {
                  label: 'Avg. time',
                  value: (r: Source) => {
                      const millis = perVisit(r.visits.engagedMillis, r.visits);
                      return millis === null ? '–' : duration(millis / 1000);
                  },
                  needs: 'full' as const,
              },
              converted,
              { label: 'Orders', value: (r: Source) => number(r.orders), needs: 'full' as const },
              revenue,
              {
                  label: 'Per visit',
                  value: (r: Source) => {
                      const value = perVisit(r.revenue, r.visits);
                      return value === null ? '–' : money(Math.round(value));
                  },
                  needs: 'full' as const,
              },
          ];

    return (
        <BarList
            caption={names[by] + 's by visits'}
            name={names[by]}
            rows={rows}
            rowKey={(r) => [r.key, r.source, r.medium].join('\u0000')}
            measure={(r) => r.visits.count}
            label={(r) => label(by, r)}
            onSelect={select}
            columns={columns}
        />
    );
}
