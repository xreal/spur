import { ChevronDown } from 'lucide-react';
import { lazy, Suspense, useState } from 'react';
import type { Monitor, MonitorLatency, VitalKey, VitalsSummary } from '@/admin/health';
import Options from '@/components/Options';
import Panel, { PanelMessage } from '@/components/Panel';
import { number } from '@/lib/format';
import { parseDay } from '@/lib/period';
import { vitalNames } from '@/overview/Vitals';

const Trend = lazy(() => import('@/charts/Trend'));

const height = 200;
const ms = (value: number) => number(Math.round(value)) + ' ms';

function Chart(props: Parameters<typeof Trend>[0]) {
    return (
        <div className="chart">
            <Suspense fallback={<div style={{ height }} />}>
                <Trend {...props} height={height} />
            </Suspense>
        </div>
    );
}

/** How fast one monitored page answered on each day of the period: the 95th percentile of passing checks. */
export function ResponseTimes({ monitors, latency }: { monitors: Monitor[]; latency: MonitorLatency[] }) {
    const [chosen, choose] = useState(monitors[0]?.id);
    const monitor = monitors.find((m) => m.id === chosen) ?? monitors[0];
    const days = latency.find((l) => l.monitorId === monitor?.id)?.days ?? [];
    const measured = days.some((day) => day.checks > 0);
    return (
        <Panel
            title="Response time"
            className="response-times"
            aside={
                monitors.length > 1 &&
                monitor && (
                    <Options
                        label="Monitor"
                        value={String(monitor.id)}
                        items={monitors.map((m) => ({ label: m.name, value: String(m.id) }))}
                        onChange={(id) => choose(Number(id))}
                    >
                        {monitor.name}
                        <ChevronDown size={14} />
                    </Options>
                )
            }
        >
            {measured ? (
                <>
                    <p className="panel-lead">95th percentile of passing checks, by day</p>
                    <Chart
                        days={days.map((day) => ({
                            date: parseDay(day.date),
                            value: day.checks ? day.p95 : null,
                            previous: null,
                        }))}
                        label={'Response time of ' + monitor.name + ' by day, 95th percentile'}
                        format={ms}
                        axis={ms}
                        compare={false}
                    />
                </>
            ) : (
                <PanelMessage>
                    {monitors.length ? 'No passing checks in this period.' : 'Watch a page to see how fast it answers.'}
                </PanelMessage>
            )}
        </Panel>
    );
}

const vitalKeys: VitalKey[] = ['lcp', 'inp', 'cls', 'ttfb'];

/** One vital's 75th percentile by day, against the previous period when comparing. */
export function VitalsByDay({ summary, compare }: { summary: VitalsSummary; compare: boolean }) {
    const [vital, setVital] = useState<VitalKey>('lcp');
    const { name, label, format } = vitalNames[vital];
    const reading = (day: VitalsSummary['days'][number]['current']) => (day[vital].rating ? day[vital].p75 : null);
    const measured = summary.days.some((day) => reading(day.current) !== null);
    return (
        <Panel
            title="Vitals by day"
            className="vitals-days"
            aside={
                <Options
                    label="Vital"
                    value={vital}
                    items={vitalKeys.map((key) => ({
                        label: vitalNames[key].name + ' · ' + vitalNames[key].label,
                        value: key,
                    }))}
                    onChange={(key) => setVital(key as VitalKey)}
                >
                    {name}
                    <ChevronDown size={14} />
                </Options>
            }
        >
            {measured ? (
                <>
                    <p className="panel-lead">{label}, 75th percentile</p>
                    <Chart
                        days={summary.days.map((day) => ({
                            date: parseDay(day.date),
                            value: reading(day.current),
                            previous: reading(day.previous),
                        }))}
                        label={name + ' by day, 75th percentile'}
                        format={format}
                        axis={format}
                        compare={compare}
                    />
                </>
            ) : (
                <PanelMessage>No page load measured {name} in this period.</PanelMessage>
            )}
        </Panel>
    );
}
