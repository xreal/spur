import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export type Stat = { label: string; icon: LucideIcon; value: string; delta?: ReactNode; detail?: ReactNode };

// A row of read-only figures that frame the chart below them: label, value, change, and one line of context.
export default function Stats({ items }: { items: Stat[] }) {
    return (
        <dl className="stats">
            {items.map(({ label, icon: Icon, value, delta, detail }) => (
                <div key={label}>
                    <dt>
                        <Icon size={15} />
                        {label}
                    </dt>
                    <dd className="stat-value">
                        {value}
                        {delta}
                    </dd>
                    {detail && <dd className="stat-detail">{detail}</dd>}
                </div>
            ))}
        </dl>
    );
}
