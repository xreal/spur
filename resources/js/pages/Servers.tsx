import { Head, usePoll } from '@inertiajs/react';
import { Plus } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import { useFilters } from '@/admin/Filters';
import { Pending } from '@/admin/Loads';
import type { AdminProps } from '@/admin/scope';
import { isTroubledJob, isTroubledServer, type Job, type Server, type ServerUsage, type Span } from '@/admin/servers';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import { lasted } from '@/health/Uptime';
import { AddServer, InstallAgent, type NewServer } from '@/servers/AddServer';
import JobForm from '@/servers/JobForm';
import Jobs from '@/servers/Jobs';
import ServerList from '@/servers/ServerList';
import { Containers, Disks, SpanChoice, UsageTrend } from '@/servers/Usage';

type Props = AdminProps & {
    servers: Server[];
    maxServers: number;
    jobs: Job[];
    maxJobs: number;
    /** The minutes a job may be apart, and how much later it may come. */
    intervals: number[];
    graces: number[];
    /** The commands that install the agent. */
    install: string;
    span: Span;
    /** The server whose history shows; none while no agent has reported. */
    chosen?: number;
    usage?: ServerUsage;
};

export default function Servers(props: Props) {
    const { site, manages, servers, maxServers, jobs, maxJobs, intervals, graces, install, usage } = props;
    const [now, setNow] = useState(Date.now);
    const [adding, setAdding] = useState(false);
    const [added, setAdded] = useState<NewServer>();
    const [editing, setEditing] = useState<Job | null | undefined>(undefined);
    const [filter, change] = useFilters({ server: String(props.chosen ?? ''), span: props.span as string });
    // Both go along each time, so choosing one while the other still loads doesn't undo it.
    const narrow = (changes: Partial<typeof filter>) => change({ ...filter, ...changes }, ['chosen', 'span', 'usage']);
    usePoll(60_000, { only: ['servers', 'jobs', 'usage'], onSuccess: () => setNow(Date.now()) });

    const chosen = servers.find((server) => String(server.id) === filter.server);
    // Figures of another server or span are a late answer; their place waits for the current ones.
    const current = usage && usage.serverId === chosen?.id && usage.span === filter.span ? usage : undefined;
    const jobsUrl = (job?: Job) => `/admin/${site.id}/heartbeats` + (job ? '/' + job.id : '');
    const addServer = manages && servers.length < maxServers && (
        <button className={servers.length ? 'control' : 'control primary'} onClick={() => setAdding(true)}>
            <Plus />
            Add server
        </button>
    );
    const addJob = jobs.length < maxJobs && (
        <button className={jobs.length ? 'control' : 'control primary'} onClick={() => setEditing(null)}>
            <Plus />
            Add job
        </button>
    );

    return (
        <main className="content">
            <Head title={'Servers & jobs · ' + site.name} />
            <PageHeading summary={<Summary servers={servers} jobs={jobs} now={now} />} />
            {added && <InstallAgent token={added} install={install} dismiss={() => setAdded(undefined)} />}
            <ServerList
                servers={servers}
                chosen={chosen?.id}
                choose={(server) => narrow({ server: String(server.id) })}
                now={now}
                url={manages ? (server) => `/admin/${site.id}/servers/${server.id}` : undefined}
                aside={servers.length > 0 && addServer}
                empty={
                    <>
                        {manages
                            ? 'A small agent on each server tells how its CPU, memory, disks, containers and services are doing.'
                            : 'No server is watched yet. An admin of the shop adds them.'}
                        {addServer}
                    </>
                }
            />
            {chosen && (
                <>
                    <Panel
                        title={'History of ' + chosen.name}
                        className="server-usage"
                        aside={<SpanChoice span={filter.span as Span} choose={(span) => narrow({ span })} />}
                    >
                        <Pending prop="usage" ready={!!current}>
                            {current && <UsageTrend usage={current} name={chosen.name} />}
                        </Pending>
                    </Panel>
                    <div className="dashboard-grid">
                        {current && chosen.latest?.containers && <Containers containers={current.containers} />}
                        <Disks server={chosen} growth={current?.disks ?? []} />
                    </div>
                </>
            )}
            <Jobs
                jobs={jobs}
                now={now}
                edit={setEditing}
                aside={jobs.length > 0 && addJob}
                empty={
                    <>
                        Cron jobs, queues and backups fail quietly. Have each one call an address when it is done, and
                        hear about it when the call stays away.
                        {addJob}
                    </>
                }
            />
            <JobForm
                job={editing ?? null}
                open={editing !== undefined}
                close={() => setEditing(undefined)}
                action={jobsUrl}
                intervals={intervals}
                graces={graces}
            />
            {manages && (
                <AddServer
                    open={adding}
                    close={() => setAdding(false)}
                    action={`/admin/${site.id}/servers`}
                    added={setAdded}
                />
            )}
        </main>
    );
}
Servers.layout = adminLayout;

const names = new Intl.ListFormat('en-US');

function Summary({ servers, jobs, now }: { servers: Server[]; jobs: Job[]; now: number }) {
    const silent = servers.filter((server) => server.status === 'silent');
    const troubled = [...servers.filter(isTroubledServer), ...jobs.filter(isTroubledJob)];
    if (!servers.length && !jobs.length) return <>Nothing is watched here yet.</>;
    if (silent.length === 1)
        return (
            <>
                <strong>{silent[0].name} is silent</strong> for {lasted(silent[0].lastSeenAt!, now)}.
            </>
        );
    if (silent.length) return <strong>{silent.length} servers are silent.</strong>;
    if (troubled.length === 1) return <strong>{troubled[0].name} needs a look.</strong>;
    if (troubled.length > 3) return <strong>{troubled.length} servers and jobs need a look.</strong>;
    if (troubled.length) return <strong>{names.format(troubled.map((watched) => watched.name))} need a look.</strong>;
    const parts = [
        servers.length > 0 &&
            counted(servers.filter((s) => s.status === 'reporting').length, 'server reports', 'servers report'),
        jobs.length > 0 &&
            counted(jobs.filter((job) => job.status === 'ok').length, 'job is on time', 'jobs are on time'),
    ];
    return <strong>{parts.filter(Boolean).join(', ')}.</strong>;
}

const counted = (count: number, one: string, many: string) => count + ' ' + (count === 1 ? one : many);
