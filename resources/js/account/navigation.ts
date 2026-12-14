import { KeyRound, UserRound, type LucideIcon } from 'lucide-react';

/** A screen of the signed-in person's own account, outside any shop. */
export type AccountScreen = { label: string; href: string; component: string; icon?: LucideIcon };

export const navigation: AccountScreen[] = [
    { label: 'Profile & security', href: '/account', component: 'Account', icon: UserRound },
    { label: 'API keys', href: '/account/api-keys', component: 'ApiKeys', icon: KeyRound },
];
