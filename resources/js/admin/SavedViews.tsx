import { Popover } from '@base-ui/react/popover';
import { Link, router, useForm, usePage } from '@inertiajs/react';
import { Bookmark, ChevronDown, Plus, Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';
import { formatRange, isToday, lengthOf, parseDay, shift } from '@/lib/period';
import { screenOf } from './navigation';
import type { AdminProps } from './scope';

export type SavedView = { id: number; name: string; href: string };

type SavedPeriod = { days: number } | { from: string; to: string } | Record<string, never>;

/**
 * A member's shortcuts to screens as they filtered them. A period that ends with the last completed day, or is
 * today, moves with the calendar, so "the last 7 days" stays the last 7 days; any other period keeps its days.
 */
export default function SavedViews() {
    const { url, component, props } = usePage<AdminProps & { views?: SavedView[] }>();
    const { site, views = [] } = props;
    const screen = screenOf(component);
    const here = new URL(url, location.origin);
    const period = savedPeriod(here.searchParams, props);
    const form = useForm({ name: '' });
    const error = Object.values(form.errors)[0];

    function save(event: FormEvent) {
        event.preventDefault();
        const filters = new URLSearchParams(here.searchParams);
        filters.delete('from');
        filters.delete('to');
        form.transform((data) => ({ ...data, path: screen?.path ?? '', query: filters.toString(), ...period }));
        form.post(`/admin/${site.id}/views`, {
            only: ['views'],
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => form.reset(),
        });
    }

    function remove(view: SavedView) {
        router.delete(`/admin/${site.id}/views/${view.id}`, {
            only: ['views'],
            preserveScroll: true,
            preserveState: true,
        });
    }

    return (
        <Popover.Root>
            <Popover.Trigger className="control" aria-label="Saved views">
                <Bookmark />
                <span className="views-label">Views</span>
                <ChevronDown size={14} />
            </Popover.Trigger>
            <Popover.Portal>
                <Popover.Positioner align="end" sideOffset={7} collisionPadding={8} className="overlay">
                    <Popover.Popup className="floating saved-views">
                        <Popover.Title className="caption">Saved views</Popover.Title>
                        {views.length ? (
                            <ul>
                                {views.map((view) => (
                                    <li key={view.id}>
                                        <Link
                                            className="option"
                                            href={view.href}
                                            aria-current={sameLink(view.href, here) ? 'page' : undefined}
                                        >
                                            {view.name}
                                        </Link>
                                        <button
                                            className="icon"
                                            aria-label={'Delete ' + view.name}
                                            title="Delete"
                                            onClick={() => remove(view)}
                                        >
                                            <Trash2 size={15} />
                                        </button>
                                    </li>
                                ))}
                            </ul>
                        ) : (
                            <p className="views-empty">
                                Save a screen with its filters to come back to it in one click.
                            </p>
                        )}
                        <form className="views-form" onSubmit={save}>
                            <label htmlFor="view-name">
                                Save {screen?.label ?? 'this screen'} with its filters and {describe(period)}
                            </label>
                            <div className="flex gap-2">
                                <input
                                    id="view-name"
                                    className="control grow"
                                    value={form.data.name}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    placeholder="Name"
                                    maxLength={64}
                                    required
                                    aria-invalid={!!error || undefined}
                                    aria-describedby={error ? 'view-error' : undefined}
                                />
                                <button className="control primary" disabled={form.processing}>
                                    <Plus />
                                    Save
                                </button>
                            </div>
                            {error && (
                                <p id="view-error" className="views-error" role="alert">
                                    {error}
                                </p>
                            )}
                        </form>
                    </Popover.Popup>
                </Popover.Positioner>
            </Popover.Portal>
        </Popover.Root>
    );
}

// Without dates in the URL the screen shows its default period, and so will the view.
function savedPeriod(params: URLSearchParams, { period, today }: AdminProps): SavedPeriod {
    if (!params.get('from') || !params.get('to')) return {};
    const days = { from: parseDay(period.from), to: parseDay(period.to) };
    const day = parseDay(today);
    if (isToday({ period: days, today: day })) return { days: 0 };
    if (days.to.getTime() === shift(day, -1).getTime()) return { days: lengthOf(days) };
    return { from: period.from, to: period.to };
}

function describe(period: SavedPeriod) {
    if ('from' in period) return formatRange({ from: parseDay(period.from), to: parseDay(period.to) });
    if (!('days' in period)) return 'its default period';
    if (period.days === 0) return 'today';
    return period.days === 1 ? 'yesterday' : `the last ${period.days} days`;
}

const sorted = (params: URLSearchParams) => {
    const copy = new URLSearchParams(params);
    copy.sort();
    return copy.toString();
};

const sameLink = (href: string, here: URL) => {
    const link = new URL(href, location.origin);
    return link.pathname === here.pathname && sorted(link.searchParams) === sorted(here.searchParams);
};
