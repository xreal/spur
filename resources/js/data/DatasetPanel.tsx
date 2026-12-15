import { Form } from '@inertiajs/react';
import { Download, Upload } from 'lucide-react';
import type { ReactNode } from 'react';
import { channelName } from '@/admin/sources';
import Field from '@/components/Field';
import Panel from '@/components/Panel';
import { number } from '@/lib/format';
import { channels, kinds, span, type Summary } from './kinds';

type Props = { siteId: number; summary: Summary; manages: boolean; maxRows: number; children?: ReactNode };

// One dataset: what it holds and unlocks, the columns a file needs, and for admins the import and the way out.
export default function DatasetPanel({ siteId, summary, manages, maxRows, children }: Props) {
    const about = kinds[summary.kind];
    const action = `/admin/${siteId}/data/${summary.kind}`;
    const sample = 'data:text/csv;charset=utf-8,' + encodeURIComponent(about.sample);
    return (
        <Panel
            title={about.title}
            aside={
                <a className="control" href={sample} download={summary.kind + '.csv'}>
                    <Download />
                    Sample file
                </a>
            }
        >
            <div className="dataset">
                <p>
                    <strong>{held(summary)}</strong>
                </p>
                <p>{about.unlocks}</p>
                <p>
                    Columns{' '}
                    {summary.columns.map((column, i) => (
                        <code key={column} className="dataset-column" data-optional={i >= about.required || undefined}>
                            {column}
                        </code>
                    ))}
                    {summary.columns.length > about.required && 'The dimmed ones are optional.'}
                </p>
                {children}
            </div>
            {manages && <ImportForm action={action + '/imports'} kind={summary.kind} maxRows={maxRows} />}
            {manages && summary.rows > 0 && summary.firstDay && summary.lastDay && (
                <ClearForm action={action} first={summary.firstDay} last={summary.lastDay} />
            )}
        </Panel>
    );
}

function held(summary: Summary) {
    if (summary.rows === 0) return 'Nothing imported yet.';
    const keys = kinds[summary.kind].keys;
    return [
        number(summary.rows) + (summary.rows === 1 ? ' row' : ' rows'),
        keys && number(summary.keys) + ' ' + (summary.keys === 1 ? keys[0] : keys[1]),
        summary.firstDay && summary.lastDay && span(summary.firstDay, summary.lastDay),
    ]
        .filter(Boolean)
        .join(' · ');
}

function ImportForm({ action, kind, maxRows }: { action: string; kind: Summary['kind']; maxRows: number }) {
    return (
        <Form action={action} method="post" options={{ preserveScroll: true }} resetOnSuccess className="form">
            {({ errors, processing }) => (
                <>
                    <div className="field-row">
                        <Field
                            label="CSV file"
                            error={errors.file}
                            hint={`Up to ${number(maxRows)} rows. A row with the same day and key replaces the one before; an empty amount removes it.`}
                        >
                            <input type="file" name="file" accept=".csv,.tsv,.txt,text/csv" required />
                        </Field>
                        {kind === 'ad_spend' && (
                            <Field label="Channel" hint="For rows that name none, such as a Meta export.">
                                <select name="channel" defaultValue="">
                                    <option value="">Named in the file</option>
                                    {channels.map((channel) => (
                                        <option key={channel} value={channel}>
                                            {channelName(channel)}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                        )}
                    </div>
                    <footer>
                        <button type="submit" className="control primary" disabled={processing}>
                            <Upload />
                            Import
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}

function ClearForm({ action, first, last }: { action: string; first: string; last: string }) {
    return (
        <details className="disclosure dataset-clear">
            <summary>Remove rows</summary>
            <Form action={action} method="delete" options={{ preserveScroll: true }} className="form">
                {({ errors, processing }) => (
                    <>
                        <div className="field-row">
                            <Field label="From" error={errors.from}>
                                <input type="date" name="from" defaultValue={first} required />
                            </Field>
                            <Field label="To" error={errors.to}>
                                <input type="date" name="to" defaultValue={last} required />
                            </Field>
                        </div>
                        <footer>
                            <small>Removed rows leave every board and report at once.</small>
                            <button type="submit" className="control danger" disabled={processing}>
                                Remove rows
                            </button>
                        </footer>
                    </>
                )}
            </Form>
        </details>
    );
}
