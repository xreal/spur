import { isToday, isoDay, lastDays, type PeriodScope } from '@/lib/period';
import Segmented from './Segmented';

const lengths = ['7', '30', '90'] as const;

// The common ranges in one tap. A preset applies at once; only the calendar keeps a draft.
export default function PeriodPresets({ report }: { report: PeriodScope }) {
    const { period, change, latest, today } = report;
    const ending = period.to.getTime() === latest.getTime();
    const starts = (days: string) => period.from.getTime() === lastDays(Number(days), latest).from.getTime();
    const presets = lengths.map((days) => ({ value: days, label: days + 'D', name: 'Last ' + days + ' days' }));

    function choose(preset: 'today' | (typeof lengths)[number]) {
        const chosen = preset === 'today' && today ? { from: today, to: today } : lastDays(Number(preset), latest);
        change({ from: isoDay(chosen.from), to: isoDay(chosen.to) });
    }

    return (
        <Segmented
            label="Quick periods"
            options={today ? [{ value: 'today', label: 'Today' }, ...presets] : presets}
            value={isToday(report) ? 'today' : ending ? lengths.find(starts) : undefined}
            onChange={choose}
        />
    );
}
