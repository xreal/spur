import { Eye, PackageCheck, PackageX, ShoppingCart } from 'lucide-react';
import { useMemo } from 'react';
import MetricsPanel from '@/charts/MetricsPanel';
import { compact, number } from '@/lib/format';
import { series, total, type Product } from './catalog';
import { metrics, type Metric } from './metrics';
import type { Report } from './report';

const icons = { views: Eye, carts: ShoppingCart, units: PackageCheck, unavailable: PackageX };
const keys = Object.keys(metrics) as Metric[];

export default function Performance({
    products,
    report,
    phone,
}: {
    products: Product[];
    report: Report;
    phone: boolean;
}) {
    const { compare, period } = report;
    const days = useMemo(() => series(products, period), [products, period]);
    const trends = useMemo(
        () =>
            Object.fromEntries(
                keys.map((key) => [
                    key,
                    days.map((d) => ({ date: d.date, value: d.current[key], previous: d.previous[key] })),
                ]),
            ) as Record<Metric, { date: Date; value: number; previous: number }[]>,
        [days],
    );
    const current = total(products);
    const previous = total(days.map((d) => d.previous));

    return (
        <MetricsPanel
            label="Product performance"
            period={period}
            compare={compare}
            phone={phone}
            trends={trends}
            metrics={keys.map((key) => ({
                key,
                label: metrics[key],
                icon: icons[key],
                current: current[key],
                previous: previous[key],
                format: number,
                axis: compact,
                inverse: key === 'unavailable',
            }))}
        />
    );
}
