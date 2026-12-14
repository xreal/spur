import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import SourceList from '@/acquisition/SourceList';
import { adminLayout } from '@/admin/AdminShell';
import {
    average,
    type ContentFilter,
    type Exits,
    type Goal,
    type Goals,
    type Page,
    type Pages,
    type Searches,
} from '@/admin/content';
import { DeviceChoice, FilterBar, FilterChip, useFilters, useTab } from '@/admin/Filters';
import { Pending } from '@/admin/Loads';
import { isCurrent, useScope, type AdminProps } from '@/admin/scope';
import { channelName, type Sources } from '@/admin/sources';
import BarList from '@/charts/BarList';
import PageHeading from '@/components/PageHeading';
import { PanelMessage, TabbedPanel } from '@/components/Panel';
import { duration, number, percent } from '@/lib/format';
import { describePeriod } from '@/lib/period';

type Props = AdminProps & {
    filter: ContentFilter;
    pages?: Pages;
    landings?: Sources;
    exits?: Exits;
    searches?: Searches;
    goals?: Goals;
};

const tabs = ['pages', 'landings', 'exits', 'search', 'goals'] as const;
const labels: Record<(typeof tabs)[number], string> = {
    pages: 'Pages',
    landings: 'Landing pages',
    exits: 'Outbound links',
    search: 'Search',
    goals: 'Goals',
};

// What each filter narrows; a change reloads those lists alone.
const byPage = ['pages', 'landings', 'exits', 'goals'];

export default function PagesAndSearch(props: Props) {
    const { site, period } = props;
    const scope = useScope();
    const [tab, chooseTab] = useTab(tabs);
    const [filter, change] = useFilters({
        device: props.filter.device,
        prefix: props.filter.prefix,
        goal: props.filter.goal,
        zero: props.filter.zero ? '1' : '',
    });
    // Lists read for another period or filter are a late answer; their place waits for the current ones.
    const fresh = (figures: { period: AdminProps['period'] } | undefined, matches: boolean) =>
        !!figures && isCurrent(figures, period) && matches;
    const onPages = (f?: { device: string; prefix: string }) =>
        f?.device === filter.device && f.prefix === filter.prefix;
    const pages = fresh(props.pages, onPages(props.pages?.filter)) ? props.pages : undefined;
    const exits = fresh(props.exits, onPages(props.exits?.filter)) ? props.exits : undefined;
    const landings = fresh(
        props.landings,
        props.landings?.filter.device === filter.device && props.landings.filter.landing === filter.prefix,
    )
        ? props.landings
        : undefined;
    const goals = fresh(props.goals, onPages(props.goals?.filter) && props.goals?.filter.goal === filter.goal)
        ? props.goals
        : undefined;
    const searches = fresh(props.searches, props.searches?.zeroOnly === !!filter.zero) ? props.searches : undefined;
    const narrowTo = (prefix: string) => change({ prefix }, byPage);

    const content = {
        pages: (
            <Pending prop="pages" ready={!!pages}>
                {pages && <PageList pages={pages.pages} select={(page) => narrowTo(page.path)} />}
            </Pending>
        ),
        landings: (
            <Pending prop="landings" ready={!!landings}>
                {landings && <SourceList sources={landings} select={(row) => narrowTo(row.key)} />}
            </Pending>
        ),
        exits: (
            <Pending prop="exits" ready={!!exits}>
                {exits && <ExitList exits={exits} />}
            </Pending>
        ),
        search: (
            <Pending prop="searches" ready={!!searches}>
                {searches && (
                    <SearchList
                        searches={searches}
                        zero={!!filter.zero}
                        choose={(zero) => change({ zero: zero ? '1' : '' }, ['searches'])}
                    />
                )}
            </Pending>
        ),
        goals: (
            <Pending prop="goals" ready={!!goals}>
                {goals && <GoalList goals={goals} select={(goal) => change({ goal }, ['goals'])} />}
            </Pending>
        ),
    };

    return (
        <main className="content pages">
            <Head title={'Pages & search · ' + site.name} />
            <PageHeading report={scope} summary={<Summary pages={pages} searches={searches} />} />
            {tab === 'search' ? (
                <p className="filter-note">Searches count on every device and page.</p>
            ) : (
                <FilterBar>
                    {filter.prefix && (
                        <FilterChip name="Path starts with" clear={() => narrowTo('')}>
                            {filter.prefix}
                        </FilterChip>
                    )}
                    {filter.goal && tab === 'goals' && (
                        <FilterChip name="Goal" clear={() => change({ goal: '' }, ['goals'])}>
                            {filter.goal}
                        </FilterChip>
                    )}
                    <PrefixInput prefix={filter.prefix} apply={narrowTo} />
                    <DeviceChoice device={filter.device} choose={(device) => change({ device }, byPage)} />
                </FilterBar>
            )}
            <TabbedPanel
                label="Pages and search"
                className="content-lists"
                value={tab}
                choose={chooseTab}
                tabs={tabs.map((value) => ({ value, label: labels[value], content: content[value] }))}
            />
        </main>
    );
}
PagesAndSearch.layout = adminLayout;

