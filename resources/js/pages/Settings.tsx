import { Form, Head, Link } from '@inertiajs/react';
import { Plug, Plus } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import Notice from '@/components/Notice';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import { formatMoment } from '@/lib/format';
import useRescued from '@/lib/useRescued';
import SiteFields, { siteData, type SiteDetails, type SiteOptions } from '@/sites/SiteFields';

type Props = AdminProps &
    SiteOptions & {
        details: SiteDetails;
        /** Deferred: the start of the latest hour the tracker sent events in, ever. */
        tracking?: { lastHour: string | null };
        status?: string;
    };

export default function Settings({ site, base, manages, details, tracking, status, currencies, retention }: Props) {
    return (
        <main className="content narrow">
            <Head title={'Settings · ' + site.name} />
            <PageHeading summary={<FirstEvent tracking={tracking} />}>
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
            </PageHeading>
            <Notice>{status}</Notice>
            <Panel title="Site">
                <Form
                    action={`/admin/${site.id}/settings`}
                    method="put"
                    transform={siteData}
                    options={{ preserveScroll: true }}
                    className="form"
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
            <strong>Events arrive.</strong> The latest came in the hour from {formatMoment(tracking.lastHour)}.
        </>
    );
}
