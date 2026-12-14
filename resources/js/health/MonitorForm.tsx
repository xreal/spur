import { Dialog } from '@base-ui/react/dialog';
import { Form, router } from '@inertiajs/react';
import { X } from 'lucide-react';
import { useState } from 'react';
import type { Monitor } from '@/admin/health';
import Field from '@/components/Field';

type Fields = {
    name: string;
    url: string;
    method: Monitor['method'];
    expectedStatus: string;
    keyword: string;
    intervalSeconds: string;
};

/**
 * Adds a monitor, or edits and deletes one. The server checks everything, private addresses included; the
 * dialog only keeps what it cannot send apart, such as a keyword for a HEAD request that has no body.
 */
export default function MonitorForm({
    monitor,
    open,
    close,
    action,
}: {
    /** Null adds a new one. */
    monitor: Monitor | null;
    open: boolean;
    close: () => void;
    /** The monitors URL of the site, or of one monitor. */
    action: (monitor?: Monitor) => string;
}) {
    return (
        <Dialog.Root open={open} onOpenChange={(next) => !next && close()}>
            <Dialog.Portal>
                <Dialog.Backdrop className="backdrop" />
                <Dialog.Popup className="floating monitor-dialog">
                    <header>
                        <Dialog.Title>{monitor ? 'Edit monitor' : 'Watch a page'}</Dialog.Title>
                        <Dialog.Close className="icon" aria-label="Close">
                            <X />
                        </Dialog.Close>
                    </header>
                    <Fieldset key={monitor?.id ?? 'new'} monitor={monitor} close={close} action={action} />
                </Dialog.Popup>
            </Dialog.Portal>
        </Dialog.Root>
    );
}

function Fieldset({
    monitor,
    close,
    action,
}: {
    monitor: Monitor | null;
    close: () => void;
    action: (monitor?: Monitor) => string;
}) {
    const [method, setMethod] = useState<Monitor['method']>(monitor?.method ?? 'GET');
    const [deleting, setDeleting] = useState(false);

    return (
        <Form<Fields>
            action={monitor ? action(monitor) : action()}
            method={monitor ? 'put' : 'post'}
            options={{ only: ['monitors', 'incidents'], preserveScroll: true }}
            transform={(data) => ({
                ...data,
                expectedStatus: Number(data.expectedStatus) || 0,
                intervalSeconds: Number(data.intervalSeconds),
                keyword: data.method === 'HEAD' ? '' : data.keyword,
            })}
            onSuccess={close}
            className="monitor-form"
        >
            {({ errors, processing }) => (
                <>
                    <Field label="Name" error={errors.name}>
                        <input name="name" defaultValue={monitor?.name} maxLength={64} required placeholder="Shop" />
                    </Field>
                    <Field
                        label="URL"
                        error={errors.url}
                        hint="A public address of the shop, such as its home or checkout page."
                    >
                        <input
                            name="url"
                            type="url"
                            defaultValue={monitor?.url}
                            maxLength={2048}
                            required
                            placeholder="https://shop.example"
                            inputMode="url"
                            autoComplete="url"
                        />
                    </Field>
                    <div className="field-row">
                        <Field label="Request" error={errors.method}>
                            <select
                                name="method"
                                value={method}
                                onChange={(event) => setMethod(event.target.value as Monitor['method'])}
                            >
                                <option value="GET">GET</option>
                                <option value="HEAD">HEAD</option>
                            </select>
                        </Field>
                        <Field label="Every" error={errors.intervalSeconds}>
                            <select name="intervalSeconds" defaultValue={monitor?.intervalSeconds ?? 60}>
                                <option value="60">minute</option>
                                <option value="300">5 minutes</option>
                            </select>
                        </Field>
                        <Field label="Status" error={errors.expectedStatus}>
                            <input
                                name="expectedStatus"
                                type="number"
                                min={100}
                                max={599}
                                defaultValue={monitor?.expectedStatus || ''}
                                placeholder="Any 2xx"
                            />
                        </Field>
                    </div>
                    <Field
                        label="Keyword"
                        error={errors.keyword}
                        hint={
                            method === 'HEAD'
                                ? 'A HEAD request has no body to search.'
                                : 'Optional: text the page must contain, within its first 64 KB.'
                        }
                    >
                        <input
                            name="keyword"
                            defaultValue={monitor?.keyword}
                            maxLength={128}
                            disabled={method === 'HEAD'}
                            placeholder="Add to cart"
                        />
                    </Field>
                    <footer>
                        {monitor &&
                            (deleting ? (
                                <span className="confirm-delete" role="group" aria-label="Delete this monitor?">
                                    <button
                                        type="button"
                                        className="control danger"
                                        onClick={() =>
                                            router.delete(action(monitor), {
                                                only: ['monitors', 'incidents'],
                                                preserveScroll: true,
                                                onSuccess: close,
                                            })
                                        }
                                    >
                                        Delete monitor
                                    </button>
                                    <button type="button" className="control" onClick={() => setDeleting(false)}>
                                        Keep
                                    </button>
                                </span>
                            ) : (
                                <button type="button" className="control" onClick={() => setDeleting(true)}>
                                    Delete
                                </button>
                            ))}
                        <button type="submit" className="control primary" disabled={processing}>
                            {monitor ? 'Save' : 'Start watching'}
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}
