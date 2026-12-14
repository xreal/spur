import { Head, usePage } from '@inertiajs/react';
import { TrendingDown } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import Attention, { type Notice } from '@/admin/Attention';
import {
    answers,
    countryName,
    deviation,
    filterNames,
    ignored,
    languageName,
    type AudienceFilter,
    type FilterKey,
    type Segment,
    type Segments,
} from '@/admin/audience';
import { DeviceChoice, FilterBar, FilterChip, useFilters, useTab } from '@/admin/Filters';
import { Pending } from '@/admin/Loads';
import { screenUrl, useScope, type AdminProps } from '@/admin/scope';
import { conversion } from '@/admin/sources';
import SegmentList, { segmentName } from '@/audience/SegmentList';
import PageHeading from '@/components/PageHeading';
import Panel, { TabbedPanel } from '@/components/Panel';
import { number, percent } from '@/lib/format';
import { describePeriod } from '@/lib/period';

type List = 'places' | 'languages' | 'devices' | 'systems' | 'browsers';
type Props = AdminProps & { filter: AudienceFilter } & Partial<Record<List, Segments>>;

const lists: List[] = ['places', 'languages', 'devices', 'systems', 'browsers'];
const technology = [
    { value: 'devices', label: 'Devices' },
    { value: 'systems', label: 'Operating systems' },
    { value: 'browsers', label: 'Browsers' },
] as const;

// The filter a row of a report sets. Cities and versions are as far as a report drills.
const narrowedBy: Partial<Record<Segments['by'], FilterKey>> = {
    countries: 'country',
    regions: 'region',
    languages: 'language',
    devices: 'device',
    systems: 'os',
    browsers: 'browser',
};

export default function Audience(props: Props) {
    const { site, period } = props;
    const { url } = usePage();
    const scope = useScope();
    const [tab, chooseTab] = useTab(technology.map((t) => t.value));
    const [filter, change] = useFilters(props.filter);
    // A report read for another period or other filters is a late answer; its place waits for the current one.
    const current = (list: List) => {
        const segments = props[list];
        return segments && answers(segments, period, filter) ? segments : undefined;
    };
    const [places, languages, devices, systems, browsers] = lists.map(current);
    // A filter reloads the reports that honour it, and those that have not answered yet.
    const narrow = (changes: Partial<AudienceFilter>) =>
        change(
            changes,
            lists.filter((list) =>
                Object.keys(changes).some((key) => props[list]?.narrows.includes(key as FilterKey) ?? true),
            ),
        );
    const pick = (segments: Segments) => {
        const key = narrowedBy[segments.by];
        if (!key || filter[key]) return undefined;
        return (row: Segment) => narrow({ [key]: row.key } as Partial<AudienceFilter>);
    };
    const technologyLists = { devices, systems, browsers };
    const notices = falling([devices, systems, browsers], (segments, row) =>
        screenUrl(props.base, 'audience', url, filtersOf(filter, segments, row)),
    );

    return (
        <main className="content">
            <Head title={'Audience · ' + site.name} />
            <PageHeading report={scope} summary={places && <Summary places={places} />} />
            <FilterBar>
                {filter.country && (
                    <FilterChip name="Country" clear={() => narrow({ country: '', region: '' })}>
                        {countryName(filter.country)}
                    </FilterChip>
                )}
                {filter.region && (
                    <FilterChip name="Region" clear={() => narrow({ region: '' })}>
                        {filter.region}
                    </FilterChip>
                )}
                {filter.language && (
                    <FilterChip name="Language" clear={() => narrow({ language: '' })}>
                        {languageName(filter.language)}
                    </FilterChip>
                )}
                {filter.os && (
                    <FilterChip name="Operating system" clear={() => narrow({ os: '' })}>
                        {filter.os}
                    </FilterChip>
                )}
                {filter.browser && (
                    <FilterChip name="Browser" clear={() => narrow({ browser: '' })}>
                        {filter.browser}
                    </FilterChip>
                )}
                <DeviceChoice device={filter.device} choose={(device) => narrow({ device })} />
            </FilterBar>
            <Attention notices={notices} />
            <div className="dashboard-grid">
                <Panel title={placesTitle(filter)} className="audience-list">
                    <Pending prop="places" ready={!!places}>
                        {places && (
                            <>
                                <Unnarrowed segments={places} filter={filter} />
                                <SegmentList segments={places} select={pick(places)} />
                            </>
                        )}
                    </Pending>
                </Panel>
                <Panel title="Browser languages" className="audience-list">
                    <Pending prop="languages" ready={!!languages}>
                        {languages && (
                            <>
                                <Unnarrowed segments={languages} filter={filter} />
                                <SegmentList segments={languages} select={pick(languages)} />
                            </>
                        )}
                    </Pending>
                </Panel>
            </div>
            <TabbedPanel
                label="Technology"
                className="audience-list"
                value={tab}
                choose={chooseTab}
                tabs={technology.map(({ value, label }) => {
                    const segments = technologyLists[value];
                    return {
                        value,
                        label,
                        content: (
                            <Pending prop={value} ready={!!segments}>
                                {segments && (
                                    <>
                                        <Unnarrowed segments={segments} filter={filter} />
                                        <SegmentList segments={segments} select={pick(segments)} />
                                    </>
                                )}
                            </Pending>
                        ),
                    };
                })}
            />
        </main>
    );
}
Audience.layout = adminLayout;

