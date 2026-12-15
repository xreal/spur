import { Dialog } from '@base-ui/react/dialog';
import { X } from 'lucide-react';
import type { ReactNode } from 'react';

/** One task in the middle of the screen. Escape, the backdrop and the cross all leave it. */
export default function Modal({
    title,
    open,
    close,
    children,
}: {
    title: string;
    open: boolean;
    close: () => void;
    children: ReactNode;
}) {
    return (
        <Dialog.Root open={open} onOpenChange={(next) => !next && close()}>
            <Dialog.Portal>
                <Dialog.Backdrop className="backdrop" />
                <Dialog.Popup className="floating modal">
                    <header>
                        <Dialog.Title>{title}</Dialog.Title>
                        <Dialog.Close className="icon" aria-label="Close">
                            <X />
                        </Dialog.Close>
                    </header>
                    {children}
                </Dialog.Popup>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
