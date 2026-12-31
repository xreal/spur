// The contract of handlers/servers, servers/report.go and analytics/serverusage.go.

/** A share of time in basis points: over the window, and in its worst sample. */
type Level = { avg: number; max: number };

export type Filesystem = {
    path: string;
    total: number;
    available: number;
    /** Left out where the filesystem makes them as it goes. */
    inodes?: number;
    inodesFree?: number;
};

/** The parts of a server's last minute the screen shows. A list left out is one the agent can't read. */
export type ServerWindow = {
    uptime: number;
    cpu: { cores: number; load: number; busy: Level };
    memory: { total: number; availableAvg: number };
    filesystems: Filesystem[];
    containers?: { name: string }[];
    failedServices?: string[];
};

export type Server = {
    id: number;
    name: string;
    status: 'pending' | 'reporting' | 'silent';
    agentVersion: string;
    lastSeenAt: string | null;
    clockOffsetMs: number;
    rebootRequired: boolean | null;
    latest: ServerWindow | null;
};

export type Span = 'day' | 'week' | 'month';

/** One step of a span: shares in basis points, bytes in use, bytes a second. Unmeasured, its zeros mean nothing. */
export type ServerPoint = {
    at: string;
    measured: boolean;
    cpu: number;
    cpuMax: number;
    iowait: number;
    memory: number;
    sent: number;
    received: number;
    written: number;
    /** Null where the kernel measures no pressure. */
    ioPressure: number | null;
};

export type ContainerUsage = {
    name: string;
    cpu: number;
    cpuMax: number;
    memoryMax: number;
    /** 0 is a container that may take all of the server's memory. */
    memoryLimit: number;
    oomKills: number;
    restarts: number;
};

export type ServerUsage = {
    serverId: number;
    span: Span;
    points: ServerPoint[];
    containers: ContainerUsage[];
    /** Bytes each filesystem gained a day over two weeks; missing until three days are known. */
    disks: { path: string; perDay: number }[];
};

export type Job = {
    id: number;
    name: string;
    status: 'pending' | 'ok' | 'failed' | 'late' | 'outside';
    /** What the job calls when it is done; whoever knows it may call it. */
    url: string;
    everyMinutes: number;
    graceMinutes: number;
    minValue: number | null;
    maxValue: number | null;
    lastPingAt: string | null;
    dueBy: string | null;
    lastDurationMs: number | null;
    lastValue: number | null;
};

const plenty = 50 * 2 ** 30;

const shortage = (left: number, total: number) => {
    if (!total || left / total >= 0.1) return undefined;
    return left / total < 0.03 ? 'negative' : 'warning';
};

/** How urgent a filesystem's lack of room is, by the limits its alert goes by in actions/serveralerts.go. */
export const diskTone = ({ total, available, inodes, inodesFree }: Filesystem) =>
    (available < plenty ? shortage(available, total) : undefined) ?? shortage(inodesFree ?? 0, inodes ?? 0);

export const usedShare = ({ total, available }: Filesystem) => (total ? 1 - available / total : 0);

/** What an alert would be about, apart from silence: a disk without room, or a service that stays down. */
export const isTroubledServer = ({ latest }: Server) =>
    !!latest && (latest.filesystems.some(diskTone) || !!latest.failedServices?.length);

export const isTroubledJob = (job: Job) => job.status === 'failed' || job.status === 'late' || job.status === 'outside';

const units: [minutes: number, one: string, many: string][] = [
    [24 * 60, 'day', 'days'],
    [60, 'hour', 'hours'],
    [1, 'minute', 'minutes'],
];

/** 60 is "hour", 720 "12 hours": it reads on after "every". */
export function everyLabel(minutes: number) {
    const [size, one, many] = units.find(([size]) => minutes % size === 0)!;
    return minutes === size ? one : minutes / size + ' ' + many;
}
