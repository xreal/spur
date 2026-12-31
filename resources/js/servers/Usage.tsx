import { ArrowDownToLine, ArrowUpFromLine, Cpu, HardDrive, MemoryStick, type LucideIcon } from 'lucide-react';
import { lazy, Suspense, useMemo, useState } from 'react';
import {
    diskTone,
    usedShare,
    type ContainerUsage,
    type Server,
    type ServerPoint,
    type ServerUsage,
    type Span,
} from '@/admin/servers';
import BarList from '@/charts/BarList';
import Panel, { PanelMessage } from '@/components/Panel';
import Segmented from '@/components/Segmented';
import { bytes, formatMoment, number, percent } from '@/lib/format';

const Trend = lazy(() => import('@/charts/Trend'));

const chartHeight = 220;

const spans: { value: Span; label: string }[] = [
    { value: 'day', label: '24 hours' },
    { value: 'week', label: '7 days' },
    { value: 'month', label: '30 days' },
];

export function SpanChoice({ span, choose }: { span: Span; choose: (span: Span) => void }) {
    return <Segmented label="Time shown" options={spans} value={span} onChange={choose} />;
}

type Metric = {
    label: string;
    icon: LucideIcon;
    value: (point: ServerPoint) => number;
    format: (value: number) => string;
};

const share = (basisPoints: number) => percent(basisPoints / 10_000, basisPoints > 0 && basisPoints < 1000 ? 1 : 0);
const perSecond = (rate: number) => bytes(rate) + '/s';

const metrics: Metric[] = [
    { label: 'CPU', icon: Cpu, value: (p) => p.cpu, format: share },
    { label: 'Memory', icon: MemoryStick, value: (p) => p.memory, format: bytes },
    { label: 'Sent', icon: ArrowUpFromLine, value: (p) => p.sent, format: perSecond },
    { label: 'Received', icon: ArrowDownToLine, value: (p) => p.received, format: perSecond },
    { label: 'Written to disk', icon: HardDrive, value: (p) => p.written, format: perSecond },
];

const momentOf = (at: Date) => formatMoment(at.toISOString());

const mean = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length;

/** One server over time: the average of each figure, then the curve of the one chosen. A gap is a time it was silent. */
export function UsageTrend({ usage, name }: { usage: ServerUsage; name: string }) {
    const [selected, select] = useState(0);
    const metric = metrics[selected];
    const measured = usage.points.filter((point) => point.measured);
    const steps = useMemo(
        () =>
            usage.points.map((point) => ({
                date: new Date(point.at),
                value: point.measured ? metric.value(point) : null,
                previous: null,
            })),
        [usage, metric],
    );
    if (!measured.length) return <PanelMessage>{name} reported nothing in this time.</PanelMessage>;
    return (
        <>
            <div className="metrics" data-count={metrics.length}>
                {metrics.map(({ label, icon: Icon, value, format }, index) => (
                    <button
                        key={label}
                        className="metric"
                        aria-pressed={index === selected}
                        onClick={() => select(index)}
                    >
                        <span className="metric-name">
                            <Icon size={15} />
                            {label}
                        </span>
                        <span className="metric-value">{format(mean(measured.map(value)))}</span>
                        <span className="metric-peak">up to {format(Math.max(...measured.map(value)))}</span>
                    </button>
                ))}
            </div>
            <div className="chart">
                <Suspense fallback={<div style={{ height: chartHeight }} />}>
                    <Trend
                        days={steps}
                        label={`${metric.label} of ${name} over time`}
                        format={metric.format}
                        axis={metric.format}
                        compare={false}
                        height={chartHeight}
                        formatDate={momentOf}
                        inset={36}
                    />
                </Suspense>
            </div>
        </>
    );
}

/** Who uses the server: containers by their share of its CPU, with what each has gone through. */
export function Containers({ containers }: { containers: ServerUsage['containers'] }) {
    return (
        <Panel title="Containers">
            {containers.length ? (
                <BarList
                    rows={containers}
                    caption="Containers by their share of the server's CPU"
                    name="Container"
                    label={(c) => c.name}
                    measure={(c) => c.cpu}
                    rowKey={(c) => c.name}
                    columns={[
                        { label: 'CPU', value: (c) => share(c.cpu), strong: true },
                        {
                            label: 'Peak memory',
                            value: (c) => bytes(c.memoryMax) + (c.memoryLimit ? ' of ' + bytes(c.memoryLimit) : ''),
                        },
                        { label: 'Restarts', value: (c) => <Count value={c.restarts} /> },
                        ...(containers.some((c) => c.oomKills)
                            ? [{ label: 'Killed', value: (c: ContainerUsage) => <Count value={c.oomKills} /> }]
                            : []),
                    ]}
                />
            ) : (
                <PanelMessage>No Docker container ran in this time.</PanelMessage>
            )}
        </Panel>
    );
}

function Count({ value }: { value: number }) {
    return (
        <span className="verdict" data-tone={value ? 'warning' : undefined}>
            {number(value)}
        </span>
    );
}

const horizon = 365;

/** How full each disk is now and, by the pace of the last two weeks, when it runs out of room. */
export function Disks({ server, growth }: { server: Server; growth: ServerUsage['disks'] }) {
    const pace = new Map(growth.map((disk) => [disk.path, disk.perDay]));
    const filesystems = server.latest?.filesystems ?? [];
    return (
        <Panel title="Disks">
            <ul className="disks">
                {filesystems.map((disk) => {
                    const tone = diskTone(disk);
                    return (
                        <li key={disk.path}>
                            <strong>{disk.path}</strong>
                            <span className="disk-used">
                                <span className="verdict" data-tone={tone}>
                                    {percent(usedShare(disk), 0)}
                                </span>{' '}
                                of {bytes(disk.total)}
                            </span>
                            <span className="disk-bar" data-tone={tone} aria-hidden>
                                <span style={{ inlineSize: percent(usedShare(disk)) }} />
                            </span>
                            <span className="disk-outlook">{outlook(disk.available, pace.get(disk.path))}</span>
                        </li>
                    );
                })}
            </ul>
        </Panel>
    );
}

function outlook(available: number, perDay?: number) {
    const left = bytes(available) + ' free';
    if (perDay === undefined) return left;
    const days = Math.floor(available / perDay);
    if (perDay <= 0 || days > horizon) return left + ', not filling up';
    return `${left}, full in about ${days === 1 ? '1 day' : number(days) + ' days'} at ${bytes(perDay)} a day`;
}
