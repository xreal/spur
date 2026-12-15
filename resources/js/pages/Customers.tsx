import { Deferred, Head } from '@inertiajs/react';
import { adminLayout } from '@/admin/AdminShell';
import {
    averageOrder,
    buyerKinds,
    journeyLabel,
    returningShare,
    totalOrders,
    type BuyerKind,
    type Cohorts,
    type Customers as CustomerMix,
    type JourneyBand,
    type Journeys,
    type OrderValues as OrderValueSpread,
} from '@/admin/customers';
import Loads from '@/admin/Loads';
import { isCurrent, useScope, type AdminProps, type Reported } from '@/admin/scope';
import { measureName } from '@/admin/sources';
import BarList from '@/charts/BarList';
import Delta from '@/components/Delta';
import PageHeading from '@/components/PageHeading';
import Panel, { PanelMessage } from '@/components/Panel';
import { formatDay, moneyIn, number, percent } from '@/lib/format';
import { describePeriod, parseDay, shift } from '@/lib/period';
import { ratio } from '@/overview/pulse';
import { OrderValues, Retention } from '@/overview/panels';

type Props = AdminProps & {
    customers?: CustomerMix;
    cohorts?: Cohorts;
    orderValues?: OrderValueSpread;
    journeys?: Journeys;
};

export default function Customers(props: Props) {
    const { site, period } = props;
    const scope = useScope();
    // Figures read for another period are a late answer; their place waits for the current ones.
    const current = <T extends Reported>(figures?: T) => (figures && isCurrent(figures, period) ? figures : undefined);
    const customers = current(props.customers);
    const cohorts = current(props.cohorts);
    const orderValues = current(props.orderValues);
    const journeys = current(props.journeys);

    return (
        <main className="content">
            <Head title={'Customers · ' + site.name} />
            <PageHeading
                report={scope}
                summary={
                    <Deferred data="customers" fallback={' '} rescue={' '}>
                        {customers && <Summary customers={customers} />}
                    </Deferred>
                }
            />
            <Loads prop="customers" title="Who buys" height={236}>
                {customers && <BuyerMix customers={customers} compare={scope.compare} />}
            </Loads>
            <div className="dashboard-grid">
                <Loads prop="orderValues" title="Order value" height={262}>
                    {orderValues && <OrderValues values={orderValues} />}
                </Loads>
                <Loads prop="cohorts" title="Repeat buyers" height={262}>
                    {cohorts && <Retention cohorts={cohorts} />}
                </Loads>
            </div>
            <Loads prop="journeys" title="Way to a first purchase" height={236}>
                {journeys && <WayToPurchase journeys={journeys} />}
            </Loads>
        </main>
    );
}
Customers.layout = adminLayout;

function Summary({ customers }: { customers: CustomerMix }) {
    const scope = useScope(customers.period);
    const mix = customers.current;
    const orders = totalOrders(mix);
    const when = describePeriod(scope);
    if (!orders) return <>No orders {when}.</>;
    const share = returningShare(mix);
    if (share === null) {
        return (
            <>
                <strong>{number(orders)}</strong> {orders === 1 ? 'order' : 'orders'} {when}, none from a buyer Spur
                could recognize.
            </>
        );
    }
    const { money } = moneyIn(customers.currency);
    const returning = averageOrder(mix.returning);
    const fresh = averageOrder(mix.new);
    return (
        <>
            <strong>{percent(share, 0)}</strong> of recognized orders came from returning buyers {when}.
            {returning !== null && fresh !== null && (
                <>
                    {' '}
                    They spent {money(returning)} per order, new buyers {money(fresh)}.
                </>
            )}
        </>
    );
}

type Row = { kind: BuyerKind; label: string };

