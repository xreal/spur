import { Deferred, Head, router, usePage, usePoll } from '@inertiajs/react';
import { Plus, RotateCw } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import {
    expiresSoon,
    isDown,
    sameFilter,
    type Device,
    type Incident,
    type Monitor,
    type SlowPages,
    type SpeedConversion as Speed,
    type Tracking as TrackingFigures,
    type Uptime,
    type VitalsFilter,
    type VitalsSummary,
} from '@/admin/health';
import { DeviceChoice, useFilters } from '@/admin/Filters';
import Loads from '@/admin/Loads';
import { isCurrent, screenUrl, useScope, type AdminProps } from '@/admin/scope';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import MonitorForm from '@/health/MonitorForm';
import Tracking from '@/health/Tracking';
import { ResponseTimes, VitalsByDay } from '@/health/Trends';
import { Incidents, lasted, Monitors } from '@/health/Uptime';
import { Assessment, GoodLoads, SlowestPages, SpeedConversion, VitalsSection } from '@/overview/Vitals';

type Props = AdminProps & {
    monitors: Monitor[];
    incidents: Incident[];
    maxMonitors: number;
    device: Device;
    uptime?: Uptime;
    vitals?: VitalsSummary;
    pages?: SlowPages;
    speed?: Speed;
    tracking?: TrackingFigures;
};

// Statuses change by the minute; the ClickHouse reports stay as they are until the period or filter changes.
const live = ['monitors', 'incidents'];

export default function Health(props: Props) {
    const { site, period, monitors, incidents, maxMonitors, uptime, vitals, pages, speed, tracking } = props;
    const { url } = usePage();
    const scope = useScope();
    const [now, setNow] = useState(Date.now);
    const [editing, setEditing] = useState<Monitor | null | undefined>(undefined);
    // The device the vitals are read for; only the vitals reload for another.
    const [{ device }, filter] = useFilters({ device: props.device });
    const chooseDevice = (next: Device) => filter({ device: next }, ['device', 'vitals', 'pages', 'speed']);
    // Tracking judges its last event against now, so it refreshes with the clock.
    usePoll(60_000, { only: [...live, 'tracking'], onSuccess: () => setNow(Date.now()) });

    const monitorsUrl = (monitor?: Monitor) => `/admin/${site.id}/monitors` + (monitor ? '/' + monitor.id : '');
    const pause = (monitor: Monitor) =>
        router[monitor.enabled ? 'post' : 'delete'](
            monitorsUrl(monitor) + '/pause',
            {},
            { only: live, preserveScroll: true },
        );
    const uptimePanel = (aside?: ReactNode) => (
        <Monitors
            monitors={monitors}
            history={uptime && new Map(uptime.history.map((h) => [h.monitorId, h]))}
            latency={
                uptime && isCurrent(uptime, period)
                    ? new Map(uptime.latency.map((l) => [l.monitorId, l.latency]))
                    : undefined
            }
            now={now}
            actions={{ edit: setEditing, pause }}
            aside={
                <>
                    {aside}
                    {monitors.length < maxMonitors && (
                        <button className="control" onClick={() => setEditing(null)}>
                            <Plus />
                            Add monitor
                        </button>
                    )}
                </>
            }
            empty={
                <>
                    Watch up to {maxMonitors} pages of the shop, checked every minute from here.
                    <button className="control primary" onClick={() => setEditing(null)}>
                        <Plus />
                        Add monitor
                    </button>
                </>
            }
        />
    );
    // Figures for another device or period are a late answer; the section waits for its own.
    const vitalsFor = <T extends { period: AdminProps['period']; filter: VitalsFilter }>(figures?: T) =>
        figures && sameFilter(figures, period, device) ? figures : undefined;
    const summary = vitalsFor(vitals);
    const slowest = vitalsFor(pages);
    const conversion = vitalsFor(speed);

    return (
        <main className="content health">
            <Head title={'Health · ' + site.name} />
            <PageHeading
                report={scope}
                summary={<HealthSummary monitors={monitors} incidents={incidents} now={now} />}
            />
            <Deferred
                data="uptime"
                fallback={() => uptimePanel()}
                rescue={({ reloading }) =>
                    uptimePanel(
                        <button
                            className="control"
                            disabled={reloading}
                            onClick={() => router.reload({ only: ['uptime'] })}
                        >
                            <RotateCw />
                            History failed, try again
                        </button>,
                    )
                }
            >
                {uptimePanel()}
            </Deferred>
            <Incidents
                incidents={incidents}
                monitors={monitors}
                now={now}
                overview={(day) => screenUrl(props.base, '', url, { from: day, to: day })}
            />
            <Panel
                title="Web vitals"
                className="vitals"
                aside={
                    <>
                        {summary && <Assessment vitals={summary.current} />}
                        <DeviceChoice device={device} choose={chooseDevice} />
                    </>
                }
            >
                <div className="vitals-body">
                    <Section prop="vitals" id="vitals-good" title="Good page loads" ready={!!summary}>
                        {summary && <GoodLoads vitals={summary.current} />}
                    </Section>
                    <Section
                        prop="speed"
                        id="vitals-speed"
                        title="Conversion by landing page speed"
                        ready={!!conversion}
                    >
                        {conversion && <SpeedConversion buckets={conversion.buckets} />}
                    </Section>
                    <Section prop="pages" id="vitals-pages" title="Slowest pages" ready={!!slowest}>
                        {slowest && <SlowestPages pages={slowest.pages} minSamples={slowest.minSamples} />}
                    </Section>
                </div>
            </Panel>
            <div className="dashboard-grid">
                <Loads prop="vitals" title="Vitals by day" height={262}>
                    {summary && <VitalsByDay summary={summary} compare={scope.compare} />}
                </Loads>
                <Loads prop="uptime" title="Response time" height={262}>
                    {uptime && isCurrent(uptime, period) && (
                        <ResponseTimes monitors={monitors} latency={uptime.latency} />
                    )}
                </Loads>
            </div>
            <Loads prop="tracking" title="Tracking" height={180}>
                {tracking && isCurrent(tracking, period) && <Tracking tracking={tracking} now={now} />}
            </Loads>
            <MonitorForm
                monitor={editing ?? null}
                open={editing !== undefined}
                close={() => setEditing(undefined)}
                action={monitorsUrl}
            />
        </main>
    );
}
Health.layout = adminLayout;

