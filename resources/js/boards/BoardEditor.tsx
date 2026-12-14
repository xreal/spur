import { router } from '@inertiajs/react';
import { Check, Pencil, Plus, RotateCw, Trash2, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import Field from '@/components/Field';
import { PanelMessage } from '@/components/Panel';
import Arrange from './Arrange';
import { readsAlike, type WidgetDraft } from './catalog';
import type { Placed } from './layout';
import type { ShownWidget } from './QueryWidget';
import type { Pickers } from './usePickers';
import WidgetEditor from './WidgetEditor';

type Props = {
    board: { id: number; name: string; widgets: ShownWidget[] };
    /** The board's own URL, which saves and deletes it. */
    url: string;
    unitUrl: string;
    pickers: Pickers;
    /** A widget with the figures it already loaded. */
    preview: (widget: ShownWidget) => ReactNode;
    onClose: () => void;
};

const maxWidgets = 12;

/** Edits a draft of the whole board; only saving sends it, in one request, and the server checks every widget again. */
export default function BoardEditor({ board, url, unitUrl, pickers, preview, onClose }: Props) {
    const [name, setName] = useState(board.name);
    const [draft, setDraft] = useState(board.widgets);
    // Each opening starts a fresh form; closing keeps the widget so the dialog can fade out with it.
    const [editing, setEditing] = useState<{ widget: ShownWidget | null; open: boolean; session: number }>({
        widget: null,
        open: false,
        session: 0,
    });
    const [saving, setSaving] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [errors, setErrors] = useState<Record<string, string>>({});
    // Errors name widgets by their place in the request; this keeps the ids that were sent in that order.
    const [sent, setSent] = useState<string[]>([]);

    const open = (widget: ShownWidget | null) => setEditing((e) => ({ widget, open: true, session: e.session + 1 }));
    const close = () => setEditing((e) => ({ ...e, open: false }));

    function apply(changes: WidgetDraft) {
        const target = editing.widget;
        setDraft((widgets) =>
            target
                ? widgets.map((w) => (w.id === target.id ? { ...w, ...changes } : w))
                : [
                      ...widgets,
                      { ...changes, id: nextId(widgets), type: 'query', size: 'm', hidden: false, available: true },
                  ],
        );
        close();
    }

    function save() {
        setSaving(true);
        setSent(draft.map((w) => w.id));
        const widgets = draft.map(({ id, size, title, chart, query, steps }) => ({
            id,
            size,
            title,
            chart,
            query,
            steps,
        }));
        router.put(
            url,
            { name, widgets },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: onClose,
                onError: setErrors,
                onFinish: () => setSaving(false),
            },
        );
    }

    const errorOf = (widget: ShownWidget) => {
        const index = sent.indexOf(widget.id);
        return index < 0 ? undefined : Object.entries(errors).find(([key]) => key.startsWith(`widgets.${index}.`))?.[1];
    };

    // Figures loaded for the saved widget still show what it reads, whatever its new title or width.
    const loaded = (widget: ShownWidget) => {
        const saved = board.widgets.find((w) => w.id === widget.id);
        return saved !== undefined && saved.available && readsAlike(saved, widget);
    };

    const full = draft.length >= maxWidgets;
    const add = (
        <button
            className="control"
            disabled={full}
            title={full ? 'A board holds 12 widgets' : undefined}
            onClick={() => open(null)}
        >
            <Plus />
            Add widget
        </button>
    );

    return (
        <div className="customizing">
            <div className="board-toolbar" role="group" aria-label="Edit board">
                <div className="board-name">
                    <Field label="Name" error={errors.name}>
                        <input value={name} maxLength={64} required onChange={(e) => setName(e.target.value)} />
                    </Field>
                    <span id="board-hint">
                        Shared with the team. Drag widgets, or move one with the arrow keys on its handle.
                    </span>
                </div>
                <div className="actions">
                    {deleting ? (
                        <span className="confirm-delete" role="group" aria-label="Delete this board?">
                            <button className="control danger" onClick={() => router.delete(url)}>
                                Delete for the team
                            </button>
                            <button className="control" onClick={() => setDeleting(false)}>
                                Keep
                            </button>
                        </span>
                    ) : (
                        <button className="control" onClick={() => setDeleting(true)}>
                            <Trash2 />
                            Delete board
                        </button>
                    )}
                    {add}
                    <button className="control" disabled={saving} onClick={onClose}>
                        <X />
                        Cancel
                    </button>
                    <button className="control primary" disabled={saving || !name.trim()} onClick={save}>
                        <Check />
                        Save
                    </button>
                </div>
            </div>
            {errors.widgets && (
                <p className="board-error" role="alert">
                    {errors.widgets}
                </p>
            )}
            {pickers.failed && !pickers.editor && (
                <p className="board-error" role="alert">
                    The metrics could not be loaded.
                    <button className="inline-action" onClick={pickers.load}>
                        <RotateCw size={13} /> Try again
                    </button>
                </p>
            )}
            {draft.length ? (
                <Arrange
                    widgets={draft}
                    onChange={setDraft}
                    title={(widget) => widget.title}
                    hint="board-hint"
                    controls={(widget) => (
                        <>
                            <button
                                className="icon"
                                aria-label={'Edit ' + widget.title}
                                title="Edit"
                                disabled={!widget.available}
                                onClick={() => open(widget)}
                            >
                                <Pencil />
                            </button>
                            <button
                                className="icon"
                                aria-label={'Remove ' + widget.title}
                                title="Remove"
                                onClick={() => setDraft(draft.filter((w) => w.id !== widget.id))}
                            >
                                <Trash2 />
                            </button>
                        </>
                    )}
                >
                    {(widget) => (
                        <>
                            {errorOf(widget) && (
                                <p className="widget-error" role="alert">
                                    {errorOf(widget)}
                                </p>
                            )}
                            {!widget.available ? (
                                <Stub title={widget.title}>No longer available. Remove it to save the board.</Stub>
                            ) : loaded(widget) ? (
                                <div className="widget-preview" inert>
                                    {preview(widget)}
                                </div>
                            ) : (
                                <Stub title={widget.title}>Loads once you save</Stub>
                            )}
                        </>
                    )}
                </Arrange>
            ) : (
                <section className="panel widget-stub" aria-label="No widgets">
                    <PanelMessage>No widgets yet. {add}</PanelMessage>
                </section>
            )}
            <WidgetEditor
                key={editing.session}
                open={editing.open}
                widget={editing.widget}
                pickers={pickers}
                unitUrl={unitUrl}
                onApply={apply}
                onClose={close}
            />
        </div>
    );
}

function Stub({ title, children }: { title: string; children: string }) {
    return (
        <section className="panel widget-stub" aria-label={title}>
            <PanelMessage>{children}</PanelMessage>
        </section>
    );
}

/** The next free id of the form w1, w2, …, never one a widget on the board already has. */
function nextId(widgets: Placed[]) {
    const numbers = widgets.map((w) => Number(/^w(\d+)$/.exec(w.id)?.[1])).filter(Number.isFinite);
    return 'w' + (Math.max(0, ...numbers) + 1);
}
