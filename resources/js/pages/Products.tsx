import { Deferred, Head, router, usePage } from '@inertiajs/react';
import { ArrowLeft, ArrowRight, RotateCw } from 'lucide-react';
import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import Loads from '@/admin/Loads';
import type { ProductDetail, ProductPage, Stock } from '@/admin/products';
import { isCurrent, useScope, type AdminProps } from '@/admin/scope';
import PageHeading from '@/components/PageHeading';
import { compact, number, percent } from '@/lib/format';
import { describePeriod, parseDay } from '@/lib/period';
import useLast from '@/lib/useLast';
import useMediaQuery from '@/lib/useMediaQuery';
import Inspector, { ProductFacts, StockInsights } from '@/workspace/Inspector';
import { metrics, type Metric, type Totals } from '@/workspace/metrics';
import ProductList from '@/workspace/ProductList';
import useListKeys from '@/workspace/useListKeys';

const Trend = lazy(() => import('@/charts/Trend'));

type Props = AdminProps & {
    stock?: Stock;
    products?: ProductPage;
    /** Null without a selected product. */
    detail?: ProductDetail | null;
};

export default function Products({ site, period, stock, products, detail }: Props) {
    const scope = useScope();
    const list = useListState();
    const phone = useMediaQuery('(max-width: 767px)');
    const docked = useMediaQuery('(min-width: 1680px)');
    const rows = products?.products ?? [];
    const index = rows.findIndex((p) => p.sku === list.selected);
    const row = rows[index];
    // A late answer for another product or period never shows under the current title.
    const current = detail && detail.sku === list.selected && isCurrent(detail, period) ? detail : undefined;
    const shop = stock && isCurrent(stock, period) ? stock : undefined;
    const filter = products?.filter;

    useListKeys({ docked, selected: list.selected, skus: rows.map((p) => p.sku), open: list.open, close: list.close });

    return (
        <>
            <main className="content">
                <Head title={'Products · ' + site.name} />
                <PageHeading report={scope} summary={shop && <StockSummary stock={shop} />} />
                <Loads prop="products" title="Products" height={320}>
                    {products && filter && (
                        <ProductList
                            title="All products"
                            count={products.matches}
                            products={rows}
                            selected={list.selected}
                            open={list.open}
                            controls={{
                                sort: filter.sort,
                                ascending: filter.ascending,
                                setSort: (sort) => list.change({ sort }, true),
                                stock: filter.outOfStock,
                                setStock: (out) => list.change({ stock: out ? 'out' : null, sort: null }),
                                search: list.search,
                                setSearch: list.setSearch,
                            }}
                            phone={phone}
                            empty={
                                filter.outOfStock || filter.search ? (
                                    <>
                                        No products match. <button onClick={list.clear}>Clear filters</button>
                                    </>
                                ) : (
                                    'No product views in this period.'
                                )
                            }
                            footer={
                                <Pages
                                    page={filter.page}
                                    perPage={filter.perPage}
                                    matches={products.matches}
                                    go={(page) => list.change({ page: page > 1 ? String(page) : null }, true)}
                                />
                            }
                        />
                    )}
                </Loads>
            </main>
            <Inspector
                sku={list.selected}
                docked={docked}
                previous={index > 0 ? () => list.open(rows[index - 1].sku) : undefined}
                next={index >= 0 && index < rows.length - 1 ? () => list.open(rows[index + 1].sku) : undefined}
                close={list.close}
                idle={
                    shop && (
                        <StockInsights
                            views={shop.current.views}
                            unavailable={shop.current.unavailable}
                            showAffected={() => list.change({ stock: 'out', sort: null })}
                        />
                    )
                }
            >
                <Selection sku={list.selected} row={row} detail={current} shop={shop} compare={scope.compare} />
            </Inspector>
        </>
    );
}
Products.layout = adminLayout;

function StockSummary({ stock }: { stock: Stock }) {
    const scope = useScope(stock.period);
    const { views, unavailable } = stock.current;
    if (!views) return <>No product views {describePeriod(scope)}.</>;
    return (
        <>
            <strong>{number(views)}</strong> product views {describePeriod(scope)}. {percent(unavailable / views, 0)}{' '}
            were for sold-out items.
        </>
    );
}

/**
 * The selected product: its title and the row's figures at once, its days once they arrive. The last product
 * stays while a closing drawer leaves.
 */
function Selection({
    sku,
    row,
    detail,
    shop,
    compare,
}: {
    sku: string | null;
    row?: Totals;
    detail?: ProductDetail;
    shop?: Stock;
    compare: boolean;
}) {
    const shown = useLast(sku ?? undefined);
    if (!shown) return null;
    const figures = detail?.current ?? row;
    return (
        <>
            <h3 aria-live="polite">{shown}</h3>
            {figures ? (
                <ProductFacts
                    key={shown}
                    product={figures}
                    shopUnavailable={(detail?.shop ?? shop)?.current.unavailable}
                />
            ) : (
                <p role="status">Loading product…</p>
            )}
            <Deferred
                data="detail"
                fallback={<p role="status">Loading daily views…</p>}
                rescue={({ reloading }) => (
                    <p role="alert">
                        The daily views could not be loaded.{' '}
                        <button
                            className="control"
                            disabled={reloading}
                            onClick={() => router.reload({ only: ['detail'] })}
                        >
                            <RotateCw />
                            Try again
                        </button>
                    </p>
                )}
            >
                {detail ? <Days detail={detail} compare={compare} /> : <p role="status">Loading daily views…</p>}
            </Deferred>
        </>
    );
}

