import { Form, Head, Link, usePage } from '@inertiajs/react';
import { LayoutDashboard, Plus } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import { screenUrl, type AdminProps } from '@/admin/scope';
import Field from '@/components/Field';
import PageHeading from '@/components/PageHeading';
import Panel, { PanelMessage } from '@/components/Panel';
import { number } from '@/lib/format';

type Props = AdminProps & { boards: { id: number; name: string; widgets: number }[] };

const maxBoards = 20;

// The team's own boards. Everyone reads them; admins start, change and delete them.
export default function Boards({ site, base, manages, boards }: Props) {
    const { url } = usePage();
    return (
        <main className="content">
            <Head title={'Boards · ' + site.name} />
            <PageHeading summary="Boards of the team’s own: the metrics and events that matter to this shop, on one page." />
            <Panel title="Boards">
                {boards.length ? (
                    <ul className="rows">
                        {boards.map((board) => (
                            <li key={board.id}>
                                <Link className="row" href={screenUrl(base, 'boards/' + board.id, url)}>
                                    <LayoutDashboard />
                                    <span className="row-name">
                                        <strong>{board.name}</strong>
                                    </span>
                                    <span className="row-aside">{widgetCount(board.widgets)}</span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>
                        {manages
                            ? 'No boards yet. Start one and pick the metrics the team should see.'
                            : 'No boards yet. An admin of the shop starts them.'}
                    </PanelMessage>
                )}
                {manages &&
                    (boards.length < maxBoards ? (
                        <NewBoard action={`/admin/${site.id}/boards`} />
                    ) : (
                        <p className="panel-foot">Keep at most {maxBoards} boards; delete one to start another.</p>
                    ))}
            </Panel>
        </main>
    );
}
Boards.layout = adminLayout;

const widgetCount = (count: number) => (count === 1 ? '1 widget' : number(count) + ' widgets');

function NewBoard({ action }: { action: string }) {
    return (
        <Form action={action} method="post" className="form new-board">
            {({ errors, processing }) => (
                <>
                    <Field label="New board" error={errors.name}>
                        <input name="name" maxLength={64} required placeholder="Newsletter" autoComplete="off" />
                    </Field>
                    <button type="submit" className="control" disabled={processing}>
                        <Plus />
                        Start board
                    </button>
                </>
            )}
        </Form>
    );
}
