import { GripVertical } from 'lucide-react';
import {
    useEffect,
    useRef,
    useState,
    type Dispatch,
    type DragEvent,
    type KeyboardEvent,
    type ReactNode,
    type SetStateAction,
} from 'react';
import { Grid } from './Grid';
import { change, move, sizes, type Placed } from './layout';

type Props<W extends Placed> = {
    widgets: W[];
    onChange: Dispatch<SetStateAction<W[]>>;
    title: (widget: W) => string;
    /** The id of the line that tells how to move a widget, which every handle points to. */
    hint: string;
    /** Actions of the widget beside its width, such as hiding or removing it. */
    controls: (widget: W) => ReactNode;
    /** What the widget shows while it is arranged. */
    children: (widget: W) => ReactNode;
};

const moveKeys: Record<string, number> = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 };

/** Arranges the widgets of a board: drag them, move one with the arrow keys on its handle, and set its width. */
export default function Arrange<W extends Placed>({ widgets, onChange, title, hint, controls, children }: Props<W>) {
    const [dragging, setDragging] = useState<string | null>(null);
    const [announcement, setAnnouncement] = useState('');
    const moved = useRef<string | null>(null);
    const position = (id: string, list = widgets) => list.findIndex((w) => w.id === id);

    // Reordering moves the focused handle's node, which drops its focus in some browsers.
    useEffect(() => {
        if (!moved.current) return;
        document.querySelector<HTMLElement>(`[data-handle="${moved.current}"]`)?.focus();
        moved.current = null;
    }, [widgets]);

    function announce(widget: W, list = widgets) {
        setAnnouncement(`${title(widget)}, position ${position(widget.id, list) + 1} of ${list.length}.`);
    }

    function shift(event: KeyboardEvent, widget: W) {
        const by = moveKeys[event.key];
        if (!by) return;
        event.preventDefault();
        const from = position(widget.id);
        const next = move(widgets, from, from + by);
        if (next === widgets) return;
        moved.current = widget.id;
        onChange(next);
        announce(widget, next);
    }

    function dragOver(event: DragEvent, target: W) {
        if (!dragging) return;
        event.preventDefault();
        if (dragging !== target.id) onChange((list) => move(list, position(dragging, list), position(target.id, list)));
    }

    return (
        <>
            <p className="sr-only" aria-live="polite">
                {announcement}
            </p>
            <Grid>
                {widgets.map((widget) => (
                    <div
                        key={widget.id}
                        className="widget"
                        data-size={widget.size}
                        data-hidden={widget.hidden || undefined}
                        data-dragging={dragging === widget.id || undefined}
                        draggable
                        onDragStart={(event) => {
                            event.dataTransfer.effectAllowed = 'move';
                            event.dataTransfer.setData('text/plain', widget.id);
                            setDragging(widget.id);
                        }}
                        onDragOver={(event) => dragOver(event, widget)}
                        onDrop={(event) => event.preventDefault()}
                        onDragEnd={() => {
                            setDragging(null);
                            announce(widget);
                        }}
                    >
                        <div className="widget-bar">
                            <button
                                className="icon widget-handle"
                                data-handle={widget.id}
                                aria-label={'Move ' + title(widget)}
                                aria-describedby={hint}
                                onKeyDown={(event) => shift(event, widget)}
                            >
                                <GripVertical />
                            </button>
                            <span className="widget-title">{title(widget)}</span>
                            <div className="segmented" role="group" aria-label={'Width of ' + title(widget)}>
                                {sizes.map((size) => (
                                    <button
                                        key={size.value}
                                        title={size.name}
                                        aria-label={size.name}
                                        aria-pressed={widget.size === size.value}
                                        onClick={() =>
                                            onChange((list) => change(list, widget.id, { size: size.value }))
                                        }
                                    >
                                        {size.label}
                                    </button>
                                ))}
                            </div>
                            {controls(widget)}
                        </div>
                        {children(widget)}
                    </div>
                ))}
            </Grid>
        </>
    );
}
