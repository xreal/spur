import { Armchair, Box, ChevronDown, Columns2, LayoutGrid, Lamp, PanelsTopLeft, Star, Table2 } from 'lucide-react';
import type { ReactNode } from 'react';
import Options from '@/components/Options';
import { demoShops, useReport } from '@/workspace/report';
import AdminLayout from './AdminLayout';

const sections = { overview: LayoutGrid, products: Box, starred: Star };
const collections = { Seating: Armchair, Lighting: Lamp, Tables: Table2 };
const layouts = [
    { label: 'Precision', value: 'precision', icon: <Table2 /> },
    { label: 'Clarity', value: 'clarity', icon: <PanelsTopLeft /> },
    { label: 'Workspace', value: 'workspace', icon: <Columns2 /> },
];

export default function DemoLayout({ children }: { children: ReactNode }) {
    const { shop, view, category, change, layout } = useReport();
    function navigate(view: string, category: string | null = null) {
        change({ view: view === 'overview' ? null : view, category, sku: null, stock: null, sort: null });
    }
    const names: Record<string, string> = { overview: 'Overview', products: 'Products', starred: 'Starred' };
    const navigation = (
        <>
            <div className="caption">Analytics</div>
            {Object.entries(sections).map(([id, Icon]) => (
                <button
                    key={id}
                    title={names[id]}
                    className="nav-item"
                    aria-current={view === id && !category ? 'page' : undefined}
                    onClick={() => navigate(id)}
                >
                    <Icon />
                    <span>{names[id]}</span>
                </button>
            ))}
            <div className="caption">Collections</div>
            {Object.entries(collections).map(([name, Icon]) => (
                <button
                    key={name}
                    className="nav-item"
                    title={name}
                    aria-current={category === name ? 'page' : undefined}
                    onClick={() => navigate('products', name)}
                >
                    <Icon />
                    <span>{name}</span>
                </button>
            ))}
        </>
    );
    const tools = (
        <>
            <span className="demo-tag">Demo data</span>
            {view !== 'overview' && (
                <Options
                    label="Compare layouts"
                    value={layout}
                    items={layouts}
                    onChange={(layout) => change({ layout }, true)}
                    className="layout-picker control"
                >
                    <Columns2 />
                    <span>{layouts.find((item) => item.value === layout)?.label}</span>
                    <ChevronDown size={14} />
                </Options>
            )}
        </>
    );
    return (
        <AdminLayout
            shop={{ id: shop, name: shop }}
            shops={demoShops.map(({ name }) => ({ id: name, name }))}
            selectShop={(name) => change({ shop: demoShops.find((s) => s.name === name)?.slug ?? null, sku: null })}
            title={category || names[view]}
            navigation={navigation}
            tools={tools}
        >
            <div key={shop} className="report" data-layout={layout}>
                {children}
            </div>
        </AdminLayout>
    );
}
