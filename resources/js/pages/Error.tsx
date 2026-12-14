import { Link } from '@inertiajs/react';
import CardPage from '@/components/CardPage';

type Props = {
    error: {
        status: number;
        message: string;
    };
};

export default function Error({ error }: Props) {
    return (
        <CardPage title={error.message} documentTitle={String(error.status)} intro={'Error ' + error.status}>
            <Link href="/admin" className="control">
                Go to the dashboard
            </Link>
        </CardPage>
    );
}
