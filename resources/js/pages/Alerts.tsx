import { Menu } from '@base-ui/react/menu';
import { Head, router } from '@inertiajs/react';
import { Bell, BellOff, Hash, Mail, Pencil, Plus, Send, Webhook, type LucideIcon } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import ChannelForm from '@/alerts/ChannelForm';
import { kinds, type Alert, type Channel, type ChannelKind, type Silence } from '@/alerts/types';
import Notice from '@/components/Notice';
import PageHeading from '@/components/PageHeading';
import Panel, { PanelMessage } from '@/components/Panel';
import Row from '@/components/Row';
import { lasted } from '@/health/Uptime';
import { formatMoment } from '@/lib/format';

type Props = AdminProps & {
    channels: Channel[];
    alerts: Alert[];
    maxChannels: number;
    silences: Silence[];
    status?: string;
    errors: Record<string, string>;
};

const icons: Record<ChannelKind, LucideIcon> = { email: Mail, slack: Hash, webhook: Webhook };

// The rules are fixed on purpose: each one is a reason to act, and none needs tuning before it is useful.
const rules = [
    ['A page is down', 'A watched page fails its check. Over once it answered for 5 minutes again.'],
    ['A certificate runs out', 'Under 14 days left, critical under 3.'],
    ['Orders stopped', 'None in 3 hours that usually bring at least 5, checked every 15 minutes.'],
    ['Conversion dropped', 'The last 24 hours converted 30% worse than the same hours of the 4 weeks before.'],
    ['A server went silent', 'No report for 5 minutes, critical after 15.'],
    ['A disk is almost full', 'Under a tenth and 50 GB left, or room for few more files. Critical under 3%.'],
    ['Memory ran out', 'The kernel killed a process, on the server or in a container.'],
    [
        'A server can’t keep up',
        'Work stands still for want of memory, disk or CPU for 10 minutes. High load alone is fine.',
    ],
    [
        'A service or container keeps failing',
        'systemd gave up on a service, or Docker restarted a container 3 times in 15 minutes.',
    ],
    [
        'Unusually much data leaves',
        'Over 1 GB in an hour, 3 times the most of 4 weeks at that time, without a rush of visitors.',
    ],
    ['A job stayed away', 'It is later than you allow, said it failed, or sent a number outside its limits.'],
];