function placesTitle(filter: AudienceFilter) {
    if (filter.region) return 'Cities in ' + filter.region;
    if (filter.country) return 'Regions of ' + countryName(filter.country);
    return 'Countries';
}

const list = new Intl.ListFormat('en', { type: 'conjunction' });

// Filters a report cannot honour are named, so its figures are never read as narrowed.
function Unnarrowed({ segments, filter }: { segments: Segments; filter: AudienceFilter }) {
    const left = ignored(segments, filter);
    if (!left.length) return null;
    return (
        <p className="panel-lead audience-note">
            This list counts every {list.format(left.map((key) => filterNames[key]))}.
        </p>
    );
}

function Summary({ places }: { places: Segments }) {
    const scope = useScope(places.period);
    const { total, rows, by, filter } = places;
    if (!total.count) return <>No visits {describePeriod(scope)}.</>;
    const rate = conversion(total);
    const where =
        by === 'cities'
            ? ' from ' + filter.region + ', ' + countryName(filter.country)
            : by === 'regions'
              ? ' from ' + countryName(filter.country)
              : '';
    const [top] = rows;
    return (
        <>
            <strong>{number(total.count)}</strong> visits{where} {describePeriod(scope)}
            {rate !== null && <>, {percent(rate)} of them bought</>}.
            {top && (
                <>
                    {' '}
                    {by === 'countries' ? countryName(top.key) : top.key} brought{' '}
                    {percent(top.visits.count / total.count, 0)} of them.
                </>
            )}
        </>
    );
}

/** The filters of the page with the one a row of a report sets, and the tab that shows that report. */
function filtersOf(filter: AudienceFilter, segments: Segments, row: Segment) {
    const filters: Record<string, string> = Object.fromEntries(Object.entries(filter).filter(([, value]) => value));
    const key = narrowedBy[segments.by];
    if (key) filters[key] = row.key;
    const tab = segments.by.startsWith('system') ? 'systems' : segments.by.startsWith('browser') ? 'browsers' : '';
    if (tab) filters.tab = tab;
    return filters;
}

const most = 2;

/**
 * Where the shop breaks: the devices, systems and browsers whose visits buy so much less than the average that
 * chance can't explain it, worst first. Rows on par or better stay quiet here; their lists show them.
 */
function falling(reports: (Segments | undefined)[], href: (segments: Segments, row: Segment) => string): Notice[] {
    return reports
        .flatMap((segments) => {
            if (!segments) return [];
            const average = conversion(segments.total);
            return segments.rows.map((row) => ({ segments, row, average, by: deviation(row.visits, average) }));
        })
        .filter(({ by }) => by < -2)
        .toSorted((a, b) => a.by - b.by)
        .slice(0, most)
        .map(({ segments, row, average }) => ({
            key: segments.by + '-' + row.key,
            icon: <TrendingDown size={18} />,
            title: (
                <>
                    {segmentName(segments, row.key)} converts {percent(conversion(row.visits) ?? 0)} of its visits,
                    against {percent(average ?? 0)} on average.
                </>
            ),
            detail: (
                <>
                    {number(row.visits.purchased)} of {number(row.visits.count)} visits bought · about{' '}
                    {number(Math.round(row.visits.count * (average ?? 0)))} would on average
                </>
            ),
            action: { label: 'Show', href: href(segments, row) },
        }));
}
