import { Head, usePage } from '@inertiajs/react';
import { Download, Star } from 'lucide-react';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import PageHeading from '@/components/PageHeading';
import DemoLayout from '@/layouts/DemoLayout';
import { number, percent } from '@/lib/format';
import useMediaQuery from '@/lib/useMediaQuery';
import OverviewScreen from '@/overview/OverviewScreen';
import { demoProducts, total, type Product } from '@/workspace/catalog';
import Inspector, { ProductFacts, StockInsights } from '@/workspace/Inspector';
import Performance from '@/workspace/Performance';
import ProductList from '@/workspace/ProductList';
import { describePeriod } from '@/lib/period';
import useLast from '@/lib/useLast';
import { useReport } from '@/workspace/report';
import useListKeys from '@/workspace/useListKeys';

function download(products: Product[]) {
    const data = [
        'SKU,Product,Views,Added to cart,Units sold,Out-of-stock views',
        ...products.map((p) => [p.sku, p.name, p.views, p.carts, p.units, p.unavailable].join(',')),
    ];
    const link = document.createElement('a');
    link.href = URL.createObjectURL(new Blob([data.join('\n')], { type: 'text/csv' }));
    link.download = 'products.csv';
    link.click();
    URL.revokeObjectURL(link.href);
}

export default function Workspace() {
    const { view, category } = useReport();
    const { name } = usePage<{ name: string }>().props;
    const title = category || (view === 'overview' ? 'Overview' : view === 'starred' ? 'Starred' : 'Products');
    return <Head title={title + ' · ' + name} />;
}

function DemoView({ children }: { children: ReactNode }) {
    const report = useReport();
    const phone = useMediaQuery('(max-width: 767px)');
    if (report.view === 'overview')
        return (
            <OverviewScreen report={report} phone={phone}>
                {children}
            </OverviewScreen>
        );
    return <ProductReport>{children}</ProductReport>;
}

// Inertia remounts the page on Back. Keep the report mounted for focus, scroll and drawer exit.
function ProductReport({ children }: { children: ReactNode }) {
    const report = useReport();
    const { view, layout, category, shop, sku, stock, period, open, close, change } = report;

    const [search, setSearch] = useState('');
    const { sort, ascending } = report;
    const storageKey = 'favorites:' + shop;
    const [starred, setStarred] = useState<Set<string>>(() => {
        try {
            return new Set<string>(localStorage.getItem(storageKey)?.split(',').filter(Boolean));
        } catch {
            return new Set<string>();
        }
    });
    function toggle(id: string) {
        const next = new Set(starred);
        if (next.has(id)) next.delete(id);
        else next.add(id);
        setStarred(next);
        try {
            localStorage.setItem(storageKey, [...next].join(','));
        } catch {
            /* Keep changes in memory. */
        }
    }

    const docked = useMediaQuery(
        layout === 'workspace'
            ? '(min-width: 1152px)'
            : layout === 'clarity'
              ? '(min-width: 1920px)'
              : '(min-width: 1680px)',
    );
    const phone = useMediaQuery('(max-width: 767px)');
    const all = useMemo(() => demoProducts(period, shop), [period, shop]);
    const group = useMemo(
        () =>
            all.filter(
                (p) =>
                    (!category || p.category === category) &&
                    (!stock || p.unavailable > 0) &&
                    (view !== 'starred' || starred.has(p.sku)),
            ),
        [all, category, stock, view, starred],
    );
    const products = group
        .filter((p) => (p.name + ' ' + p.sku).toLowerCase().includes(search.trim().toLowerCase()))
        .sort((a, b) => (a[sort] - b[sort]) * (ascending ? 1 : -1));
    const summary = total(group);
    const everything = total(all);
    const selected = all.find((p) => p.sku === sku);
    const shown = useLast(selected);
    const index = products.findIndex((p) => p.sku === sku);
    const titles: Record<string, string> = {
        overview: 'Top products',
        starred: 'Starred products',
        products: category ? 'Products' : 'All products',
    };

    useEffect(() => {
        setSearch('');
    }, [category, view, stock]);
    useListKeys({ docked, selected: sku, skus: products.map((p) => p.sku), open, close });

    const performance = group.length > 0 && <Performance report={report} products={group} phone={phone} />;

    return (
        <>
            <main className="content">
                {children}
                <PageHeading
                    report={report}
                    summary={
                        <>
                            <strong>{number(summary.views)}</strong> product views {describePeriod(report)}.{' '}
                            {percent(summary.unavailable / (summary.views || 1), 0)} were for sold-out items.
                        </>
                    }
                >
                    <button
                        className="control export"
                        aria-label="Export products"
                        disabled={!products.length}
                        onClick={() => download(products)}
                    >
                        <Download />
                        <span>Export</span>
                    </button>
                </PageHeading>
                {layout !== 'workspace' && performance}
                <ProductList
                    title={titles[view]}
                    count={products.length}
                    products={products}
                    selected={sku}
                    open={open}
                    controls={{
                        sort,
                        ascending,
                        setSort: (sort) => change({ sort }, true),
                        stock,
                        setStock: (out) => change({ stock: out ? 'out' : null, sku: null, sort: null }),
                        search,
                        setSearch,
                    }}
                    phone={phone}
                    star={{ starred, toggle }}
                    empty={
                        view === 'starred' && !starred.size ? (
                            <>
                                Star a product to keep it here.{' '}
                                <button onClick={() => change({ view: 'products' })}>View products</button>
                            </>
                        ) : (
                            <>
                                No products found.{' '}
                                <button
                                    onClick={() => {
                                        setSearch('');
                                        change({ category: null, stock: null });
                                    }}
                                >
                                    Clear filters
                                </button>
                            </>
                        )
                    }
                />
                {layout === 'workspace' && performance}
            </main>
            <Inspector
                sku={selected ? sku : null}
                docked={docked}
                previous={index > 0 ? () => open(products[index - 1].sku) : undefined}
                next={index >= 0 && index < products.length - 1 ? () => open(products[index + 1].sku) : undefined}
                close={close}
                idle={
                    <StockInsights
                        views={everything.views}
                        unavailable={everything.unavailable}
                        showAffected={() => change({ view: 'products', category: null, stock: 'out', sort: null })}
                        affected={all.toSorted((a, b) => b.unavailable - a.unavailable).slice(0, 3)}
                        open={open}
                    />
                }
            >
                {shown && (
                    <>
                        <div className="flex items-center justify-between gap-2">
                            <h3 aria-live="polite">{shown.name}</h3>
                            <button
                                className="icon"
                                aria-label="Star product"
                                aria-pressed={starred.has(shown.sku)}
                                onClick={() => toggle(shown.sku)}
                            >
                                <Star />
                            </button>
                        </div>
                        <p>
                            {shown.sku} · {shown.category}
                        </p>
                        <ProductFacts key={shown.sku} product={shown} shopUnavailable={everything.unavailable} />
                    </>
                )}
            </Inspector>
        </>
    );
}
Workspace.layout = (page: ReactNode) => (
    <DemoLayout>
        <DemoView>{page}</DemoView>
    </DemoLayout>
);
