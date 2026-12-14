import { router } from '@inertiajs/react';
import { useState } from 'react';
import useLast from '@/lib/useLast';
import type { Editor } from './catalog';

/**
 * The widget editor's pickers, loaded when a manager starts editing. Saving the board or an event's unit reloads
 * the page without them, so the last ones stay until the next load.
 */
export default function usePickers(editor: Editor | undefined) {
    const last = useLast(editor);
    const [failed, setFailed] = useState(false);

    function load() {
        setFailed(false);
        const fail = () => {
            setFailed(true);
            return false;
        };
        router.reload({ only: ['editor'], onHttpException: fail, onNetworkError: fail });
    }

    return { editor: last, failed, load };
}

export type Pickers = ReturnType<typeof usePickers>;
