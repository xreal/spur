import { Form, router } from '@inertiajs/react';
import { everyLabel, type Job } from '@/admin/servers';
import ConfirmDelete from '@/components/ConfirmDelete';
import Field from '@/components/Field';
import Modal from '@/components/Modal';

type Fields = { name: string; everyMinutes: string; graceMinutes: string; minValue: string; maxValue: string };

type Props = {
    /** Null adds a new one. */
    job: Job | null;
    close: () => void;
    /** The jobs URL of the site, or of one job. */
    action: (job?: Job) => string;
    /** The minutes to choose from. */
    intervals: number[];
    graces: number[];
};

/** Adds a job, or edits and deletes one. */
export default function JobForm({ open, ...form }: Props & { open: boolean }) {
    return (
        <Modal title={form.job ? 'Edit job' : 'Expect a job'} open={open} close={form.close}>
            <Fieldset key={form.job?.id ?? 'new'} {...form} />
        </Modal>
    );
}

const limit = (value: string) => (value === '' ? null : Number(value));

function Fieldset({ job, close, action, intervals, graces }: Props) {
    return (
        <Form<Fields>
            action={job ? action(job) : action()}
            method={job ? 'put' : 'post'}
            options={{ only: ['jobs'], preserveScroll: true }}
            transform={(data) => ({
                ...data,
                everyMinutes: Number(data.everyMinutes),
                graceMinutes: Number(data.graceMinutes),
                minValue: limit(data.minValue as string),
                maxValue: limit(data.maxValue as string),
            })}
            onSuccess={close}
            className="form"
        >
            {({ errors, processing }) => (
                <>
                    <Field label="Name" error={errors.name}>
                        <input
                            name="name"
                            defaultValue={job?.name}
                            maxLength={64}
                            required
                            placeholder="Nightly backup"
                        />
                    </Field>
                    <div className="field-row" data-short>
                        <Field label="Runs every" error={errors.everyMinutes}>
                            <select name="everyMinutes" defaultValue={job?.everyMinutes ?? 24 * 60}>
                                {intervals.map((minutes) => (
                                    <option key={minutes} value={minutes}>
                                        {everyLabel(minutes)}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="May be late by" error={errors.graceMinutes}>
                            <select name="graceMinutes" defaultValue={job?.graceMinutes ?? 60}>
                                {graces.map((minutes) => (
                                    <option key={minutes} value={minutes}>
                                        {minutes === 60 ? '1 hour' : everyLabel(minutes)}
                                    </option>
                                ))}
                            </select>
                        </Field>
                    </div>
                    <div className="field-row" data-short>
                        <Field label="Number at least" error={errors.minValue}>
                            <input
                                name="minValue"
                                type="number"
                                step={1}
                                defaultValue={job?.minValue ?? ''}
                                placeholder="Any"
                            />
                        </Field>
                        <Field label="Number at most" error={errors.maxValue}>
                            <input
                                name="maxValue"
                                type="number"
                                step={1}
                                defaultValue={job?.maxValue ?? ''}
                                placeholder="Any"
                            />
                        </Field>
                    </div>
                    <p className="panel-note">
                        A job may send a number with its call, such as how many mails wait in a queue. Outside these
                        limits it raises an alert.
                    </p>
                    <footer>
                        {job && (
                            <div>
                                <ConfirmDelete
                                    question="Delete this job?"
                                    action="Delete job"
                                    onConfirm={() =>
                                        router.delete(action(job), {
                                            only: ['jobs'],
                                            preserveScroll: true,
                                            onSuccess: close,
                                        })
                                    }
                                >
                                    {(ask) => (
                                        <button type="button" className="control" onClick={ask}>
                                            Delete
                                        </button>
                                    )}
                                </ConfirmDelete>
                            </div>
                        )}
                        <button type="submit" className="control primary" disabled={processing}>
                            {job ? 'Save' : 'Add job'}
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}
