import { Dialog } from '@base-ui/react/dialog';
import { ArrowLeft, ArrowRight, ArrowUpRight, PackageOpen, X } from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';
import { number, percent } from '@/lib/format';
import useLast from '@/lib/useLast';
import { metrics, soldOutShare, type Metric, type ProductRow, type Totals } from './metrics';

type Props = {
    /** The selected product, or null when nothing is selected. */
    sku: string | null;
    docked: boolean;
    previous?: () => void;
    next?: () => void;
    close: () => void;
    /** The selection's details. Keep showing the last product while a closing drawer leaves. */
    children: ReactNode;
    /** What a docked inspector shows without a selection. */
    idle?: ReactNode;
};

/**
 * The detail beside or over a product list. Docked from wide screens on, it never takes the focus; as a drawer it
 * holds the focus and gives it back to the row that opened it.
 */
export default function Inspector({ sku, docked, previous, next, close, children, idle }: Props) {
    const heading = useRef<HTMLHeadingElement>(null);
    const prior = useRef({ sku, docked });
    const shown = useLast(sku ?? undefined);
    const trigger = (id: string | null) =>
        document.getElementById('row-' + id) ?? document.getElementById('product-list');

    useEffect(() => {
        const before = prior.current;
        prior.current = { sku, docked };
        if (!sku && before.sku && docked) trigger(before.sku)?.focus({ preventScroll: true });
        if (sku && docked && !before.docked) heading.current?.focus({ preventScroll: true });
    }, [sku, docked]);

    const content = (
        <>
            <header className="inspector-head">
                <h2 tabIndex={-1} ref={heading}>
                    Product details
                </h2>
                <div className="ms-auto flex items-center">
                    <button className="icon" aria-label="Previous product" disabled={!previous} onClick={previous}>
                        <ArrowLeft />
                    </button>
                    <button className="icon" aria-label="Next product" disabled={!next} onClick={next}>
                        <ArrowRight />
                    </button>
                    <button className="icon" aria-label="Close details" onClick={close}>
                        <X />
                    </button>
                </div>
            </header>
            <div className="inspector-body">{children}</div>
        </>
    );
    if (docked)
        return (
            <aside className="inspector" aria-label="Inspector">
                {sku ? content : idle && <div className="inspector-body">{idle}</div>}
            </aside>
        );
    return (
        <Dialog.Root
            open={!!sku}
            onOpenChange={(open) => {
                if (!open) close();
            }}
        >
            <Dialog.Portal>
                <Dialog.Backdrop className="backdrop" />
                <Dialog.Popup
                    className="drawer inspector"
                    initialFocus={heading}
                    finalFocus={() => trigger(shown ?? null)}
                >
                    <Dialog.Title className="sr-only">Product details</Dialog.Title>
                    {content}
                </Dialog.Popup>
            </Dialog.Portal>
        </Dialog.Root>
    );
}

/**
 * A product's figures and what its sold-out views mean twice over: as a share of its own views, and as its part
 * of the shop's sold-out views. Missing figures stay a dash.
 */
export function ProductFacts({ product, shopUnavailable }: { product: Partial<Totals>; shopUnavailable?: number }) {
    const { views = 0, unavailable = 0 } = product;
    const share = soldOutShare({ views, unavailable });
    return (
        <>
            <dl>
                {(Object.keys(metrics) as Metric[]).map((key) => (
                    <div key={key}>
                        <dt>{metrics[key]}</dt>
                        <dd>{product[key] === undefined ? '–' : number(product[key])}</dd>
                    </div>
                ))}
            </dl>
            <div className="insight">
                <PackageOpen size={18} />
                <strong>Stock availability</strong>
                <p>
                    {unavailable && share !== null ? (
                        <>
                            {percent(share, 0)} of views were for sold-out stock.
                            {!!shopUnavailable && (
                                <>
                                    {' '}
                                    This accounts for {percent(unavailable / shopUnavailable, 0)} of the shop’s
                                    out-of-stock views.
                                </>
                            )}
                        </>
                    ) : (
                        'No views recorded while this product was out of stock.'
                    )}
                </p>
            </div>
        </>
    );
}

/** The shop's sold-out views at a glance, with the way to the affected products. */
export function StockInsights({
    views,
    unavailable,
    showAffected,
    affected = [],
    open,
}: {
    views: number;
    unavailable: number;
    showAffected: () => void;
    affected?: ProductRow[];
    open?: (sku: string) => void;
}) {
    const share = soldOutShare({ views, unavailable });
    return (
        <>
            <h2>Stock insights</h2>
            {share === null ? (
                <p>No product views in this period.</p>
            ) : (
                <>
                    <div className="stock-total">{percent(share, 0)}</div>
                    <p>of product views were for sold-out items.</p>
                    <div className="meter">
                        <div style={{ width: share * 100 + '%' }} />
                    </div>
                    <p>
                        {number(unavailable)} of {number(views)} views
                    </p>
                    {unavailable > 0 && (
                        <button className="control mt-5" onClick={showAffected}>
                            See affected products <ArrowUpRight />
                        </button>
                    )}
                </>
            )}
            {open && affected.length > 0 && (
                <section className="affected">
                    <h2>Most affected</h2>
                    <p>Views while out of stock</p>
                    {affected.map((item) => (
                        <button key={item.sku} onClick={() => open(item.sku)}>
                            {item.name ?? item.sku}
                            <strong>{number(item.unavailable)}</strong>
                        </button>
                    ))}
                </section>
            )}
        </>
    );
}
