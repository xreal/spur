import { isToday, isoDay, lastDays, type PeriodScope } from '@/lib/period';

const presets = [7, 30, 90];

// The common ranges in one tap. A preset applies at once; only the calendar keeps a draft.
export default function PeriodPresets({ report }: { report: PeriodScope }) {
    const { period, change, latest, today } = report;
    const ending = period.to.getTime() === latest.getTime();
    return (
        <div className="segmented" role="group" aria-label="Quick periods">
            {today && (
                <button
                    aria-pressed={isToday(report)}
                    onClick={() => change({ from: isoDay(today), to: isoDay(today) })}
                >
                    Today
                </button>
            )}
            {presets.map((days) => (
                <button
                    key={days}
                    aria-label={'Last ' + days + ' days'}
                    aria-pressed={ending && period.from.getTime() === lastDays(days, latest).from.getTime()}
                    onClick={() => change({ from: isoDay(lastDays(days, latest).from), to: isoDay(latest) })}
                >
                    {days}D
                </button>
            ))}
        </div>
    );
}
