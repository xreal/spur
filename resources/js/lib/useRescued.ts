import { usePage } from '@inertiajs/react';

/**
 * Whether a deferred prop failed on the server and was rescued. Inertia only fills `rescuedProps` once the router
 * takes over, so the first render of a full page load has none.
 */
export default function useRescued(prop: string): boolean {
    return usePage().rescuedProps?.includes(prop) ?? false;
}
