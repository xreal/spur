import { Form, Link } from '@inertiajs/react';
import { Plus } from 'lucide-react';
import { useState } from 'react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';
import SiteFields, { siteData, type SiteOptions } from '@/sites/SiteFields';

type Organization = { id: number; name: string };

type Props = SiteOptions & {
    /** The teams the member administers, the only ones they may add a site to. */
    organizations: Organization[];
    /** Whether the member is on any team at all. */
    onTeam: boolean;
    /** Whether there is a dashboard to go back to. */
    hasSites: boolean;
};

// The first step for a team without a site, and the way to add another shop.
export default function SiteCreate({ organizations, onTeam, hasSites, currencies, retention }: Props) {
    const [organization, setOrganization] = useState(organizations[0]?.id);
    return (
        <CardPage
            title="Add a site"
            intro="A site is one shop. Once it is added, you get the snippet that sends its visits, carts and orders."
            footer={hasSites && <Link href="/admin">Back to the dashboard</Link>}
            wide
        >
            {organization === undefined ? (
                <p className="card-note" role="status">
                    {onTeam
                        ? 'Only an admin of your team can add a site. Ask one to add the shop, or to make you an admin.'
                        : 'Your account is not on a team yet. Ask an admin of your team to invite you.'}
                </p>
            ) : (
                <Form
                    action={`/organizations/${organization}/sites`}
                    method="post"
                    transform={siteData}
                    className="card-form"
                >
                    {({ errors, processing }) => (
                        <>
                            {organizations.length > 1 && (
                                <Field label="Team">
                                    <select
                                        value={organization}
                                        onChange={(event) => setOrganization(Number(event.target.value))}
                                    >
                                        {organizations.map(({ id, name }) => (
                                            <option key={id} value={id}>
                                                {name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            )}
                            <SiteFields options={{ currencies, retention }} errors={errors} />
                            <button type="submit" className="control primary" disabled={processing}>
                                <Plus />
                                Add site
                            </button>
                        </>
                    )}
                </Form>
            )}
        </CardPage>
    );
}
