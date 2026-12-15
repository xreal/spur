import { router } from '@inertiajs/react';
import { RotateCw } from 'lucide-react';

type Props = { busy?: boolean; children?: string } & (
    | { /** The prop whose read failed, asked for again. */ prop: string }
    | { /** For what did not come as a prop. */ onClick: () => void }
);

/** The way on after a read failed. */
export default function Retry({ busy, children = 'Try again', ...how }: Props) {
    return (
        <button
            type="button"
            className="control"
            disabled={busy}
            onClick={'prop' in how ? () => router.reload({ only: [how.prop] }) : how.onClick}
        >
            <RotateCw />
            {children}
        </button>
    );
}
