import { Popover } from '@base-ui/react/popover';
import { lazy, Suspense, useState } from 'react';
import { CalendarDays, ChevronDown, Check } from 'lucide-react';
import type { DateRange } from '@daypicker/react';
import { formatDay } from '@/lib/format';
import { dated, isoDay, lastDays, maxDays, type PeriodScope } from '@/lib/period';

const Calendar = lazy(async () => {
    const [picker] = await Promise.all([import('@daypicker/react'), import('@daypicker/react/style.css')]);
    return { default: picker.DayPicker };
});

export default function PeriodPicker({ report }: { report: PeriodScope }) {
    const { period, change, compare, latest, today, comparing } = report;
    const last = today ?? latest;
    const [open, setOpen] = useState(false);
    const [draft, setDraft] = useState<DateRange | undefined>(period);
    const [comparison, setComparison] = useState(compare);
    const [month, setMonth] = useState(period.to);
    const year = period.from.getFullYear() === period.to.getFullYear() ? '' : ', ' + period.from.getFullYear();

    return (
        <Popover.Root
            open={open}
            onOpenChange={(next) => {
                if (next) {
                    setDraft(period);
                    setComparison(compare);
                    setMonth(period.to);
                }
                setOpen(next);
            }}
        >
            <Popover.Trigger className="control period" aria-label="Select date range">
                <CalendarDays />
                {period.from.getTime() === period.to.getTime() ? (
                    <>
                        {period.to.toLocaleDateString('en-US', { weekday: 'short' })}, {dated(period)}
                    </>
                ) : (
                    <>
                        {formatDay(period.from)}
                        {year} – {formatDay(period.to)}, {period.to.getFullYear()}
                    </>
                )}
                <ChevronDown size={14} />
            </Popover.Trigger>
            <Popover.Portal>
                <Popover.Positioner
                    align={comparing ? 'start' : 'end'}
                    sideOffset={7}
                    collisionPadding={8}
                    className="overlay"
                >
                    <Popover.Popup className="floating dates">
                        <Popover.Title>Reporting period</Popover.Title>
                        <p className="range-hint">
                            {draft?.from
                                ? formatDay(draft.from) + ' – ' + (draft.to ? formatDay(draft.to) : 'Choose end date')
                                : 'Select up to ' + maxDays + ' days'}
                        </p>
                        <div className="flex gap-2 my-3">
                            {[7, 30, 90].map((days) => (
                                <button
                                    key={days}
                                    className="control grow"
                                    aria-pressed={
                                        draft?.from?.getTime() === lastDays(days, latest).from.getTime() &&
                                        draft?.to?.getTime() === latest.getTime()
                                    }
                                    onClick={() => {
                                        setDraft(lastDays(days, latest));
                                        setMonth(latest);
                                    }}
                                >
                                    {days} days
                                </button>
                            ))}
                        </div>
                        <Suspense fallback={<div className="h-80">Loading calendar…</div>}>
                            <Calendar
                                mode="range"
                                resetOnSelect
                                month={month}
                                onMonthChange={setMonth}
                                selected={draft}
                                onSelect={setDraft}
                                endMonth={last}
                                max={maxDays - 1}
                                disabled={{ after: last }}
                            />
                        </Suspense>
                        {!comparing && (
                            <label className="compare">
                                <input
                                    type="checkbox"
                                    checked={comparison}
                                    onChange={(e) => setComparison(e.target.checked)}
                                />
                                Compare to previous period
                            </label>
                        )}
                        <footer className="flex justify-end gap-2">
                            <Popover.Close className="control">Cancel</Popover.Close>
                            <button
                                className="control primary"
                                disabled={!draft?.from || !draft.to}
                                onClick={() => {
                                    if (!draft?.from || !draft.to) return;
                                    change({
                                        from: isoDay(draft.from),
                                        to: isoDay(draft.to),
                                        ...(comparing ? {} : { compare: comparison ? null : 'off' }),
                                    });
                                    setOpen(false);
                                }}
                            >
                                <Check />
                                Apply
                            </button>
                        </footer>
                    </Popover.Popup>
                </Popover.Positioner>
            </Popover.Portal>
        </Popover.Root>
    );
}
