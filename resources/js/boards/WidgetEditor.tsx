import { Dialog } from '@base-ui/react/dialog';
import { router } from '@inertiajs/react';
import { Plus, RotateCw, Trash2, X } from 'lucide-react';
import { useId, useState, type FormEvent } from 'react';
import Field from '@/components/Field';
import { PanelMessage } from '@/components/Panel';
import {
    chartNames,
    chartsFor,
    dimensionNames,
    eventNames,
    find,
    maxSteps,
    metricName,
    missing,
    newStep,
    operatorNames,
    operatorsFor,
    partnersFor,
    propsOf,
    readsBrowserPurchases,
    readsDatasets,
    settle,
    splitsFor,
    startCombine,
    suggestTitle,
    unitNames,
    type Editor,
    type Metric,
    type Unit,
    type WidgetDraft,
} from './catalog';
import type { Chart, Operator, Query } from './layout';
import type { Pickers } from './usePickers';

type Props = {
    open: boolean;
    /** The widget to change; null adds a new one. */
    widget: WidgetDraft | null;
    pickers: Pickers;
    /** Where an event's unit is saved for the whole site. */
    unitUrl: string;
    onApply: (draft: WidgetDraft) => void;
    onClose: () => void;
};

const charts: Chart[] = ['kpi', 'trend', 'bars', 'table', 'funnel'];
const operators: Operator[] = ['ratio', 'difference', 'percent'];

/** Picks what a query widget shows. It offers only what the catalog can read, so the board never saves a widget it refuses. */
export default function WidgetEditor({ open, widget, pickers, unitUrl, onApply, onClose }: Props) {
    const { editor, failed, load } = pickers;
    return (
        <Dialog.Root open={open} onOpenChange={(next) => !next && onClose()}>
            <Dialog.Portal>
                <Dialog.Backdrop className="backdrop" />
                <Dialog.Popup className="floating board-dialog">
                    <header>
                        <Dialog.Title>{widget ? 'Edit widget' : 'Add a widget'}</Dialog.Title>
                        <Dialog.Close className="icon" aria-label="Close">
                            <X />
                        </Dialog.Close>
                    </header>
                    {editor ? (
                        <Fields
                            widget={widget}
                            editor={editor}
                            unitUrl={unitUrl}
                            onUnitSaved={load}
                            onApply={onApply}
                            onClose={onClose}
                        />
                    ) : failed ? (
                        <PanelMessage>
                            <span role="alert">The metrics could not be loaded.</span>
                            <button className="control" onClick={load}>
                                <RotateCw />
                                Try again
                            </button>
                        </PanelMessage>
                    ) : (
                        <PanelMessage>
                            <span role="status">Loading metrics…</span>
                        </PanelMessage>
                    )}
                </Dialog.Popup>
            </Dialog.Portal>
        </Dialog.Root>
    );
}

type FieldsProps = Omit<Props, 'open' | 'pickers' | 'onClose'> & {
    editor: Editor;
    onUnitSaved: () => void;
    onClose: () => void;
};

