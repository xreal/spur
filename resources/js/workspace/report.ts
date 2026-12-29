import { useMemo } from 'react';
import { router, usePage } from '@inertiajs/react';
import { readPeriod, shift } from '@/lib/period';
import { metrics, type Metric } from './metrics';

export const categories = ['Seating', 'Lighting', 'Tables'];
// Demo shops of very different sizes, so volume-dependent views can be seen side by side.
export const demoShops = [
    { slug: null, name: 'Nordhaus Home' },
    { slug: 'forma', name: 'Forma Studio' },
    { slug: 'atelier', name: 'Atelier Oslo' },
];

// The overview follows the running day, which in the demo always stands at the same hour. Everything else reports
// complete days only.
export const today = shift(new Date(), 0);
export const yesterday = shift(today, -1);
export const demoHour = 14;

type Changes = Partial<
    Record<
        'shop' | 'from' | 'to' | 'compare' | 'sku' | 'category' | 'view' | 'layout' | 'stock' | 'sort',
        string | null
    >
>;

export function useReport() {
    const { url, props } = usePage();
    const params = new URL(url, location.origin).searchParams;
    const layout = params.get('layout');
    const asked = params.get('view');
    const view = asked === 'products' || asked === 'starred' ? asked : 'overview';
    const running = view === 'overview';
    const period = useMemo(
        () => (running ? readPeriod(params, today, { from: today, to: today }) : readPeriod(params, yesterday)),
        [params.get('from'), params.get('to'), running],
    );
    const sku = params.get('sku');
    const order = params.get('sort') ?? '';
    const metric = order.replace(/^-/, '');
    const sort: Metric = Object.hasOwn(metrics, metric)
        ? (metric as Metric)
        : params.get('stock') === 'out'
          ? 'unavailable'
          : 'views';
    const category = params.get('category');

    function change(changes: Changes, replace = false) {
        const query = new URL(url, location.origin);
        for (const [key, value] of Object.entries(changes)) {
            if (value) query.searchParams.set(key, value);
            else query.searchParams.delete(key);
        }
        const keepingDetail = !!sku && query.searchParams.has('sku');
        // Back closes the first detail; switching products must not accumulate history entries.
        const openedFromList = !!changes.sku && (!sku || props.openedFromList === true);
        const options = {
            url: query.pathname + query.search,
            preserveState: true,
            preserveScroll: true,
            props: { ...props, openedFromList },
        };
        if (replace || keepingDetail) router.replace(options);
        else router.push(options);
    }

    return {
        period,
        latest: yesterday,
        today: running ? today : undefined,
        compare: params.get('compare') !== 'off',
        shop: demoShops.find((s) => s.slug === params.get('shop'))?.name ?? demoShops[0].name,
        layout: layout === 'clarity' || layout === 'workspace' ? layout : 'precision',
        view,
        comparison: params.get('compare'),
        category: category && categories.includes(category) ? category : null,
        sort,
        ascending: !!order && !order.startsWith('-'),
        stock: params.get('stock') === 'out',
        sku,
        change,
        open: (id: string) => change({ sku: id }),
        close: () => {
            if (props.openedFromList) history.back();
            else change({ sku: null }, true);
        },
    };
}

export type Report = ReturnType<typeof useReport>;
