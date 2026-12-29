import type { Chart, Dimension, Operator, Query, QueryWidget, Size } from './layout';

/** What a metric's values count. A merchant's event value measures money, seconds, pieces or a plain number. */
export type Unit =
    | 'events'
    | 'sessions'
    | 'orders'
    | 'per_100_sessions'
    | 'share'
    | 'money'
    | 'seconds'
    | 'pieces'
    | 'number';

/** The shop's own figures a metric reads, which stay empty until they are imported on the Data screen. */
export type Dataset = 'ad_spend' | 'product_costs' | 'targets';

/** A metric of the catalog. One without a unit is measured: it takes the unit of its event's value. */
export type Metric = {
    id: string;
    view: string;
    unit?: Unit;
    dimensions: Dimension[];
    max_days?: number;
    needs_event: boolean;
    datasets?: Dataset[];
    /** A fixed combination of two metrics, such as ROAS, which combines with no third. */
    derived?: boolean;
};

export type CustomEvent = { name: string; props: string[] };

/** What the widget editor offers: the catalog, the site's own events and what each event's value measures. */
export type Editor = {
    metrics: Metric[];
    events: CustomEvent[];
    units: Record<string, Unit>;
    measures: Unit[];
    /** The narrowest size of each chart. */
    least: Record<Chart, Size>;
};

/** The part of a query widget its editor changes. */
export type WidgetDraft = Pick<QueryWidget, 'title' | 'chart' | 'query' | 'steps'>;

const metricNames: Record<string, string> = {
    net_sales: 'Net sales',
    orders: 'Orders',
    sessions: 'Sessions',
    ad_spend: 'Ad spend',
    roas: 'ROAS, net sales / ad spend',
    cost_per_order: 'Ad spend per order',
    product_cost: 'Cost of goods sold',
    gross_profit: 'Gross profit',
    gross_margin: 'Gross margin',
    poas: 'POAS, gross profit / ad spend',
    net_sales_target: 'Net sales target',
    orders_target: 'Orders target',
    event_count: 'Events',
    event_sessions: 'Sessions with the event',
    event_rate: 'Per 100 sessions',
    event_value_sum: 'Value, sum',
    event_value_average: 'Value, average',
    event_value_median: 'Value, median',
    event_value_p95: 'Value, 95th percentile',
    event_conversion: 'Conversion with and without the event',
    event_revenue_per_session: 'Revenue per session with and without the event',
};

export const metricName = (id: string) => metricNames[id] ?? id;

export const dimensionNames: Record<Dimension, string> = {
    '': 'Total',
    day: 'Day',
    store: 'Store',
    device: 'Device',
    channel: 'Channel',
    page: 'Page',
    prop: 'Prop',
    presence: 'With / without',
    campaign: 'Campaign',
    product: 'Product',
};

export const unitNames: Partial<Record<Unit, string>> = {
    money: 'Money',
    seconds: 'Seconds',
    pieces: 'Pieces',
    number: 'Number',
};

export const chartNames: Record<Chart, string> = {
    kpi: 'KPI',
    trend: 'Trend',
    bars: 'Bars',
    table: 'Table',
    funnel: 'Funnel',
};

export const operatorNames: Record<Operator, string> = {
    ratio: 'Ratio, A / B',
    difference: 'Difference, A − B',
    percent: 'Percentage, A / B × 100',
};

const charts: Chart[] = ['kpi', 'trend', 'bars', 'table', 'funnel'];
const operators: Operator[] = ['ratio', 'difference', 'percent'];

// A funnel compares its steps, so they must count alike: events or sessions, never values of different units.
const funnelMetrics = ['event_count', 'event_sessions'];
export const maxSteps = 6;

/**
 * Conversion and revenue per session count the purchases spur.js saw in the browser, not the shop's ledger; so do
 * margins, since only the browser knows which SKUs an order held.
 */
export const readsBrowserPurchases = (metric: string) =>
    ['event_conversion', 'event_revenue_per_session', 'product_cost', 'gross_profit', 'gross_margin', 'poas'].includes(
        metric,
    );

