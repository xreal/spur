import { usePoll } from '@inertiajs/react';
import { countryName } from '@/admin/audience';
import { pollEvery, type LiveNow } from '@/admin/live';
import BarList from '@/charts/BarList';
import Flag from '@/components/Flag';
import Name from '@/components/Name';
import Panel, { PanelMessage } from '@/components/Panel';
import { number } from '@/lib/format';
import EuropeMap, { onMap } from './EuropeMap';
import { More } from './panels';

type Seen = Pick<LiveNow, 'active' | 'visitors' | 'carts' | 'countries'>;

/** The shop right now, whatever the reporting period: who is there, how many carts are open, and from where. */
export default function RightNow({ now, more, rows = 6 }: { now: Seen; more?: string; rows?: number }) {
    const { active, visitors, carts, countries } = now;
    const known = countries.filter((c) => c.key);
    // A map of Europe is only worth its place while most visitors are on it.
    const mapped = known.filter((c) => onMap(c.key)).reduce((sum, c) => sum + c.visitors, 0);
    // Nor does an empty shop leave a hole there.
    const map = !known.length || mapped >= known.reduce((sum, c) => sum + c.visitors, 0) / 2;
    return (
        <Panel title="Right now" aside={<More href={more}>Live</More>}>
            <dl className="now">
                <div>
                    <dt>On the website</dt>
                    <dd>{number(active)}</dd>
                </div>
                <div>
                    <dt>In 30 min</dt>
                    <dd>{number(visitors)}</dd>
                </div>
                <div>
                    <dt>Open carts</dt>
                    <dd>{number(carts)}</dd>
                </div>
            </dl>
            <div className="now-where">
                {map && <EuropeMap visitors={known} />}
                {known.length ? (
                    <BarList
                        caption="Visitors by country in the last 30 minutes"
                        name="Country"
                        rows={known.slice(0, map ? rows : rows + 2)}
                        rowKey={(c) => c.key}
                        measure={(c) => c.visitors}
                        label={(c) => (
                            <>
                                <Flag code={c.key} />
                                <Name>{countryName(c.key)}</Name>
                            </>
                        )}
                        columns={[{ label: 'Visitors, 30 min', value: (c) => number(c.visitors), strong: true }]}
                    />
                ) : (
                    <PanelMessage>
                        {visitors ? 'Their countries are unknown.' : 'Nobody came by in the last 30 minutes.'}
                    </PanelMessage>
                )}
            </div>
        </Panel>
    );
}

/** Keeps the figures current while the page is open and visible. */
export function KeepCurrent({ prop }: { prop: string }) {
    usePoll(pollEvery * 3, { only: [prop] }, { background: 'pause', mode: 'rest' });
    return null;
}
