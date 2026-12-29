import { PackageX } from 'lucide-react';
import { AttentionRow } from '@/admin/Attention';
import { number, percent } from '@/lib/format';
import { soldOutViews, type Name, type Overview } from './overview';

/**
 * How many product views met a sold-out item. They are counted only where the shop sends its stock, and a
 * handful of them is nothing to tell. The way to the products is a link in the app and a button in the demo.
 */
export default function SoldOut({
    overview,
    names,
    href,
    open,
}: {
    overview: Overview;
    names: Name[];
    href?: string;
    open?: () => void;
}) {
    const { views, unavailable } = overview.current.stock;
    const missed = soldOutViews(overview.current);
    const before = overview.against
        .map((stretch, i) => ({ name: names[i], share: soldOutViews(stretch) }))
        .filter(({ share }) => share !== null)
        .map(({ name, share }, i) => (i ? name.inText : name.name) + ' ' + percent(share!, 0));
    return (
        <AttentionRow
            icon={<PackageX size={18} />}
            title={percent(missed ?? 0, 0) + ' of product views met a sold-out item.'}
            detail={`${number(unavailable)} of ${number(views)} views.${before.length ? ' ' + before.join(', ') + '.' : ''}`}
            action={{ label: 'Affected products', href, open }}
        />
    );
}