// One part of the vitals panel loads on its own; while it does, or after it failed, its frame stays in place.
function Section({
    prop,
    id,
    title,
    ready,
    children,
}: {
    prop: string;
    id: string;
    title: string;
    ready: boolean;
    children: ReactNode;
}) {
    const waiting = (
        <VitalsSection id={id} title={title}>
            <p className="vitals-lead" role="status">
                Loading…
            </p>
        </VitalsSection>
    );
    return (
        <Deferred
            data={prop}
            fallback={waiting}
            rescue={({ reloading }) => (
                <VitalsSection id={id} title={title}>
                    <p className="vitals-lead" role="alert">
                        Could not be loaded.{' '}
                        <button
                            className="inline-action"
                            disabled={reloading}
                            onClick={() => router.reload({ only: [prop] })}
                        >
                            Try again
                        </button>
                    </p>
                </VitalsSection>
            )}
        >
            {ready ? children : waiting}
        </Deferred>
    );
}

function HealthSummary({ monitors, incidents, now }: { monitors: Monitor[]; incidents: Incident[]; now: number }) {
    const watched = monitors.filter((m) => m.enabled);
    const down = watched.filter(isDown);
    const expiring = watched.filter((m) => expiresSoon(m, now));
    if (!monitors.length) return <>No page is watched yet.</>;
    if (!watched.length) return <>Every monitor is paused.</>;
    if (down.length) {
        const since = incidents.find((i) => i.monitorId === down[0].id && !i.resolvedAt);
        return (
            <>
                <strong>{down.length === 1 ? down[0].name + ' is down' : down.length + ' pages are down'}</strong>
                {since && down.length === 1 && <> for {lasted(since.startedAt, now)}</>}.
            </>
        );
    }
    const pending = watched.some((m) => m.status === 'pending');
    return (
        <>
            {pending ? (
                'Waiting for the first checks'
            ) : (
                <strong>{watched.length === 1 ? 'The page is up' : 'All ' + watched.length + ' pages are up'}</strong>
            )}
            {expiring.length > 0 && <>, but a certificate expires soon</>}.
        </>
    );
}
