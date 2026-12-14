import { ArrowDown, ArrowUp, ChevronRight, Search, SlidersHorizontal, Star, X } from 'lucide-react';
import type { ReactNode } from 'react';
import Options from '@/components/Options';
import { number } from '@/lib/format';
import { soldOutShare, type Metric, type ProductRow } from './metrics';

/** How a list is ordered and narrowed. Sorting names a metric, with a leading minus for the highest first. */
export type ListControls = {
    sort: Metric;
    ascending: boolean;
    setSort: (sort: string) => void;
    stock: boolean;
    setStock: (out: boolean) => void;
    search: string;
    setSearch: (value: string) => void;
};

type Props = {
    title: string;
    /** How many products match, beyond the rows shown. */
    count: number;
    products: ProductRow[];
    selected: string | null;
    open: (sku: string) => void;
    controls: ListControls;
    phone: boolean;
    star?: { starred: Set<string>; toggle: (sku: string) => void };
    empty: ReactNode;
    footer?: ReactNode;
};

export default function ProductList({
    title,
    count,
    products,
    selected,
    open,
    controls,
    phone,
    star,
    empty,
    footer,
}: Props) {
    const { sort, ascending, setSort, stock, setStock, search, setSearch } = controls;
    function column(key: Metric, label: string) {
        const active = sort === key;
        return (
            <th className={'col-' + key} aria-sort={active ? (ascending ? 'ascending' : 'descending') : undefined}>
                <button onClick={() => setSort(active && !ascending ? key : '-' + key)}>
                    {label} {active && (ascending ? <ArrowUp /> : <ArrowDown />)}
                </button>
            </th>
        );
    }

    return (
        <section className="panel product-list">
            <header className="list-tools">
                <h2 id="product-list" tabIndex={-1}>
                    {stock ? 'Affected products' : title}
                    <span>{number(count)}</span>
                </h2>
                <label className="search">
                    <Search />
                    <input
                        type="search"
                        aria-label="Search products"
                        placeholder="Search products…"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                    />
                </label>
                <Options
                    label="Filter products"
                    items={[
                        { value: 'all', label: 'All products' },
                        { value: 'out', label: 'Out-of-stock views' },
                    ]}
                    value={stock ? 'out' : 'all'}
                    onChange={(value) => setStock(value === 'out')}
                >
                    <SlidersHorizontal />
                    Filter
                </Options>
            </header>
            {stock && (
                <button className="chip" onClick={() => setStock(false)}>
                    Out-of-stock views <X size={14} />
                </button>
            )}
            {products.length ? (
                <table>
                    <thead>
                        <tr>
                            <th>Product</th>
                            {phone && stock ? column('unavailable', 'Sold-out views') : column('views', 'Views')}
                            {!phone && (
                                <>
                                    {column('carts', 'Added to cart')}
                                    {column('units', 'Units sold')}
                                    {column('unavailable', 'Sold-out views')}
                                </>
                            )}
                            {star && <th aria-label="Starred" />}
                            <th aria-label="Inspect" />
                        </tr>
                    </thead>
                    <tbody>
                        {products.map((product) => {
                            const rate = Math.round((soldOutShare(product) ?? 0) * 100);
                            return (
                                <tr key={product.sku} data-selected={selected === product.sku}>
                                    <td>
                                        <button
                                            className="product"
                                            id={'row-' + product.sku}
                                            onClick={() => open(product.sku)}
                                            aria-expanded={selected === product.sku}
                                        >
                                            <span>
                                                {product.name ?? <span className="code">{product.sku}</span>}
                                                {product.name && <small>{product.sku}</small>}
                                            </span>
                                        </button>
                                    </td>
                                    <td>{number(phone && stock ? product.unavailable : product.views)}</td>
                                    {!phone && (
                                        <>
                                            <td className="col-carts">{number(product.carts)}</td>
                                            <td className="col-units">{number(product.units)}</td>
                                            <td className="col-unavailable">
                                                <span className="stock-rate" data-high={rate >= 40}>
                                                    <span className="stock-count">{number(product.unavailable)}</span>
                                                    <span className="meter">
                                                        <span style={{ width: rate + '%' }} />
                                                    </span>
                                                    <span className="stock-percent">{rate}%</span>
                                                </span>
                                            </td>
                                        </>
                                    )}
                                    {star && (
                                        <td className="star">
                                            <button
                                                className="icon"
                                                aria-pressed={star.starred.has(product.sku)}
                                                aria-label={'Star ' + (product.name ?? product.sku)}
                                                onClick={() => star.toggle(product.sku)}
                                            >
                                                <Star />
                                            </button>
                                        </td>
                                    )}
                                    <td className="arrow">
                                        <ChevronRight />
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            ) : (
                <div className="empty">{empty}</div>
            )}
            {footer}
        </section>
    );
}
