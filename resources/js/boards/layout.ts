/** The part of a wide board's row a widget takes: a quarter, a third, half, two thirds, or all of it. */
export type Size = 'q' | 's' | 'm' | 't' | 'l';

/** Where a widget sits on its board: what every widget has, whatever it shows. */
export type Placed = {
    id: string;
    size: Size;
    /** The narrowest size that keeps names readable and figures whole. The server decides it. */
    least: Size;
    hidden: boolean;
};

/** One of the overview's built-in panels. */
export type PanelWidget = Placed & { type: 'panel' };

export type Chart = 'kpi' | 'trend' | 'bars' | 'table' | 'funnel';
/** How a metric is split into rows; empty is one total. */
export type Dimension =
    | ''
    | 'day'
    | 'store'
    | 'device'
    | 'channel'
    | 'page'
    | 'prop'
    | 'presence'
    | 'campaign'
    | 'product';
export type Operator = 'ratio' | 'difference' | 'percent';

/** What a query widget reads from the metric catalog. A combined query is a derived metric: A against B, row by row. */
export type Query = {
    metric: string;
    event?: string;
    by?: Dimension;
    prop?: string;
    limit?: number;
    combine?: { op: Operator; metric: string; event?: string };
};

/** A widget of a board of the merchant's own: a metric of the catalog, drawn as one chart. Steps make a funnel. */
export type QueryWidget = Placed & { type: 'query'; title: string; chart: Chart; query: Query; steps?: string[] };

export type Widget = PanelWidget | QueryWidget;

/** Version 2 gave widgets a type; the overview's layout holds panels only. */
export type Layout<W extends Widget = Widget> = { version: number; widgets: W[] };

/** The overview as one member sees it: their own layout, the team's, or Spur's, which `default` always holds. */
export type Board = {
    layout: Layout<PanelWidget>;
    source: 'member' | 'team' | 'default';
    default: Layout<PanelWidget>;
};

export const sizes: { value: Size; label: string; name: string }[] = [
    { value: 'q', label: '¼', name: 'A quarter' },
    { value: 's', label: '⅓', name: 'A third' },
    { value: 'm', label: '½', name: 'Half' },
    { value: 't', label: '⅔', name: 'Two thirds' },
    { value: 'l', label: 'Full', name: 'Full width' },
];

const rank = (size: Size) => sizes.findIndex((s) => s.value === size);

export const atLeast = (size: Size, least: Size) => (rank(size) < rank(least) ? least : size);

/** The sizes a widget can take: none that would cut its figures. */
export const sizesFrom = (least: Size) => sizes.slice(rank(least));

const columns: Record<Size, number> = { q: 3, s: 4, m: 6, t: 8, l: 12 };

/** The last widget of the wide board's row that holds the one named, or of the first row without it. */
export function endOfRow(widgets: Placed[], id: string) {
    let used = 0;
    let found = false;
    for (const [i, widget] of widgets.entries()) {
        if (used + columns[widget.size] > 12) {
            if (found) return widgets[i - 1].id;
            used = 0;
        }
        used += columns[widget.size];
        found ||= widget.id === id;
    }
    return found ? widgets.at(-1)!.id : undefined;
}

export const sourceNames: Record<Board['source'], string> = {
    member: 'Your layout',
    team: 'Team layout',
    default: 'Spur default',
};

/** The widgets with the one at `from` moved to `to`, everything else keeping its order. */
export function move<W extends Placed>(widgets: W[], from: number, to: number) {
    if (from === to || to < 0 || to >= widgets.length) return widgets;
    const next = widgets.slice();
    const [moved] = next.splice(from, 1);
    next.splice(to, 0, moved);
    return next;
}

export const change = <W extends Placed>(widgets: W[], id: string, changes: Partial<Placed>): W[] =>
    widgets.map((widget) => (widget.id === id ? { ...widget, ...changes } : widget));

export const sameLayout = (a: Placed[], b: Placed[]) =>
    a.length === b.length && a.every((w, i) => w.id === b[i].id && w.size === b[i].size && w.hidden === b[i].hidden);
