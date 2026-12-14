import { useEffect } from 'react';

/**
 * With the inspector docked, ↑/↓ inside the list or the inspector move the selection and Escape closes it. Inputs,
 * menus and dialogs keep their own keys.
 */
export default function useListKeys({
    docked,
    selected,
    skus,
    open,
    close,
}: {
    docked: boolean;
    selected: string | null;
    skus: string[];
    open: (sku: string) => void;
    close: () => void;
}) {
    useEffect(() => {
        if (!docked || !selected) return;
        const index = skus.indexOf(selected);
        function keydown(event: KeyboardEvent) {
            if (
                event.defaultPrevented ||
                document.querySelector('.overlay,[role="dialog"]') ||
                event.target instanceof HTMLInputElement
            )
                return;
            if (event.key === 'Escape') close();
            if (
                (event.key === 'ArrowDown' || event.key === 'ArrowUp') &&
                event.target instanceof Element &&
                event.target.closest('.product-list, .inspector')
            ) {
                const next = skus[index + (event.key === 'ArrowDown' ? 1 : -1)];
                if (next) {
                    event.preventDefault();
                    open(next);
                    document.getElementById('row-' + next)?.focus();
                }
            }
        }
        document.addEventListener('keydown', keydown);
        return () => document.removeEventListener('keydown', keydown);
    });
}
