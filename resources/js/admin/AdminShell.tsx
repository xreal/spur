import { Link, router, usePage } from '@inertiajs/react';
import { Fragment, useState, type ReactNode } from 'react';
import AdminLayout from '@/layouts/AdminLayout';
import { navigation, screenOf } from './navigation';
import SavedViews from './SavedViews';
import { reaches, screenUrl, type AdminProps } from './scope';

/**
 * The persistent frame of every /admin/{site} screen. Moving between screens keeps the period and comparison;
 * switching shops opens the same screen of the other shop and drops whatever the old one was still loading. On a
 * share link the frame lists only the screens the link opens, and offers no shop switch and no saved views.
 */
export default function AdminShell({ children }: { children: ReactNode }) {
    const { component, url, props } = usePage<AdminProps>();
    const { site, sites, base, manages, shared } = props;
    const current = screenOf(component);
    const [switching, setSwitching] = useState(false);
    const groups = navigation
        .map((group) => ({
            ...group,
            screens: group.screens.filter((screen) => reaches(props, screen.path) && (manages || !screen.admins)),
        }))
        .filter((group) => group.screens.length);

    function switchSite(id: string) {
        if (id === String(site.id)) return;
        router.cancelAll();
        setSwitching(true);
        router.visit(screenUrl('/admin/' + id, current?.path ?? '', url), { onFinish: () => setSwitching(false) });
    }

    return (
        <AdminLayout
            shop={{ name: site.name, id: String(site.id) }}
            shops={sites.map((s) => ({ name: s.name, id: String(s.id) }))}
            title={current?.label ?? site.name}
            selectShop={shared ? undefined : switchSite}
            tools={shared ? undefined : <SavedViews />}
            navigation={groups.map((group) => (
                <Fragment key={group.label}>
                    <div className="caption">{group.label}</div>
                    {group.screens.map(({ label, component: page, path, icon: Icon }) => (
                        <Link
                            key={page}
                            className="nav-item"
                            href={screenUrl(base, path, url)}
                            title={label}
                            aria-current={page === current?.component ? 'page' : undefined}
                        >
                            <Icon />
                            <span>{label}</span>
                        </Link>
                    ))}
                </Fragment>
            ))}
        >
            {switching ? (
                <p className="content" role="status">
                    Loading shop…
                </p>
            ) : (
                <div className="report">{children}</div>
            )}
        </AdminLayout>
    );
}

export const adminLayout = (page: ReactNode) => <AdminShell>{page}</AdminShell>;