// Sold-out views tell when the problem began; a product never sold out shows how often it was seen.
function Days({ detail, compare }: { detail: ProductDetail; compare: boolean }) {
    const metric: Metric = detail.current.unavailable > 0 ? 'unavailable' : 'views';
    const days = detail.days.map((day) => ({
        date: parseDay(day.date),
        value: day.current[metric],
        previous: day.previous[metric],
    }));
    return (
        <section className="product-days" aria-label={metrics[metric] + ' by day'}>
            <h4>{metrics[metric]} by day</h4>
            <Suspense fallback={<div className="chart" style={{ height: 160 }} />}>
                <Trend
                    days={days}
                    label={metrics[metric] + ' by day'}
                    format={number}
                    axis={compact}
                    compare={compare}
                    height={160}
                />
            </Suspense>
        </section>
    );
}

function Pages({
    page,
    perPage,
    matches,
    go,
}: {
    page: number;
    perPage: number;
    matches: number;
    go: (page: number) => void;
}) {
    const last = Math.ceil(matches / perPage);
    if (last <= 1) return null;
    return (
        <nav className="list-pages" aria-label="Pages">
            <span>
                {number(Math.min((page - 1) * perPage + 1, matches))}–{number(Math.min(page * perPage, matches))} of{' '}
                {number(matches)}
            </span>
            <button className="control" disabled={page <= 1} onClick={() => go(page - 1)}>
                <ArrowLeft />
                Previous
            </button>
            <button className="control" disabled={page >= last} onClick={() => go(page + 1)}>
                Next
                <ArrowRight />
            </button>
        </nav>
    );
}

const returnFocus = 'products:return-focus';

type ListChanges = Partial<Record<'sku' | 'stock' | 'sort' | 'page' | 'search', string | null>>;

/**
 * The list lives in the URL, so a filtered view can be shared. Changing the list reloads it alone and starts at
 * its first page; selecting a product loads only its detail. The first selection adds a history entry and Back
 * closes it; moving to another product replaces that entry.
 */
function useListState() {
    const { url } = usePage();
    const params = new URL(url, location.origin).searchParams;
    const selected = params.get('sku');
    const search = params.get('search') ?? '';
    const openedFromList = useRef(false);
    const loadingDetail = useRef<{ cancel: () => void }>(undefined);
    const typing = useRef<number>(undefined);
    const [query, setQuery] = useState(search);
    const [searched, setSearched] = useState(search);
    if (search !== searched) {
        setSearched(search);
        setQuery(search);
    }

    useEffect(() => () => clearTimeout(typing.current), []);
    // Back closes the detail by returning to the list's own history entry, which Inertia renders anew; the entry
    // remembers the row that opened the detail, so the focus goes back to it.
    useEffect(() => {
        const trigger = router.restore(returnFocus);
        if (selected || typeof trigger !== 'string') return;
        router.remember(null, returnFocus);
        document.getElementById('row-' + trigger)?.focus({ preventScroll: true });
    }, [selected]);

    function urlWith(changes: ListChanges) {
        const next = new URL(url, location.origin);
        for (const [key, value] of Object.entries(changes)) {
            if (value) next.searchParams.set(key, value);
            else next.searchParams.delete(key);
        }
        return next.pathname + next.search;
    }
    function change(changes: ListChanges, replace = false) {
        openedFromList.current = false;
        router.visit(urlWith({ page: null, ...changes }), {
            only: ['products'],
            preserveState: true,
            preserveScroll: true,
            replace,
        });
    }
    // Reloads run side by side, so the detail of a product left behind is dropped before it can land.
    function loadDetail() {
        loadingDetail.current?.cancel();
        router.reload({ only: ['detail'], onCancelToken: (token) => (loadingDetail.current = token) });
    }
    // The selection moves at once, in the browser alone; only the detail comes from the server after it.
    function select(sku: string | null, replace: boolean) {
        loadingDetail.current?.cancel();
        const visit = { url: urlWith({ sku }), preserveState: true, preserveScroll: true };
        const load = sku ? { onSuccess: loadDetail } : {};
        if (replace) router.replace({ ...visit, ...load });
        else router.push({ ...visit, ...load });
    }

    return {
        selected,
        search: query,
        change,
        clear: () => change({ stock: null, search: null, sort: null }),
        setSearch: (value: string) => {
            setQuery(value);
            clearTimeout(typing.current);
            typing.current = window.setTimeout(() => change({ search: value.trim() || null }, true), 300);
        },
        open: (sku: string) => {
            if (!selected) {
                openedFromList.current = true;
                router.remember(sku, returnFocus);
            }
            select(sku, !!selected);
        },
        close: () => {
            if (openedFromList.current) {
                openedFromList.current = false;
                history.back();
            } else select(null, true);
        },
    };
}
