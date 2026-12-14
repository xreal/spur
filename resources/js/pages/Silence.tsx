import { Form, usePage } from '@inertiajs/react';
import { BellOff, Check } from 'lucide-react';
import CardPage from '@/components/CardPage';

type Props = {
    site: string;
    headline: string;
    detail: string;
    silence: { key: string; label: string };
    /** When the alert would speak again, in the shop's time zone. */
    until: string;
    over: boolean;
    silencedUntil?: string;
};

// The page behind a silence link of an alert email. It asks once, because mail scanners open every link.
export default function Silence({ site, headline, detail, silence, until, over, silencedUntil }: Props) {
    // The signed URL of this page, which the answer is posted back to.
    const { url } = usePage();
    return (
        <CardPage title={headline} documentTitle={'Silence · ' + site} intro={detail} footer={site}>
            {over ? (
                <p className="silence-state" role="status">
                    <Check />
                    This alert is already over. There is nothing to silence.
                </p>
            ) : (
                <>
                    {silencedUntil && (
                        <p className="silence-state" role="status">
                            <Check />
                            Silenced until {silencedUntil}. You hear once then, whether it is over or still going on.
                        </p>
                    )}
                    <Form action={url} method="post" options={{ preserveScroll: true }} className="card-form">
                        {({ processing }) => (
                            <button type="submit" className="control primary" disabled={processing}>
                                <BellOff />
                                {silencedUntil
                                    ? `Silence for ${silence.label} from now`
                                    : `Silence for ${silence.label}, until ${until}`}
                            </button>
                        )}
                    </Form>
                </>
            )}
        </CardPage>
    );
}
