import { Dialog } from '@base-ui/react/dialog';
import { usePage } from '@inertiajs/react';
import { ChevronsUpDown, Menu, Monitor, Moon, PanelLeft, Store, Sun, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import type { AuthProps } from '@/auth/user';
import Options from '@/components/Options';
import UserMenu from '@/components/UserMenu';

function useAppearance() {
    const [theme, setTheme] = useState(document.documentElement.dataset.theme ?? 'system');
    const choices = [
        { label: 'Light', value: 'light', icon: <Sun /> },
        { label: 'Dark', value: 'dark', icon: <Moon /> },
        { label: 'System', value: 'system', icon: <Monitor /> },
    ];
    return (
        <Options
            label="Appearance"
            className="nav-item appearance"
            align="start"
            items={choices}
            value={theme}
            onChange={(value) => {
                document.documentElement.dataset.theme = value;
                setTheme(value);
                try {
                    localStorage.setItem('admin-theme', value);
                } catch {
                    /* Private storage can be disabled. */
                }
            }}
        >
            {choices.find((c) => c.value === theme)?.icon}
            <span>Appearance</span>
            <ChevronsUpDown size={14} className="ms-auto" />
        </Options>
    );
}

type Shop = { id: string; name: string };
/** Without selectShop the shop is fixed, as on a share link. */
type ShopProps = { shop: Shop; shops: Shop[]; selectShop?: (shop: string) => void; crumb?: never };
/** Screens outside a shop, like the account, name their area in the breadcrumb instead. */
type AreaProps = { crumb: string; shop?: never; shops?: never; selectShop?: never };
type Props = (ShopProps | AreaProps) & {
    title: string;
    children: ReactNode;
    navigation: ReactNode;
    tools?: ReactNode;
};

function ShopName({ shop }: { shop: Shop }) {
    return (
        <>
            <span className="shop-icon" aria-hidden>
                {shop.name.charAt(0)}
            </span>
            <span className="shop-name">
                <strong>{shop.name}</strong>
            </span>
        </>
    );
}

export default function AdminLayout(props: Props) {
    const { children, title, navigation, tools } = props;
    const { name, auth, shared } = usePage<AuthProps & { shared?: string[] }>().props;
    const [collapsed, setCollapsed] = useState(false);
    const appearance = useAppearance();
    const [menu, setMenu] = useState(false);
    const sidebar = (
        <>
            {props.shop ? (
                props.selectShop ? (
                    <Options
                        label="Switch shop"
                        className="shop control"
                        align="start"
                        value={props.shop.id}
                        onChange={(value) => {
                            props.selectShop?.(value);
                            setMenu(false);
                        }}
                        items={props.shops.map(({ id, name }) => ({ label: name, value: id, icon: <Store /> }))}
                    >
                        <ShopName shop={props.shop} />
                        <ChevronsUpDown size={15} className="ms-auto" />
                    </Options>
                ) : (
                    <div className="shop control">
                        <ShopName shop={props.shop} />
                    </div>
                )
            ) : (
                <header className="brand">
                    <img src="/mark.svg" width="31" height="31" alt="" />
                    <span>{name}</span>
                </header>
            )}
            <nav
                onClick={(e) => {
                    if ((e.target as Element).closest('button,a')) setMenu(false);
                }}
            >
                {navigation}
            </nav>
            {appearance}
            {auth.user && !shared && <UserMenu user={auth.user} />}
        </>
    );
    return (
        <div className="admin" data-collapsed={collapsed}>
            <aside className="sidebar">{sidebar}</aside>
            <div className="stage">
                <header className="toolbar">
                    <Dialog.Root open={menu} onOpenChange={setMenu}>
                        <Dialog.Trigger className="icon mobile-nav" aria-label="Open navigation">
                            <Menu />
                        </Dialog.Trigger>
                        <Dialog.Portal>
                            <Dialog.Backdrop className="backdrop" />
                            <Dialog.Popup className="drawer mobile-menu">
                                <Dialog.Title className="sr-only">Navigation</Dialog.Title>
                                <Dialog.Close aria-label="Close navigation" className="icon close-nav">
                                    <X />
                                </Dialog.Close>
                                {sidebar}
                            </Dialog.Popup>
                        </Dialog.Portal>
                    </Dialog.Root>
                    <button
                        className="icon toggle-sidebar"
                        aria-label="Toggle sidebar"
                        aria-pressed={collapsed}
                        onClick={() => setCollapsed(!collapsed)}
                    >
                        <PanelLeft />
                    </button>
                    <span className="divider" />
                    <span className="crumb">{props.shop?.name ?? props.crumb}</span>
                    <span className="slash">/</span>
                    <h1 className="crumb-page">{title}</h1>
                    <div className="ms-auto flex items-center gap-3">{tools}</div>
                </header>
                {children}
            </div>
        </div>
    );
}
