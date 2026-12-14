/** The person signed in, as every page receives them; null for a guest. */
export type SignedIn = { id: number; name: string; email: string };

export type AuthProps = {
    auth: { user: SignedIn | null };
    name: string;
    /** A one-time notice the last form left, such as "Password changed." */
    status?: string | null;
};
