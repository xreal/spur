import { Form } from '@inertiajs/react';
import Copyable from '@/components/Copyable';
import Field from '@/components/Field';
import Modal from '@/components/Modal';
import Panel from '@/components/Panel';

/** The new server's name and its agent's token, which the server shows only this once. */
export type NewServer = { server: string; value: string };

export function AddServer({
    open,
    close,
    action,
    added,
}: {
    open: boolean;
    close: () => void;
    action: string;
    added: (token: NewServer) => void;
}) {
    return (
        <Modal title="Add a server" open={open} close={close}>
            <Form
                action={action}
                method="post"
                options={{ preserveScroll: true }}
                onSuccess={(page) => {
                    added(page.flash.token as NewServer);
                    close();
                }}
                className="form"
            >
                {({ errors, processing }) => (
                    <>
                        <Field label="Name" error={errors.name} hint="What you call it, such as its host name.">
                            <input name="name" maxLength={64} required placeholder="web-1" />
                        </Field>
                        <footer>
                            <button type="submit" className="control primary" disabled={processing}>
                                Add server
                            </button>
                        </footer>
                    </>
                )}
            </Form>
        </Modal>
    );
}

/** What is left to do on the server itself. It stays until dismissed: the token can't be shown again. */
export function InstallAgent({ token, install, dismiss }: { token: NewServer; install: string; dismiss: () => void }) {
    return (
        <Panel
            title={'Install the agent on ' + token.server}
            aside={
                <button className="control" onClick={dismiss}>
                    Done
                </button>
            }
        >
            <Copyable text={install} label="Copy commands">
                Run this on {token.server}. It needs systemd and curl; the agent itself runs without any rights.
            </Copyable>
            <Copyable text={token.value} label="Copy token">
                Paste this token when the installer asks. It is shown only this once.
            </Copyable>
        </Panel>
    );
}
