import { Menu } from '@base-ui/react/menu';
import { Link, router } from '@inertiajs/react';
import { ChevronsUpDown, LogOut, UserRound } from 'lucide-react';
import type { SignedIn } from '@/auth/user';

/** Who is signed in, at the foot of the sidebar: their account, and the way out. */
export default function UserMenu({ user }: { user: SignedIn }) {
    return (
        <Menu.Root>
            <Menu.Trigger className="nav-item user-menu" aria-label={'Account of ' + user.name}>
                <span className="user-initial" aria-hidden>
                    {user.name.charAt(0)}
                </span>
                <span className="user-name">
                    <strong>{user.name}</strong>
                    <small>{user.email}</small>
                </span>
                <ChevronsUpDown size={14} className="ms-auto" />
            </Menu.Trigger>
            <Menu.Portal>
                <Menu.Positioner align="start" side="top" sideOffset={6} className="overlay">
                    <Menu.Popup className="floating options">
                        <Menu.Item className="option" render={<Link href="/account" />}>
                            <UserRound />
                            Account
                        </Menu.Item>
                        <Menu.Item className="option" onClick={() => router.post('/logout')}>
                            <LogOut />
                            Sign out
                        </Menu.Item>
                    </Menu.Popup>
                </Menu.Positioner>
            </Menu.Portal>
        </Menu.Root>
    );
}
