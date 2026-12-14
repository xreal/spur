import { Link } from '@inertiajs/react';
import { Menu } from '@base-ui/react/menu';
import { ArrowUpRight, Ellipsis, Pause, Pencil, Play } from 'lucide-react';
import type { ReactNode } from 'react';
import {
    certificateWarningDays,
    daysUntil,
    type Availability,
    type Incident,
    type Latency,
    type Monitor,
    type MonitorUptime,
} from '@/admin/health';
import Panel, { PanelMessage } from '@/components/Panel';
import { formatDay, number } from '@/lib/format';
import { parseDay } from '@/lib/period';

/** Availability to two decimals, rounded down: 99.999% is not 100%. Without checks there is none. */
export function availability({ checks, failed }: Availability) {
    if (!checks) return '–';
    return (Math.floor(((checks - failed) / checks) * 10000) / 100).toFixed(2) + '%';
}

const ms = (value: number) => number(Math.round(value)) + ' ms';

const statuses: Record<Monitor['status'], { tone?: string; label: string }> = {
    pending: { label: 'Waiting for its first check' },
    up: { tone: 'positive', label: 'Up' },
    down: { tone: 'negative', label: 'Down' },
};

export function MonitorStatus({ monitor }: { monitor: Monitor }) {
    const { tone, label } = monitor.enabled ? statuses[monitor.status] : { tone: undefined, label: 'Paused' };
    return (
        <span className="status" data-tone={tone}>
            {label}
        </span>
    );
}

export type MonitorActions = { edit: (monitor: Monitor) => void; pause: (monitor: Monitor) => void };

/**
 * Every monitor of the site: whether it is up, its last 90 days as bars, how available it was and how fast it
 * answered in the period. History and latency load later; until then the rows show what the app database knows.
 */
export function Monitors({
    monitors,
    history,
    latency,
    now,
    actions,
    aside,
    empty,
}: {
    monitors: Monitor[];
    history?: Map<number, MonitorUptime>;
    latency?: Map<number, Latency>;
    now: number;
    actions: MonitorActions;
    aside: ReactNode;
    empty: ReactNode;
}) {
    return (
        <Panel title="Uptime" className="uptime" aside={aside}>
            {monitors.length ? (
                <ul className="monitors">
                    {monitors.map((monitor) => (
                        <MonitorRow
                            key={monitor.id}
                            monitor={monitor}
                            uptime={history?.get(monitor.id)}
                            latency={latency && (latency.get(monitor.id) ?? { checks: 0, p50: 0, p95: 0 })}
                            loaded={!!history}
                            now={now}
                            actions={actions}
                        />
                    ))}
                </ul>
            ) : (
                <PanelMessage>{empty}</PanelMessage>
            )}
        </Panel>
    );
}

function MonitorRow({
    monitor,
    uptime,
    latency,
    loaded,
    now,
    actions,
}: {
    monitor: Monitor;
    uptime?: MonitorUptime;
    latency?: Latency;
    loaded: boolean;
    now: number;
    actions: MonitorActions;
}) {
    const none = { checks: 0, failed: 0 };
    return (
        <li className="monitor" data-paused={!monitor.enabled}>
            <div className="monitor-head">
                <div className="monitor-name">
                    <strong>{monitor.name}</strong>
                    <span className="monitor-url">{monitor.url}</span>
                </div>
                <MonitorStatus monitor={monitor} />
                <MonitorMenu monitor={monitor} actions={actions} />
            </div>
            {loaded ? (
                <DayBars days={uptime?.days} />
            ) : (
                <div className="day-bars" aria-hidden>
                    <span role="status" className="sr-only">
                        Loading history…
                    </span>
                </div>
            )}
            <dl className="monitor-facts">
                <Fact label="24 hours">{loaded ? availability(uptime?.day ?? none) : '…'}</Fact>
                <Fact label="30 days">{loaded ? availability(uptime?.month ?? none) : '…'}</Fact>
                <Fact label="90 days">{loaded ? availability(uptime?.quarter ?? none) : '…'}</Fact>
                <Fact label="Response p50 · p95">
                    {!latency ? '…' : latency.checks ? ms(latency.p50) + ' · ' + ms(latency.p95) : '–'}
                </Fact>
                <Fact label="Certificate">
                    <Certificate monitor={monitor} now={now} />
                </Fact>
            </dl>
        </li>
    );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div>
            <dt>{label}</dt>
            <dd>{children}</dd>
        </div>
    );
}

function Certificate({ monitor, now }: { monitor: Monitor; now: number }) {
    if (!monitor.tlsExpiresAt) return <>{monitor.url.startsWith('https:') ? '–' : 'No TLS'}</>;
    const left = daysUntil(monitor.tlsExpiresAt, now);
    if (left < 0)
        return (
            <span className="verdict" data-tone="negative">
                Expired
            </span>
        );
    return (
        <span className="verdict" data-tone={left < certificateWarningDays ? 'warning' : undefined}>
            {left === 1 ? '1 day left' : number(left) + ' days left'}
        </span>
    );
}

