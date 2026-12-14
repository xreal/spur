import { Form, Head, Link } from '@inertiajs/react';
import { Plug, Plus } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import Panel from '@/components/Panel';
import useRescued from '@/lib/useRescued';
import SiteFields, { siteData, type SiteDetails, type SiteOptions } from '@/sites/SiteFields';

type Props = AdminProps &
    SiteOptions & {
        details: SiteDetails;
        /** Deferred: the start of the latest hour the tracker sent events in, ever. */
        tracking?: { lastHour: string | null };
        status?: string;
    };

const when = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

export default function Settings({ site, base, manages, details, tracking, status, currencies, retention }: Props) {
    return (
        <main className="content settings">
            <Head title={'Settings · ' + site.name} />
            <div className="page-heading">
                <p className="summary">
                    <FirstEvent tracking={tracking} />
                </p>
                <div className="actions">
                    {manages && (
                        <Link className="control" href="/sites/create">
                            <Plus />
                            Add a site
                        </Link>
                    )}
                    <Link className="control" href={base + '/connect'}>
                        <Plug />
                        Connect shop
                    </Link>
                </div>
            </div>
            {status && (
                <p className="settings-status" role="status">
                    {status}
                </p>
            )}
            <Panel title="Site" className="site-details">
                <Form
                    action={`/admin/${site.id}/settings`}
                    method="put"
                    transform={siteData}
                    options={{ preserveScroll: true }}
                    className="settings-form"
                >
                    {({ errors, processing }) => (
                        <fieldset disabled={!manages}>
                            <SiteFields site={details} options={{ currencies, retention }} errors={errors} />
                            {manages ? (
                                <footer>
                                    <button type="submit" className="control primary" disabled={processing}>
                                        Save
                                    </button>
                                </footer>
                            ) : (
                                <p className="panel-note">An admin of the team changes these details.</p>
                            )}
                        </fieldset>
                    )}
                </Form>
            </Panel>
        </main>
    );
}
Settings.layout = adminLayout;

// Whether the snippet works yet: the first thing to know after adding a site.
function FirstEvent({ tracking }: { tracking?: { lastHour: string | null } }) {
    const rescued = useRescued('tracking');
    if (rescued) return <>Whether events arrive can’t be checked right now.</>;
    if (!tracking) return <>Checking for events…</>;
    if (!tracking.lastHour)
        return (
            <>
                <strong>No event yet.</strong> Connect the shop to start counting.
            </>
        );
    return (
        <>
            <strong>Events arrive.</strong> The latest came in the hour from{' '}
            {when.format(Date.parse(tracking.lastHour))}.
        </>
    );
}
