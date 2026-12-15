import { Form, router } from '@inertiajs/react';
import { useState } from 'react';
import ConfirmDelete from '@/components/ConfirmDelete';
import Field from '@/components/Field';
import Modal from '@/components/Modal';
import { kinds, type Channel, type ChannelKind } from './types';

/**
 * Adds a channel, or renames one, turns its digest on or off and deletes it. A target is never edited: a new
 * address is a new channel, so a webhook's secret never changes under a receiver that relies on it.
 */
export default function ChannelForm({
    channel,
    open,
    close,
    action,
}: {
    /** Null adds a new one. */
    channel: Channel | null;
    open: boolean;
    close: () => void;
    /** The channels URL of the site, or of one channel. */
    action: (channel?: Channel) => string;
}) {
    return (
        <Modal title={channel ? 'Edit channel' : 'Send alerts to'} open={open} close={close}>
            <Fieldset key={channel?.id ?? 'new'} channel={channel} close={close} action={action} />
        </Modal>
    );
}

function Fieldset({
    channel,
    close,
    action,
}: {
    channel: Channel | null;
    close: () => void;
    action: (channel?: Channel) => string;
}) {
    const [kind, setKind] = useState<ChannelKind>(channel?.kind ?? 'email');

    return (
        <Form
            action={channel ? action(channel) : action()}
            method={channel ? 'put' : 'post'}
            options={{ only: ['channels', 'errors'], preserveScroll: true }}
            transform={(data) => ({ ...data, digest: data.digest === 'on' })}
            onSuccess={close}
            className="form"
        >
            {({ errors, processing }) => (
                <>
                    {!channel && (
                        <div className="field-row">
                            <Field label="Kind" error={errors.kind}>
                                <select
                                    name="kind"
                                    value={kind}
                                    onChange={(event) => setKind(event.target.value as ChannelKind)}
                                >
                                    {Object.entries(kinds).map(([value, { label }]) => (
                                        <option key={value} value={value}>
                                            {label}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                            <Field label="Name" error={errors.name}>
                                <input name="name" maxLength={64} required placeholder="Ops team" />
                            </Field>
                        </div>
                    )}
                    {channel ? (
                        <Field
                            label="Name"
                            error={errors.name}
                            hint={kinds[channel.kind].label + ' · ' + channel.target}
                        >
                            <input name="name" defaultValue={channel.name} maxLength={64} required />
                        </Field>
                    ) : (
                        <Field
                            label={kind === 'email' ? 'Address' : 'URL'}
                            error={errors.target}
                            hint={kinds[kind].hint}
                        >
                            <input
                                key={kind}
                                name="target"
                                type={kind === 'email' ? 'email' : 'url'}
                                maxLength={2048}
                                required
                                placeholder={kinds[kind].placeholder}
                                inputMode={kind === 'email' ? 'email' : 'url'}
                            />
                        </Field>
                    )}
                    <label className="field-check">
                        <input name="digest" type="checkbox" defaultChecked={channel?.digest ?? true} />
                        <span>
                            Weekly digest
                            <small>
                                Monday at 8:00 in the shop’s time zone: last week’s figures, incidents and alerts.
                            </small>
                        </span>
                    </label>
                    <footer>
                        {channel && (
                            <div>
                                <ConfirmDelete
                                    question="Delete this channel?"
                                    action="Delete channel"
                                    onConfirm={() =>
                                        router.delete(action(channel), {
                                            only: ['channels'],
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
                            {channel ? 'Save' : 'Add channel'}
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}
