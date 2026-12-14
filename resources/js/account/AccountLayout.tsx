import { Link, usePage } from '@inertiajs/react';
import { ArrowLeft, CircleUserRound } from 'lucide-react';
import type { ReactNode } from 'react';
import AdminLayout from '@/layouts/AdminLayout';
import { navigation } from './navigation';

/** The frame of the account screens: the admin shell without a shop, and a way back to the shops. */
export default function AccountLayout({ children }: { children: ReactNode }) {
    const { component } = usePage();
    const current = navigation.find((screen) => screen.component === component);

    return (
        <AdminLayout
            title={current?.label ?? 'Account'}
            crumb="Account"
            navigation={
                <>
                    <Link className="nav-item" href="/admin" title="Back to your shops">
                        <ArrowLeft />
                        <span>Back to your shops</span>
                    </Link>
                    <div className="caption">Account</div>
                    {navigation.map(({ label, href, component: page, icon: Icon = CircleUserRound }) => (
                        <Link
                            key={href}
                            className="nav-item"
                            href={href}
                            title={label}
                            aria-current={page === component ? 'page' : undefined}
                        >
                            <Icon />
                            <span>{label}</span>
                        </Link>
                    ))}
                </>
            }
        >
            <div className="report">{children}</div>
        </AdminLayout>
    );
}

export const accountLayout = (page: ReactNode) => <AccountLayout>{page}</AccountLayout>;
