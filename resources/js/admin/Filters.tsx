import { router, usePage } from '@inertiajs/react';
import { X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import Segmented from '@/components/Segmented';
import type { Device } from './health';

type Values = Record<string, string>;

const same = (a: Values, b: Values) => Object.keys({ ...a, ...b }).every((key) => a[key] === b[key]);

/**
 * Filters live in the URL, so a narrowed view can be shared. A choice shows at once; the server answers with the
 * filter it applied and the props it narrows, and only those reload. An empty value removes the filter.
 */
export function useFilters<T extends Values>(served: T) {
    const { url } = usePage();
    const [shown, setShown] = useState(served);
    const [answered, setAnswered] = useState(served);
    if (!same(served, answered)) {
        setAnswered(served);
        setShown(served);
    }
    function change(changes: Partial<T>, only: string[]) {
        const next = { ...shown, ...changes };
        if (same(next, shown)) return;
        setShown(next);
        const target = new URL(url, location.origin);
        for (const [key, value] of Object.entries(changes)) {
            if (value) target.searchParams.set(key, value);
            else target.searchParams.delete(key);
        }
        router.visit(target.pathname + target.search, {
            only: ['filter', ...only],
            preserveState: true,
            preserveScroll: true,
            replace: true,
        });
    }
    return [shown, change] as const;
}

const devices: { value: Device; label: string }[] = [
    { value: '', label: 'All' },
    { value: 'mobile', label: 'Mobile' },
    { value: 'desktop', label: 'Desktop' },
    { value: 'tablet', label: 'Tablet' },
];

export function DeviceChoice({ device, choose }: { device: Device; choose: (device: Device) => void }) {
    return <Segmented label="Device" options={devices} value={device} onChange={choose} />;
}

/** A filter in force, named the way the screen speaks of it; pressing it removes the filter. */
export function FilterChip({ name, children, clear }: { name: string; children: ReactNode; clear: () => void }) {
    return (
        <button className="chip" onClick={clear} aria-label={`Remove filter ${name}`}>
            <span>
                {name}: <strong>{children}</strong>
            </span>
            <X size={14} />
        </button>
    );
}

/** The filters of a screen above its lists: what is in force first, the controls after. */
export function FilterBar({ children }: { children: ReactNode }) {
    return (
        <div className="filter-bar" role="group" aria-label="Filters">
            {children}
        </div>
    );
}