// One row per kind of buyer; the bar compares their orders, the strong figure their money.
function BuyerMix({ customers, compare }: { customers: CustomerMix; compare: boolean }) {
    const { current, previous, currency, netSales } = customers;
    const { money, compactMoney } = moneyIn(currency);
    const orders = totalOrders(current);
    if (!orders) {
        return (
            <Panel title="Who buys">
                <PanelMessage>No orders in this period.</PanelMessage>
            </Panel>
        );
    }
    const rows = buyerKinds.filter(({ kind }) => current[kind].orders || current[kind].revenue);
    const average = (kind: BuyerKind) => averageOrder(current[kind]);
    return (
        <Panel title="Who buys">
            <BarList<Row>
                rows={rows}
                caption="Orders and money by kind of buyer"
                name="Buyers"
                label={(row) => row.label}
                measure={(row) => current[row.kind].orders}
                rowKey={(row) => row.kind}
                columns={[
                    { label: 'Orders', value: ({ kind }) => number(current[kind].orders) },
                    ...(compare
                        ? [
                              {
                                  label: 'Change',
                                  value: ({ kind }: Row) => (
                                      <Delta current={current[kind].orders} previous={previous[kind].orders} />
                                  ),
                                  needs: 'full' as const,
                              },
                          ]
                        : []),
                    {
                        label: 'Share',
                        value: ({ kind }) => percent(current[kind].orders / orders, 0),
                        needs: 'full' as const,
                    },
                    {
                        label: 'Buyers',
                        value: ({ kind }) => (kind === 'unrecognized' ? '–' : number(current[kind].buyers)),
                        needs: 'full' as const,
                    },
                    {
                        label: 'Avg. order',
                        value: ({ kind }) => {
                            const value = average(kind);
                            return value === null ? '–' : money(value);
                        },
                        needs: 'full' as const,
                    },
                    {
                        label: measureName(netSales),
                        value: ({ kind }) => compactMoney(current[kind].revenue),
                        strong: true,
                    },
                ]}
            />
            <Recognition customers={customers} />
        </Panel>
    );
}

// Why some orders have no buyer, and since when Spur has known the shop's orders: both change how to read the split.
function Recognition({ customers }: { customers: CustomerMix }) {
    const { current, firstOrder, period } = customers;
    const unrecognized = current.unrecognized.orders;
    const recent = firstOrder !== null && parseDay(firstOrder) > shift(parseDay(period.from), -365);
    if (!unrecognized && !recent) return null;
    return (
        <p className="panel-foot">
            {unrecognized > 0 && (
                <>
                    Spur recognizes a buyer by the anonymous customer id the shop's order webhooks send, or by the
                    browser of a visitor who agreed to be recognized.{' '}
                    {percent(1 - unrecognized / totalOrders(current), 0)} of orders came from such buyers.{' '}
                </>
            )}
            {recent && (
                <>
                    Spur has known this shop's orders since {formatDay(parseDay(firstOrder))}; earlier buyers count as
                    new.
                </>
            )}
        </p>
    );
}

function WayToPurchase({ journeys }: { journeys: Journeys }) {
    const followed = ratio(journeys.consented, journeys.purchaseVisits);
    if (!journeys.buyers) {
        return (
            <Panel title="Way to a first purchase">
                <PanelMessage>
                    {journeys.purchaseVisits
                        ? 'No first-time buyer in this period agreed to be recognized, so no way to a purchase can be followed.'
                        : 'No purchase in this period.'}
                </PanelMessage>
            </Panel>
        );
    }
    return (
        <Panel title="Way to a first purchase">
            <p className="panel-lead">
                {journeys.buyers === 1
                    ? 'The only first-time buyer'
                    : 'Half of ' + number(journeys.buyers) + ' first-time buyers'}{' '}
                bought{' '}
                {journeys.medianDays === 0
                    ? 'on the day of their first visit'
                    : 'within ' + number(journeys.medianDays) + (journeys.medianDays === 1 ? ' day' : ' days')}{' '}
                and in{' '}
                {journeys.medianVisits === 1 ? 'their first visit' : 'at most ' + journeys.medianVisits + ' visits'}.
            </p>
            <div className="panel-split">
                <Bands bands={journeys.days} unit="day" name="Time since first visit" buyers={journeys.buyers} />
                <Bands bands={journeys.visits} unit="visit" name="Visits until purchase" buyers={journeys.buyers} />
            </div>
            {followed !== null && (
                <p className="panel-foot">
                    Only visitors who agreed to be recognized can be followed across visits, and only from then on:{' '}
                    {percent(followed, 0)} of the visits that bought in this period.
                </p>
            )}
        </Panel>
    );
}

function Bands({
    bands,
    unit,
    name,
    buyers,
}: {
    bands: JourneyBand[];
    unit: 'day' | 'visit';
    name: string;
    buyers: number;
}) {
    return (
        <BarList<JourneyBand>
            rows={bands}
            caption={name + ' of first-time buyers'}
            name={name}
            label={(band) => journeyLabel(band, unit)}
            measure={(band) => band.buyers}
            rowKey={(band) => String(band.from)}
            columns={[
                { label: 'Buyers', value: (band) => number(band.buyers) },
                { label: 'Share', value: (band) => percent(band.buyers / buyers, 0), strong: true },
            ]}
        />
    );
}
