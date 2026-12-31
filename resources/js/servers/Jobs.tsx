import { Pencil } from 'lucide-react';
import type { ReactNode } from 'react';
import { everyLabel, type Job } from '@/admin/servers';
import CopyButton from '@/components/CopyButton';
import Panel, { PanelMessage } from '@/components/Panel';
import Row from '@/components/Row';
import { lasted } from '@/health/Uptime';
import { duration, number } from '@/lib/format';

const statuses: Record<Job['status'], { tone?: string; label: string }> = {
    pending: { label: 'Waiting for its first call' },
    ok: { tone: 'positive', label: 'On time' },
    failed: { tone: 'negative', label: 'Failed' },
    late: { tone: 'negative', label: 'Did not run' },
    outside: { tone: 'warning', label: 'Out of its limits' },
};

const call = (url: string) => `curl -fsS -m 10 --retry 5 -o /dev/null '${url}'`;

/** Cron jobs, queues and backups by their last call. A job that stays away is the news here. */
export default function Jobs({
    jobs,
    now,
    edit,
    aside,
    empty,
}: {
    jobs: Job[];
    now: number;
    edit: (job: Job) => void;
    aside: ReactNode;
    empty: ReactNode;
}) {
    return (
        <Panel title="Jobs" aside={aside}>
            {jobs.length ? (
                <>
                    <ul className="rows">
                        {jobs.map((job) => (
                            <JobRow key={job.id} job={job} now={now} edit={edit} />
                        ))}
                    </ul>
                    <HowToCall url={jobs[0].url} />
                </>
            ) : (
                <PanelMessage>{empty}</PanelMessage>
            )}
        </Panel>
    );
}

function JobRow({ job, now, edit }: { job: Job; now: number; edit: (job: Job) => void }) {
    const { tone, label } = statuses[job.status];
    return (
        <Row
            title={job.name}
            detail={describe(job, now)}
            actions={
                <>
                    <span className="status" data-tone={tone}>
                        {label}
                    </span>
                    <CopyButton text={call(job.url)} label="Copy call" />
                    <button className="icon" onClick={() => edit(job)} aria-label={'Edit ' + job.name} title="Edit">
                        <Pencil />
                    </button>
                </>
            }
        />
    );
}

function describe(job: Job, now: number) {
    const facts = ['every ' + everyLabel(job.everyMinutes)];
    if (job.lastPingAt) facts.push('last called ' + lasted(job.lastPingAt, now) + ' ago');
    if (job.lastDurationMs !== null) facts.push('took ' + duration(job.lastDurationMs / 1000));
    if (job.lastValue !== null) facts.push('sent ' + number(job.lastValue) + limits(job));
    return facts.join(' · ');
}

function limits({ minValue, maxValue }: Job) {
    if (minValue !== null && maxValue !== null) return ` (should be ${number(minValue)} to ${number(maxValue)})`;
    if (minValue !== null) return ` (should be at least ${number(minValue)})`;
    if (maxValue !== null) return ` (should be at most ${number(maxValue)})`;
    return '';
}

function HowToCall({ url }: { url: string }) {
    return (
        <details className="disclosure how-to-call">
            <summary>How a job calls</summary>
            <dl>
                <dt>When it is done, only if it went well</dt>
                <dd>
                    <code className="code-block">{`./backup.sh && ${call(url)}`}</code>
                </dd>
                <dt>With a number, such as the length of a queue or the size of a backup</dt>
                <dd>
                    <code className="code-block">{call(url + '?value=42')}</code>
                </dd>
                <dt>When it begins, to see how long it takes</dt>
                <dd>
                    <code className="code-block">{call(url + '/start')}</code>
                </dd>
                <dt>When it failed, to hear about it at once</dt>
                <dd>
                    <code className="code-block">{call(url + '/fail')}</code>
                </dd>
            </dl>
        </details>
    );
}