function Fields({ widget, editor, unitUrl, onUnitSaved, onApply, onClose }: FieldsProps) {
    const [draft, setDraft] = useState(() =>
        settle(widget ?? { title: '', chart: 'kpi', query: blank(editor) }, editor),
    );
    const { chart, query } = draft;
    const metric = find(editor, query.metric) ?? editor.metrics[0];
    const props = propsOf(editor, query.event, query.prop);
    const splits = splitsFor(chart, metric, props);
    const reason = missing(draft, editor);

    const update = (changes: Partial<WidgetDraft>) => setDraft((d) => settle({ ...d, ...changes }, editor));
    const ask = (changes: Partial<Query>) =>
        setDraft((d) => settle({ ...d, query: { ...d.query, ...changes } }, editor));

    function submit(event: FormEvent) {
        event.preventDefault();
        if (reason) return;
        onApply({ ...draft, title: draft.title.trim() || suggestTitle(draft) });
    }

    const units = { editor, url: unitUrl, onSaved: onUnitSaved };

    return (
        <form className="widget-form" onSubmit={submit}>
            <Field label="Title">
                <input
                    value={draft.title}
                    maxLength={80}
                    placeholder={suggestTitle(draft)}
                    onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                />
            </Field>
            <Field label="Metric" hint={metricHint(metric)}>
                <select value={metric.id} onChange={(e) => ask({ metric: e.target.value })}>
                    {editor.metrics.map((m) => (
                        <option key={m.id} value={m.id}>
                            {metricName(m.id)}
                        </option>
                    ))}
                </select>
            </Field>
            {metric.needs_event && chart !== 'funnel' && (
                <EventField
                    label="Event"
                    editor={editor}
                    value={query.event}
                    onChange={(event) => ask({ event, prop: undefined })}
                />
            )}
            {chart !== 'funnel' && <UnitField metric={metric} event={query.event} {...units} />}
            <ChartChoice possible={chartsFor(metric)} value={chart} onChange={(next) => update({ chart: next })} />
            {chart === 'funnel' ? (
                <Steps editor={editor} steps={draft.steps ?? []} onChange={(steps) => update({ steps })} />
            ) : (
                <>
                    {splits.length > 1 && (
                        <Field label="Split by">
                            <select
                                value={query.by ?? ''}
                                onChange={(e) => ask({ by: splits.find((by) => by === e.target.value) })}
                            >
                                {splits.map((by) => (
                                    <option key={by} value={by}>
                                        {dimensionNames[by]}
                                    </option>
                                ))}
                            </select>
                        </Field>
                    )}
                    {query.by === 'prop' && (
                        <Field label="Prop">
                            <select value={query.prop} onChange={(e) => ask({ prop: e.target.value })}>
                                {props.map((prop) => (
                                    <option key={prop} value={prop}>
                                        {prop}
                                    </option>
                                ))}
                            </select>
                        </Field>
                    )}
                    {!metric.derived && (
                        <Combine editor={editor} query={query} onChange={(combine) => ask({ combine })} units={units} />
                    )}
                </>
            )}
            <footer>
                {reason && <small className="widget-form-reason">{reason}</small>}
                <button type="button" className="control" onClick={onClose}>
                    Cancel
                </button>
                <button type="submit" className="control primary" disabled={reason !== null}>
                    {widget ? 'Apply' : 'Add to board'}
                </button>
            </footer>
        </form>
    );
}

const blank = (editor: Editor): Query => ({ metric: editor.metrics[0].id });

function metricHint(metric: Metric) {
    const hints = [
        metric.max_days && `Reads at most the last ${metric.max_days} days.`,
        readsBrowserPurchases(metric.id) && 'Counts the purchases the browser saw.',
        readsDatasets(metric),
    ];
    return hints.filter(Boolean).join(' ') || undefined;
}

function EventField({
    label,
    editor,
    value,
    onChange,
}: {
    label: string;
    editor: Editor;
    value?: string;
    onChange: (event: string) => void;
}) {
    const names = eventNames(editor, value);
    return (
        <Field label={label} hint={names.length ? undefined : 'None of your own events arrived in the last 90 days.'}>
            <EventSelect names={names} value={value} onChange={onChange} />
        </Field>
    );
}

function EventSelect({
    names,
    value,
    onChange,
    label,
}: {
    names: string[];
    value?: string;
    onChange: (event: string) => void;
    label?: string;
}) {
    return (
        <select
            value={value ?? ''}
            aria-label={label}
            disabled={!names.length}
            onChange={(e) => onChange(e.target.value)}
        >
            {!value && <option value="">Choose an event</option>}
            {names.map((name) => (
                <option key={name} value={name}>
                    {name}
                </option>
            ))}
        </select>
    );
}

type Units = { editor: Editor; url: string; onSaved: () => void };

/** What a measured metric's event value counts. It belongs to the event, so it saves at once and for every board. */
function UnitField({ metric, event, editor, url, onSaved }: Units & { metric: Metric; event?: string }) {
    if (metric.unit || !event) return null;
    return <UnitSelect key={event} event={event} editor={editor} url={url} onSaved={onSaved} />;
}

function UnitSelect({ event, editor, url, onSaved }: Units & { event: string }) {
    const [unit, setUnit] = useState<Unit>(editor.units[event] ?? 'number');
    const [saving, setSaving] = useState(false);

    function choose(next: Unit) {
        const before = unit;
        setUnit(next);
        setSaving(true);
        router.put(
            url,
            { event, unit: next },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: onSaved,
                onError: () => setUnit(before),
                onFinish: () => setSaving(false),
            },
        );
    }

    return (
        <Field label={`Value of ${event} measures`} hint="Saved at once. Applies to this event on every board.">
            <select
                value={unit}
                disabled={saving}
                onChange={(e) => choose(editor.measures.find((m) => m === e.target.value) ?? unit)}
            >
                {editor.measures.map((measure) => (
                    <option key={measure} value={measure}>
                        {unitNames[measure] ?? measure}
                    </option>
                ))}
            </select>
        </Field>
    );
}