function Summary({ pages, searches }: { pages?: Pages; searches?: Searches }) {
    const scope = useScope(pages?.period ?? searches?.period);
    const [top] = pages?.pages ?? [];
    const total = searches?.total;
    if (!top && !total?.searches) return pages ? <>No page views {describePeriod(scope)}.</> : null;
    return (
        <>
            {top && (
                <>
                    <strong>{top.path}</strong> was read most, {number(top.views)} times {describePeriod(scope)}.{' '}
                </>
            )}
            {total && total.searches > 0 && (
                <>
                    {percent(total.zeroResults / total.searches, 0)} of {number(total.searches)} searches found nothing.
                </>
            )}
        </>
    );
}

/** A path prefix narrows every list but searches. It applies once typing pauses, like the product search. */
function PrefixInput({ prefix, apply }: { prefix: string; apply: (prefix: string) => void }) {
    const [value, setValue] = useState(prefix);
    const [applied, setApplied] = useState(prefix);
    const typing = useRef<number>(undefined);
    if (prefix !== applied) {
        setApplied(prefix);
        setValue(prefix);
    }
    useEffect(() => () => clearTimeout(typing.current), []);
    return (
        <label className="control search prefix">
            <span className="sr-only">Pages whose path starts with</span>
            <input
                type="search"
                placeholder="Path starts with /blog/"
                value={value}
                spellCheck={false}
                onChange={(event) => {
                    const next = event.target.value;
                    setValue(next);
                    clearTimeout(typing.current);
                    const path = next.trim();
                    if (path && !path.startsWith('/')) return;
                    typing.current = window.setTimeout(() => apply(path), 400);
                }}
            />
        </label>
    );
}

function PageList({ pages, select }: { pages: Page[]; select: (page: Page) => void }) {
    if (!pages.length) return <PanelMessage>No page views in this period.</PanelMessage>;
    return (
        <BarList
            caption="Pages by views"
            name="Page"
            rows={pages}
            rowKey={(p) => p.path}
            measure={(p) => p.views}
            label={(p) => p.path}
            onSelect={select}
            columns={[
                { label: 'Views', value: (p) => number(p.views), strong: true },
                { label: 'Visitors', value: (p) => number(p.visitors) },
                {
                    label: 'Avg. time',
                    value: (p) => {
                        const millis = average(p.engagedMillis, p.engagements);
                        return millis === null ? '–' : duration(millis / 1000);
                    },
                },
                {
                    label: 'Scrolled',
                    value: (p) => {
                        const depth = average(p.scroll, p.engagements);
                        return depth === null ? '–' : Math.round(depth) + '%';
                    },
                    wide: true,
                },
                { label: 'Outbound', value: (p) => number(p.outboundClicks), wide: true },
            ]}
        />
    );
}