const datasetNames: Record<Dataset, string> = {
    ad_spend: 'ad spend',
    product_costs: 'unit costs',
    targets: 'targets',
};

/** Which of the shop's own figures a metric reads, for the hint that they come from the Data screen. */
export const readsDatasets = (metric: Metric) =>
    metric.datasets?.length
        ? 'Reads your ' + metric.datasets.map((d) => datasetNames[d]).join(' and ') + ' from the Data screen.'
        : undefined;

/** Whether a chart draws rows split by `by`: a KPI one total, a trend days, bars and tables the rows of a split. */
export function draws(chart: Chart, by: Dimension) {
    switch (chart) {
        case 'kpi':
        case 'funnel':
            return by === '';
        case 'trend':
            return by === 'day';
        case 'bars':
            return by !== '' && by !== 'day';
        case 'table':
            return by !== '';
    }
}

export const chartsFor = (metric: Metric) =>
    charts.filter((chart) =>
        chart === 'funnel' ? funnelMetrics.includes(metric.id) : metric.dimensions.some((by) => draws(chart, by)),
    );

export const splitsFor = (chart: Chart, metric: Metric, props: string[]) =>
    metric.dimensions.filter((by) => draws(chart, by) && (by !== 'prop' || props.length > 0));

export const unitOf = (metric: Metric, event: string | undefined, units: Editor['units']): Unit =>
    metric.unit ?? (event ? units[event] : undefined) ?? 'number';

/** The second metrics a derived one may use: those split the same way. Pages are too many to line two up. */
export const partnersFor = (metrics: Metric[], by: Dimension) =>
    by === 'page' ? [] : metrics.filter((metric) => !metric.derived && metric.dimensions.includes(by));

/** A difference subtracts like from like; a ratio and a percentage relate any two. */
export function operatorsFor(editor: Editor, query: Query) {
    const second = query.combine && find(editor, query.combine.metric);
    const first = find(editor, query.metric);
    if (!first || !second) return operators;
    const same = unitOf(first, query.event, editor.units) === unitOf(second, query.combine?.event, editor.units);
    return same ? operators : operators.filter((op) => op !== 'difference');
}

export const find = (editor: Editor, id: string) => editor.metrics.find((metric) => metric.id === id);

/** The event names to choose from, keeping one the widget already reads even if it was not seen lately. */
export function eventNames(editor: Editor, current?: string) {
    const names = editor.events.map((event) => event.name);
    return current && !names.includes(current) ? [current, ...names] : names;
}

export function propsOf(editor: Editor, event?: string, current?: string) {
    const props = editor.events.find((e) => e.name === event)?.props ?? [];
    return current && !props.includes(current) ? [current, ...props] : props;
}

/** The first event of the list that is not taken yet, so a new step or partner starts on something useful. */
const nextEvent = (editor: Editor, taken: (string | undefined)[]) =>
    eventNames(editor).find((name) => !taken.includes(name)) ?? eventNames(editor)[0];

/**
 * The draft made consistent after a change: the chart, split, prop, partner and steps the metric no longer allows
 * give way to the first ones it does, so the editor never offers a combination the server refuses.
 */
export function settle(draft: WidgetDraft, editor: Editor): WidgetDraft {
    const { query } = draft;
    const metric = find(editor, query.metric) ?? editor.metrics[0];
    const event = metric.needs_event ? (query.event ?? nextEvent(editor, [])) : undefined;
    const possible = chartsFor(metric);
    const chart = possible.includes(draft.chart) ? draft.chart : possible[0];
    if (chart === 'funnel') {
        const steps = draft.steps?.length ? draft.steps : [event, nextEvent(editor, [event])].filter(isEvent);
        return { ...draft, chart, query: { metric: metric.id }, steps };
    }

    const props = propsOf(editor, event, query.prop);
    const splits = splitsFor(chart, metric, props);
    const by = splits.includes(query.by ?? '') ? (query.by ?? '') : splits[0];
    const prop = by === 'prop' ? (query.prop && props.includes(query.prop) ? query.prop : props[0]) : undefined;
    const settled: Query = { metric: metric.id, event, by, prop, limit: query.limit };
    if (query.combine && !metric.derived) settled.combine = settleCombine(editor, settled, query.combine);
    return { ...draft, chart, query: settled, steps: undefined };
}