function ChartChoice({
    possible,
    value,
    onChange,
}: {
    possible: Chart[];
    value: Chart;
    onChange: (chart: Chart) => void;
}) {
    const id = useId();
    return (
        <div className="field">
            <span id={id}>Chart</span>
            <div className="segmented" role="group" aria-labelledby={id}>
                {charts.map((chart) => (
                    <button
                        key={chart}
                        type="button"
                        aria-pressed={chart === value}
                        disabled={!possible.includes(chart)}
                        title={possible.includes(chart) ? undefined : 'Not for this metric'}
                        onClick={() => onChange(chart)}
                    >
                        {chartNames[chart]}
                    </button>
                ))}
            </div>
        </div>
    );
}

/** A funnel's steps: 2 to 6 of the site's own events, in the order a visitor takes them. */
function Steps({ editor, steps, onChange }: { editor: Editor; steps: string[]; onChange: (steps: string[]) => void }) {
    const id = useId();
    const next = newStep(editor, steps);
    const replace = (index: number, event: string) => onChange(steps.map((step, i) => (i === index ? event : step)));
    return (
        <div className="field" role="group" aria-labelledby={id}>
            <span id={id}>Steps</span>
            <ol className="funnel-steps">
                {steps.map((step, i) => (
                    <li key={i}>
                        <span aria-hidden>{i + 1}</span>
                        <EventSelect
                            names={eventNames(editor, step)}
                            value={step}
                            label={'Step ' + (i + 1)}
                            onChange={(event) => replace(i, event)}
                        />
                        <button
                            type="button"
                            className="icon"
                            aria-label={'Remove step ' + (i + 1)}
                            disabled={steps.length <= 2}
                            onClick={() => onChange(steps.filter((_, j) => j !== i))}
                        >
                            <Trash2 />
                        </button>
                    </li>
                ))}
            </ol>
            {steps.length < maxSteps && (
                <button
                    type="button"
                    className="control add-step"
                    disabled={!next}
                    onClick={() => next && onChange([...steps, next])}
                >
                    <Plus />
                    Add step
                </button>
            )}
        </div>
    );
}

/** A derived metric: this one against a second one split the same way, row by row. */
function Combine({
    editor,
    query,
    onChange,
    units,
}: {
    editor: Editor;
    query: Query;
    onChange: (combine: Query['combine']) => void;
    units: Units;
}) {
    const partners = partnersFor(editor.metrics, query.by ?? '');
    const { combine } = query;
    if (!partners.length) return null;
    const partner = combine && find(editor, combine.metric);
    const allowed = operatorsFor(editor, query);
    return (
        <>
            <label className="field-check">
                <input
                    type="checkbox"
                    checked={combine !== undefined}
                    onChange={(e) => onChange(e.target.checked ? startCombine(editor, query) : undefined)}
                />
                <span>
                    Compare with a second metric
                    <small>Divide or subtract it row by row, split the same way.</small>
                </span>
            </label>
            {combine && partner && (
                <>
                    <div className="field-row">
                        <Field
                            label="As"
                            hint={allowed.includes('difference') ? undefined : 'A − B needs two metrics of one unit.'}
                        >
                            <select
                                value={combine.op}
                                onChange={(e) =>
                                    onChange({
                                        ...combine,
                                        op: allowed.find((op) => op === e.target.value) ?? combine.op,
                                    })
                                }
                            >
                                {operators.map((op) => (
                                    <option key={op} value={op} disabled={!allowed.includes(op)}>
                                        {operatorNames[op]}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Second metric (B)" hint={metricHint(partner)}>
                            <select
                                value={partner.id}
                                onChange={(e) => onChange({ ...combine, metric: e.target.value })}
                            >
                                {partners.map((m) => (
                                    <option key={m.id} value={m.id}>
                                        {metricName(m.id)}
                                    </option>
                                ))}
                            </select>
                        </Field>
                    </div>
                    {partner.needs_event && (
                        <EventField
                            label="Event of the second metric"
                            editor={editor}
                            value={combine.event}
                            onChange={(event) => onChange({ ...combine, event })}
                        />
                    )}
                    <UnitField metric={partner} event={combine.event} {...units} />
                </>
            )}
        </>
    );
}
