import { useMemo } from 'react';
import { router, usePage } from '@inertiajs/react';
import { readPeriod, shift } from '@/lib/period';
import { metrics, type Metric } from './metrics';

export const categories = ['Seating', 'Lighting', 'Tables'];
// Demo shops of very different sizes, so volume-dependent views can be seen side by side.
export const demoShops = [
    { slug: null, name: 'Forma Studio' },
    { slug: 'atelier', name: 'Atelier Oslo' },
    { slug: 'nordhaus', name: 'Nordhaus Home' },
];

// The demo reports complete days only.
export const yesterday = shift(new Date(), -1);

type Changes = Partial<
    Record<
        'shop' | 'from' | 'to' | 'compare' | 'sku' | 'category' | 'view' | 'layout' | 'stock' | 'sort',
        string | null
    >
>;

export function useReport() {
    const { url, props } = usePage();
    const params = new URL(url, location.origin).searchParams;
    const period = useMemo(() => readPeriod(params, yesterday), [params.get('from'), params.get('to')]);
    const layout = params.get('layout');
    const view = params.get('view');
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
        compare: params.get('compare') !== 'off',
        shop: demoShops.find((s) => s.slug === params.get('shop'))?.name ?? demoShops[0].name,
        layout: layout === 'clarity' || layout === 'workspace' ? layout : 'precision',
        view: view === 'products' || view === 'starred' ? view : 'overview',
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