const isEvent = (name: string | undefined): name is string => name !== undefined;

function settleCombine(editor: Editor, query: Query, combine: NonNullable<Query['combine']>) {
    const partners = partnersFor(editor.metrics, query.by ?? '');
    const partner = partners.find((metric) => metric.id === combine.metric) ?? partners[0];
    if (!partner) return undefined;
    const event = partner.needs_event ? (combine.event ?? nextEvent(editor, [query.event])) : undefined;
    const next = { op: combine.op, metric: partner.id, event };
    const ops = operatorsFor(editor, { ...query, combine: next });
    return { ...next, op: ops.includes(combine.op) ? combine.op : ops[0] };
}

/** A query widget's new combination, starting on the first partner the split allows. */
export function startCombine(editor: Editor, query: Query): Query['combine'] {
    return settleCombine(editor, query, { op: 'ratio', metric: query.metric });
}

export const newStep = (editor: Editor, steps: string[]) => nextEvent(editor, steps);

/** Why the draft cannot go on the board yet, in the words of the editor; nothing when it can. */
export function missing(draft: WidgetDraft, editor: Editor) {
    const metric = find(editor, draft.query.metric);
    if (!metric) return 'Choose a metric.';
    if (draft.chart === 'funnel') {
        const steps = draft.steps ?? [];
        if (steps.length < 2 || steps.length > maxSteps || steps.some((step) => !step))
            return 'A funnel needs 2 to 6 steps.';
        return new Set(steps).size < steps.length ? 'Each step needs an event of its own.' : null;
    }
    if (metric.needs_event && !draft.query.event) return 'Choose an event.';
    if (draft.query.by === 'prop' && !draft.query.prop) return 'Choose a prop.';
    const partner = draft.query.combine && find(editor, draft.query.combine.metric);
    if (partner?.needs_event && !draft.query.combine?.event) return 'Choose an event for the second metric.';
    return null;
}

/** A title the widget can carry until the merchant names it, such as "Events of newsletter_signup by channel". */
export function suggestTitle({ chart, query, steps }: WidgetDraft) {
    if (chart === 'funnel') return steps?.length ? steps.join(' → ') : metricName(query.metric);
    const name = metricName(query.metric) + (query.event ? ' of ' + query.event : '');
    const derived = query.combine ? ' against ' + metricName(query.combine.metric).toLowerCase() : '';
    const split = query.by === 'prop' ? query.prop : dimensionNames[query.by ?? ''].toLowerCase();
    const by = query.by && query.by !== 'day' && query.by !== 'presence' ? ' by ' + split : '';
    return (name + derived + by).slice(0, 80);
}

// A day without rows counted nothing: no events is zero events. An average, a rate or a derived value of nothing
// is undefined and stays a gap.
const sums = [
    'net_sales',
    'orders',
    'sessions',
    'event_count',
    'event_sessions',
    'event_value_sum',
    'ad_spend',
    'product_cost',
    'gross_profit',
];
export const missingIsZero = (query: Query) => !query.combine && sums.includes(query.metric);

/** Whether two widgets read the same figures, so one's loaded figures may stand in for the other's. */
export const readsAlike = (a: WidgetDraft, b: WidgetDraft) => a.chart === b.chart && canonical(a) === canonical(b);

const canonical = ({ query: q, steps }: WidgetDraft) =>
    JSON.stringify([
        q.metric,
        q.event,
        q.by || '',
        q.prop,
        q.limit,
        q.combine?.op,
        q.combine?.metric,
        q.combine?.event,
        steps ?? [],
    ]);