export default function Alerts({ site, manages, channels, alerts, maxChannels, silences, status, errors }: Props) {
    const [editing, setEditing] = useState<Channel | null | undefined>(undefined);
    const channelsUrl = (channel?: Channel) => `/admin/${site.id}/alert-channels` + (channel ? '/' + channel.id : '');
    const sendTest = (channel: Channel) =>
        router.post(channelsUrl(channel) + '/test', {}, { only: ['errors', 'status'], preserveScroll: true });
    const add = manages && channels.length < maxChannels && (
        <button className="control" onClick={() => setEditing(null)}>
            <Plus />
            Add channel
        </button>
    );

    return (
        <main className="content">
            <Head title={'Alerts · ' + site.name} />
            <PageHeading summary={<AlertSummary alerts={alerts} channels={channels} />} />
            <Notice>{status}</Notice>
            <AlertList
                alerts={alerts}
                silences={silences}
                url={(alert) => `/admin/${site.id}/alerts/${alert.id}/silence`}
            />
            <Panel title="Channels" aside={channels.length > 0 && add}>
                {channels.length ? (
                    <ul className="rows">
                        {channels.map((channel) => (
                            <ChannelRow
                                key={channel.id}
                                channel={channel}
                                error={errors['test.' + channel.id]}
                                actions={manages ? { edit: setEditing, test: sendTest } : undefined}
                            />
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>
                        {manages
                            ? `Send alerts to up to ${maxChannels} email addresses, Slack channels or webhooks.`
                            : 'No channel yet. An admin of the shop decides where alerts go.'}
                        {add}
                    </PanelMessage>
                )}
            </Panel>
            <Panel title="What raises an alert">
                <dl className="rules">
                    {rules.map(([rule, when]) => (
                        <div key={rule}>
                            <dt>{rule}</dt>
                            <dd>{when}</dd>
                        </div>
                    ))}
                </dl>
                <p className="panel-foot">
                    Each alert is announced once when it opens, again only if it grows more urgent, and once when it is
                    over. Silence one for maintenance or a false alarm: it stays quiet for the time you pick, then you
                    hear once whether it is over or still going on.
                </p>
            </Panel>
            {manages && (
                <ChannelForm
                    channel={editing ?? null}
                    open={editing !== undefined}
                    close={() => setEditing(undefined)}
                    action={channelsUrl}
                />
            )}
        </main>
    );
}
Alerts.layout = adminLayout;

function AlertSummary({ alerts, channels }: { alerts: Alert[]; channels: Channel[] }) {
    const open = alerts.filter((alert) => !alert.resolvedAt);
    if (open.length === 1) return <strong>{open[0].headline}.</strong>;
    if (open.length) return <strong>{open.length} alerts are open.</strong>;
    if (!channels.length) return <>Alerts reach nobody yet. Add a channel to hear about outages and lost sales.</>;
    return (
        <>
            <strong>All quiet.</strong> Alerts go to{' '}
            {channels.length === 1 ? channels[0].name : channels.length + ' channels'}.
        </>
    );
}

function AlertList({ alerts, silences, url }: { alerts: Alert[]; silences: Silence[]; url: (alert: Alert) => string }) {
    const now = Date.now();
    const silence = (alert: Alert, choice: Silence) =>
        router.post(url(alert), { silence: choice.key }, { only: ['alerts'], preserveScroll: true });
    const resume = (alert: Alert) => router.delete(url(alert), { only: ['alerts'], preserveScroll: true });
    return (
        <Panel title="Alerts">
            {alerts.length ? (
                <table className="log">
                    <caption className="sr-only">Open alerts and those of the last 30 days</caption>
                    <thead>
                        <tr>
                            <th scope="col">Alert</th>
                            <th scope="col">Opened</th>
                            <th scope="col">Lasted</th>
                            <th scope="col">
                                <span className="sr-only">Silence</span>
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        {alerts.map((alert) => (
                            <tr key={alert.id}>
                                <th scope="row">
                                    {alert.headline}
                                    <small>{alert.detail}</small>
                                </th>
                                <td>{formatMoment(alert.openedAt)}</td>
                                <td>
                                    {alert.resolvedAt ? (
                                        lasted(alert.openedAt, Date.parse(alert.resolvedAt))
                                    ) : alert.silencedUntil ? (
                                        <span className="status">
                                            Silenced until {formatMoment(alert.silencedUntil)}
                                        </span>
                                    ) : (
                                        <span
                                            className="status"
                                            data-tone={alert.level === 'critical' ? 'negative' : 'warning'}
                                        >
                                            Open · {lasted(alert.openedAt, now)}
                                        </span>
                                    )}
                                </td>
                                <td>
                                    {!alert.resolvedAt && (
                                        <SilenceMenu
                                            alert={alert}
                                            silences={silences}
                                            silence={silence}
                                            resume={resume}
                                        />
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            ) : (
                <PanelMessage>No alerts in the last 30 days.</PanelMessage>
            )}
        </Panel>
    );
}

// Silencing holds an open alert quiet, recovery included, until the time chosen; then it speaks once.
function SilenceMenu({
    alert,
    silences,
    silence,
    resume,
}: {
    alert: Alert;
    silences: Silence[];
    silence: (alert: Alert, choice: Silence) => void;
    resume: (alert: Alert) => void;
}) {
    return (
        <Menu.Root>
            <Menu.Trigger className="icon" aria-label={'Silence ' + alert.headline} title="Silence">
                <BellOff />
            </Menu.Trigger>
            <Menu.Portal>
                <Menu.Positioner align="end" sideOffset={6} className="overlay">
                    <Menu.Popup className="floating options">
                        {silences.map((choice) => (
                            <Menu.Item key={choice.key} className="option" onClick={() => silence(alert, choice)}>
                                <BellOff size={15} />
                                Silence for {choice.label}
                            </Menu.Item>
                        ))}
                        {alert.silencedUntil && (
                            <Menu.Item className="option" onClick={() => resume(alert)}>
                                <Bell size={15} />
                                Resume alerts
                            </Menu.Item>
                        )}
                    </Menu.Popup>
                </Menu.Positioner>
            </Menu.Portal>
        </Menu.Root>
    );
}

function ChannelRow({
    channel,
    error,
    actions,
}: {
    channel: Channel;
    error?: string;
    /** Only admins change channels. */
    actions?: { edit: (channel: Channel) => void; test: (channel: Channel) => void };
}) {
    const kind = kinds[channel.kind].label;
    return (
        <Row
            icon={icons[channel.kind]}
            kind={kind}
            title={channel.name}
            detail={[kind, channel.target, channel.digest && 'weekly digest'].filter(Boolean).join(' · ')}
            actions={
                actions && (
                    <>
                        <button className="control" onClick={() => actions.test(channel)}>
                            <Send />
                            Send test
                        </button>
                        <button
                            className="icon"
                            onClick={() => actions.edit(channel)}
                            aria-label={'Edit ' + channel.name}
                            title="Edit"
                        >
                            <Pencil />
                        </button>
                    </>
                )
            }
        >
            {error && (
                <span className="error" role="alert">
                    {error}
                </span>
            )}
            {channel.secret && (
                <details className="disclosure">
                    <summary>Signing secret</summary>
                    <code className="code-block">{channel.secret}</code>
                </details>
            )}
        </Row>
    );
}