// Green is a day without a confirmed failure, amber one that stayed above 99%, red an outage; grey had no checks.
function tone({ checks, failed }: Availability) {
    if (!checks) return undefined;
    if (!failed) return 'positive';
    return failed / checks <= 0.01 ? 'warning' : 'negative';
}

function DayBars({ days = [] }: { days?: (Availability & { date: string })[] }) {
    const troubled = days.filter((day) => day.failed > 0).length;
    const checked = days.filter((day) => day.checks > 0).length;
    const summary = !checked
        ? 'No checks in the last 90 days'
        : troubled
          ? `${troubled} of the last ${days.length} days had failed checks`
          : `No failed checks on ${checked} checked days`;
    return (
        <figure className="day-bars-frame">
            <ol className="day-bars" aria-hidden>
                {days.map((day) => (
                    <li key={day.date} data-tone={tone(day)} title={describeDay(day)} />
                ))}
            </ol>
            <figcaption>
                <span>90 days ago</span>
                <span>{summary}</span>
                <span>Today</span>
            </figcaption>
        </figure>
    );
}

function describeDay(day: Availability & { date: string }) {
    const label = formatDay(parseDay(day.date));
    if (!day.checks) return label + ': no checks';
    if (!day.failed) return `${label}: all ${number(day.checks)} checks passed`;
    return `${label}: ${number(day.failed)} of ${number(day.checks)} checks failed, ${availability(day)} available`;
}

function MonitorMenu({ monitor, actions }: { monitor: Monitor; actions: MonitorActions }) {
    return (
        <Menu.Root>
            <Menu.Trigger className="icon" aria-label={'Actions for ' + monitor.name}>
                <Ellipsis />
            </Menu.Trigger>
            <Menu.Portal>
                <Menu.Positioner align="end" sideOffset={6} className="overlay">
                    <Menu.Popup className="floating options">
                        <Menu.Item className="option" onClick={() => actions.edit(monitor)}>
                            <Pencil size={15} />
                            Edit monitor
                        </Menu.Item>
                        <Menu.Item className="option" onClick={() => actions.pause(monitor)}>
                            {monitor.enabled ? <Pause size={15} /> : <Play size={15} />}
                            {monitor.enabled ? 'Pause checks' : 'Resume checks'}
                        </Menu.Item>
                    </Menu.Popup>
                </Menu.Positioner>
            </Menu.Portal>
        </Menu.Root>
    );
}

const causes: Record<Incident['cause'], string> = {
    timeout: 'Timed out',
    dns: 'Host not found',
    tls: 'TLS failed',
    status: 'Wrong status',
    keyword: 'Keyword missing',
    network: 'Connection failed',
    blocked: 'Private address',
};

const moment = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

export function lasted(from: string, to: number) {
    const minutes = Math.max(1, Math.round((to - Date.parse(from)) / 60000));
    if (minutes < 60) return minutes + ' min';
    const hours = Math.floor(minutes / 60);
    if (hours < 48) return hours + ' h ' + (minutes % 60) + ' min';
    return Math.floor(hours / 24) + ' days';
}

/** Outages of the last 90 days, newest first, each with the way to what the shop did meanwhile. */
export function Incidents({
    incidents,
    monitors,
    now,
    overview,
}: {
    incidents: Incident[];
    monitors: Monitor[];
    now: number;
    overview: (day: string) => string;
}) {
    const names = new Map(monitors.map((m) => [m.id, m.name]));
    return (
        <Panel title="Incidents" className="incidents">
            {incidents.length ? (
                <table className="incident-list">
                    <caption className="sr-only">Incidents of the last 90 days</caption>
                    <thead>
                        <tr>
                            <th scope="col">Monitor</th>
                            <th scope="col">Cause</th>
                            <th scope="col">Began</th>
                            <th scope="col">Lasted</th>
                            <th scope="col">
                                <span className="sr-only">Overview</span>
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        {incidents.map((incident) => (
                            <tr key={incident.id}>
                                <th scope="row">{names.get(incident.monitorId)}</th>
                                <td>
                                    <span className="incident-cause">
                                        {causes[incident.cause]}
                                        {incident.statusCode !== null && ' · ' + incident.statusCode}
                                    </span>
                                    <span className="incident-detail">{incident.detail}</span>
                                </td>
                                <td>{moment.format(Date.parse(incident.startedAt))}</td>
                                <td>
                                    {incident.resolvedAt ? (
                                        lasted(incident.startedAt, Date.parse(incident.resolvedAt))
                                    ) : (
                                        <span className="status" data-tone="negative">
                                            Ongoing · {lasted(incident.startedAt, now)}
                                        </span>
                                    )}
                                </td>
                                <td>
                                    <Link
                                        className="icon"
                                        href={overview(incident.day)}
                                        aria-label={'The shop on ' + formatDay(parseDay(incident.day))}
                                        title="The shop on that day"
                                    >
                                        <ArrowUpRight />
                                    </Link>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            ) : (
                <PanelMessage>No incidents in the last 90 days.</PanelMessage>
            )}
        </Panel>
    );
}