function ExitList({ exits }: { exits: Exits }) {
    if (!exits.exits.length)
        return <PanelMessage>No visitor followed a link to another site in this period.</PanelMessage>;
    return (
        <BarList
            caption="Outbound links by clicks"
            name="Site"
            rows={exits.exits}
            rowKey={(e) => e.domain}
            measure={(e) => e.clicks}
            label={(e) => e.domain}
            columns={[
                { label: 'Clicks', value: (e) => number(e.clicks), strong: true },
                { label: 'Visitors', value: (e) => number(e.visitors) },
            ]}
        />
    );
}

// What shoppers looked for, and what the shop could not show them: demand it does not serve yet.
function SearchList({
    searches,
    zero,
    choose,
}: {
    searches: Searches;
    zero: boolean;
    choose: (zero: boolean) => void;
}) {
    const { total, terms } = searches;
    return (
        <>
            <div className="list-head">
                <p className="panel-note">
                    {total.searches
                        ? `${number(total.searches)} searches, ${percent(total.zeroResults / total.searches, 0)} without results. A term shows once two sessions searched it on a day.`
                        : 'No searches in this period.'}
                </p>
                <div className="segmented" role="group" aria-label="Searches">
                    <button aria-pressed={!zero} onClick={() => choose(false)}>
                        All
                    </button>
                    <button aria-pressed={zero} onClick={() => choose(true)}>
                        Without results
                    </button>
                </div>
            </div>
            {terms.length ? (
                <BarList
                    caption={zero ? 'Searches without results, most frequent first' : 'Searches, most frequent first'}
                    name="Search term"
                    rows={terms}
                    rowKey={(s) => s.query}
                    measure={(s) => (zero ? s.zeroResults : s.searches)}
                    label={(s) => s.query}
                    columns={[
                        { label: 'Searches', value: (s) => number(s.searches), strong: !zero },
                        { label: 'No results', value: (s) => number(s.zeroResults), strong: zero },
                    ]}
                />
            ) : (
                total.searches > 0 && (
                    <PanelMessage>
                        {zero
                            ? 'No search term came up empty for two sessions a day.'
                            : 'No term was searched by two sessions a day.'}
                    </PanelMessage>
                )
            )}
        </>
    );
}

function GoalList({ goals, select }: { goals: Goals; select: (goal: string) => void }) {
    if (!goals.goals.length)
        return (
            <PanelMessage>
                No goals in this period. Every event the site sends under its own name counts here, such as
                newsletter_signup.
            </PanelMessage>
        );
    const perHundred = (g: Goal) => (goals.visits ? (g.events / goals.visits) * 100 : null);
    const ranked = (rows: Goal[], name: string, label: (g: Goal) => string, onSelect?: (g: Goal) => void) => (
        <BarList
            caption={name + ' by events'}
            name={name}
            rows={rows}
            rowKey={(g) => g.key}
            measure={(g) => g.events}
            label={label}
            onSelect={onSelect}
            columns={[
                { label: 'Events', value: (g) => number(g.events), strong: true },
                { label: 'Visitors', value: (g) => number(g.visitors) },
                {
                    label: 'Per 100 visits',
                    value: (g) => {
                        const value = perHundred(g);
                        return value === null ? '–' : value.toFixed(1);
                    },
                    wide: true,
                },
            ]}
        />
    );
    return (
        <>
            {ranked(
                goals.goals,
                'Goal',
                (g) => g.key,
                (g) => select(g.key),
            )}
            {goals.filter.goal && (
                <div className="goal-breakdown">
                    <section aria-label="By channel">
                        <h3>By channel</h3>
                        {ranked(goals.sources, 'Channel', (g) => channelName(g.key))}
                    </section>
                    <section aria-label="By page">
                        <h3>By page</h3>
                        {ranked(goals.pages, 'Page', (g) => g.key || '–')}
                    </section>
                </div>
            )}
        </>
    );
}
