import {
    Activity,
    Bell,
    Box,
    Database,
    FileText,
    Globe,
    HeartPulse,
    LayoutDashboard,
    LayoutGrid,
    Plug,
    Receipt,
    Server,
    Settings,
    Share2,
    Signpost,
    Users,
    UsersRound,
    type LucideIcon,
} from 'lucide-react';

/**
 * A screen of a site: the page component that renders it and its path below /admin/{site}. Pages opened from the
 * screen, such as one board of the list, keep it current. Some only admins see.
 */
export type Screen = {
    label: string;
    component: string;
    path: string;
    icon: LucideIcon;
    opens?: string[];
    admins?: boolean;
};
type Group = { label: string; screens: Screen[] };

// Only screens with a route behind them belong here; a group appears once it holds one.
export const navigation: Group[] = [
    {
        label: 'Pulse',
        screens: [
            { label: 'Overview', component: 'Home', path: '', icon: LayoutGrid },
            { label: 'Live', component: 'Live', path: 'live', icon: Activity },
            { label: 'Boards', component: 'Boards', path: 'boards', icon: LayoutDashboard, opens: ['Board'] },
        ],
    },
    {
        label: 'Shop',
        screens: [
            { label: 'Products', component: 'Products', path: 'products', icon: Box },
            { label: 'Sales & checkout', component: 'Sales', path: 'sales', icon: Receipt },
            { label: 'Customers', component: 'Customers', path: 'customers', icon: Users },
        ],
    },
    {
        label: 'Traffic & website',
        screens: [
            { label: 'Acquisition', component: 'Acquisition', path: 'acquisition', icon: Signpost },
            { label: 'Pages & search', component: 'PagesAndSearch', path: 'pages', icon: FileText },
            { label: 'Audience', component: 'Audience', path: 'audience', icon: Globe },
        ],
    },
    {
        label: 'Operations',
        screens: [
            { label: 'Health', component: 'Health', path: 'health', icon: HeartPulse },
            { label: 'Servers & jobs', component: 'Servers', path: 'servers', icon: Server },
            { label: 'Alerts', component: 'Alerts', path: 'alerts', icon: Bell },
        ],
    },
    {
        label: 'Settings',
        screens: [
            { label: 'Settings', component: 'Settings', path: 'settings', icon: Settings },
            { label: 'Connect shop', component: 'Connect', path: 'connect', icon: Plug },
            { label: 'Team', component: 'Team', path: 'team', icon: UsersRound },
            { label: 'Data', component: 'Data', path: 'data', icon: Database },
            { label: 'Sharing', component: 'Sharing', path: 'sharing', icon: Share2, admins: true },
        ],
    },
];

export const screenOf = (component: string) =>
    navigation
        .flatMap((group) => group.screens)
        .find((screen) => screen.component === component || screen.opens?.includes(component));
