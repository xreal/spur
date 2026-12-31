import { router } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { diskTone, usedShare, type Server } from '@/admin/servers';
import ConfirmDelete from '@/components/ConfirmDelete';
import Panel, { PanelMessage } from '@/components/Panel';
import { lasted } from '@/health/Uptime';
import { bytes, percent } from '@/lib/format';

const statuses: Record<Server['status'], { tone?: string; label: (server: Server, now: number) => string }> = {
    pending: { label: () => 'Waiting for its first report' },
    reporting: { tone: 'positive', label: () => 'Reporting' },
    silent: { tone: 'negative', label: (server, now) => 'Silent for ' + lasted(server.lastSeenAt!, now) },
};

// Agents correct for a wrong clock, but the shop's own timestamps and TLS don't.
const clockTolerance = 30_000;

/** Every server with how it does right now; choosing one shows its history below. */
export default function ServerList({
    servers,
    chosen,
    choose,
    now,
    url,
    aside,
    empty,
}: {
    servers: Server[];
    chosen?: number;
    choose: (server: Server) => void;
    now: number;
    /** Where an admin removes a server; members only look. */
    url?: (server: Server) => string;
    aside: ReactNode;
    empty: ReactNode;
}) {
    return (
        <Panel title="Servers" aside={aside}>
            {servers.length ? (
                <ul className="servers">
                    {servers.map((server) => (
                        <ServerRow
                            key={server.id}
                            server={server}
                            chosen={server.id === chosen}
                            choose={choose}
                            now={now}
                            remove={url && (() => router.delete(url(server), { preserveScroll: true }))}
                        />
                    ))}
                </ul>
            ) : (
                <PanelMessage>{empty}</PanelMessage>
            )}
        </Panel>
    );
}

function ServerRow({
    server,
    chosen,
    choose,
    now,
    remove,
}: {
    server: Server;
    chosen: boolean;
    choose: (server: Server) => void;
    now: number;
    remove?: () => void;
}) {
    const status = statuses[server.status];
    const troubles = troublesOf(server);
    return (
        <li className="server" data-chosen={chosen}>
            <div className="monitor-head">
                {server.latest ? (
                    <button className="server-name" aria-pressed={chosen} onClick={() => choose(server)}>
                        {server.name}
                    </button>
                ) : (
                    <strong className="server-name">{server.name}</strong>
                )}
                <span className="status" data-tone={status.tone}>
                    {status.label(server, now)}
                </span>
                {remove && <Remove name={server.name} remove={remove} />}
            </div>
            {server.latest && <Now server={server} />}
            {troubles.length > 0 && (
                <ul className="server-troubles">
                    {troubles.map((trouble) => (
                        <li key={trouble} className="verdict" data-tone="warning">
                            {trouble}
                        </li>
                    ))}
                </ul>
            )}
        </li>
    );
}

function Now({ server }: { server: Server }) {
    const { cpu, memory, filesystems, containers, uptime } = server.latest!;
    const fullest = filesystems.toSorted((a, b) => usedShare(b) - usedShare(a))[0];
    return (
        <dl className="facts" data-short>
            <Fact label={cpu.cores === 1 ? 'CPU, 1 core' : `CPU, ${cpu.cores} cores`}>
                {percent(cpu.busy.avg / 10_000, 0)}
            </Fact>
            <Fact label="Memory">
                {bytes(memory.total - memory.availableAvg)} of {bytes(memory.total)}
            </Fact>
            {fullest && (
                <Fact label={filesystems.length === 1 ? 'Disk' : 'Fullest disk, ' + fullest.path}>
                    <span className="verdict" data-tone={diskTone(fullest)}>
                        {percent(usedShare(fullest), 0)}
                    </span>
                </Fact>
            )}
            {containers && <Fact label="Containers">{containers.length}</Fact>}
            <Fact label="Up for">{uptimeLabel(uptime)}</Fact>
        </dl>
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

function Remove({ name, remove }: { name: string; remove: () => void }) {
    return (
        <ConfirmDelete question={`Remove ${name}?`} action="Remove" onConfirm={remove}>
            {(ask) => (
                <button className="icon" onClick={ask} aria-label={'Remove ' + name} title="Remove">
                    <Trash2 />
                </button>
            )}
        </ConfirmDelete>
    );
}

export function troublesOf({ latest, rebootRequired, clockOffsetMs }: Server) {
    const troubles = (latest?.failedServices ?? []).map((service) => service + ' failed');
    if (rebootRequired) troubles.push('Restart needed to finish updates');
    if (Math.abs(clockOffsetMs) > clockTolerance)
        troubles.push(`Clock is ${Math.round(Math.abs(clockOffsetMs) / 1000)} seconds off`);
    return troubles;
}

function uptimeLabel(seconds: number) {
    const hours = Math.floor(seconds / 3600);
    if (hours < 1) return Math.floor(seconds / 60) + ' min';
    if (hours < 48) return hours + ' h';
    return Math.floor(hours / 24) + ' days';
}
