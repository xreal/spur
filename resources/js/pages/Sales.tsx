import { Deferred, Head } from '@inertiajs/react';
import { adminLayout } from '@/admin/AdminShell';
import { FilterBar, FilterChip, useFilters } from '@/admin/Filters';
import Loads, { Pending } from '@/admin/Loads';
import {
    checkoutFunnel,
    methodName,
    sameFilter,
    type Checkout,
    type CheckoutFilter,
    type Choice,
    type Choices,
    type Express,
    type Friction as Reasons,
    type OrderHours,
    type Surfaces as Split,
} from '@/admin/sales';
import { isCurrent, useScope, type AdminProps, type Reported } from '@/admin/scope';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import Segmented from '@/components/Segmented';
import { number, percent } from '@/lib/format';
import useMediaQuery from '@/lib/useMediaQuery';
import FunnelPanel from '@/overview/FunnelPanel';
import { OrderHeatmap } from '@/overview/panels';
import { storeFunnel, type Pulse } from '@/overview/pulse';
import { PulseSummary } from '@/overview/PulseMetrics';
import SalesBreakdown from '@/overview/SalesBreakdown';
import ChoiceList from '@/sales/ChoiceList';
import Friction from '@/sales/Friction';
import SalesMetrics from '@/sales/SalesMetrics';
import Surfaces, { agentsShowedUp } from '@/sales/Surfaces';

type Props = AdminProps & {
    filter: CheckoutFilter;
    pulse?: Pulse & Reported;
    checkout?: Checkout;
    friction?: Reasons;
    payments?: Choices;
    shipping?: Choices;
    coupons?: Choices;
    hours?: OrderHours;
    surfaces?: Split;
};

type ChoiceFilter = 'payment_method' | 'shipping_method' | 'coupon_code';

const choices: { value: Choice; label: string; filter: ChoiceFilter; chip: string }[] = [
    { value: 'payments', label: 'Payment methods', filter: 'payment_method', chip: 'Payment' },
    { value: 'shipping', label: 'Shipping methods', filter: 'shipping_method', chip: 'Shipping' },
    { value: 'coupons', label: 'Discount codes', filter: 'coupon_code', chip: 'Code' },
];

// What a filter narrows: the carts and what they chose. The money, the store funnel and the hours read every order.
const narrowed = ['checkout', ...choices.map((c) => c.value)];

const funnelHeight = 440;

export default function Sales(props: Props) {
    const { site, period, pulse, friction, hours, surfaces } = props;
    const scope = useScope();
    const figures = useScope(pulse?.period);
    const phone = useMediaQuery('(max-width: 767px)');
    const [filter, change] = useFilters({
        payment_method: props.filter.payment,
        shipping_method: props.filter.shipping,
        coupon_code: props.filter.coupon,
        express: props.filter.express as string,
    });
    const asked: CheckoutFilter = {
        payment: filter.payment_method,
        shipping: filter.shipping_method,
        coupon: filter.coupon_code,
        express: filter.express as Express,
    };
    const filtered = Object.values(filter).some(Boolean);
    // Figures read for another period or filter are a late answer; their place waits for the current ones.
    const current = <T extends Reported & { filter: CheckoutFilter }>(read?: T) =>
        read && isCurrent(read, period) && sameFilter(read.filter, asked) ? read : undefined;
    const checkout = current(props.checkout);
    const agents = surfaces && isCurrent(surfaces, period) && agentsShowedUp(surfaces) ? surfaces : undefined;

    return (
        <main className="content">
            <Head title={'Sales & checkout · ' + site.name} />
            <PageHeading
                report={scope}
                summary={
                    <Deferred data="pulse" fallback={' '} rescue={' '}>
                        {pulse && (
                            <PulseSummary pulse={pulse} scope={figures}>
                                {checkout && <CheckoutSummary checkout={checkout} />}
                            </PulseSummary>
                        )}
                    </Deferred>
                }
            />
            <FilterBar>
                {choices.map(
                    ({ filter: key, chip }) =>
                        filter[key] && (
                            <FilterChip key={key} name={chip} clear={() => change({ [key]: '' }, narrowed)}>
                                {key === 'coupon_code' ? filter[key] : methodName(filter[key])}
                            </FilterChip>
                        ),
                )}
                {(filter.express ||
                    (checkout && checkout.current.express.count + checkout.previous.express.count > 0)) && (
                    <ExpressChoice
                        express={filter.express as Express}
                        choose={(express) => change({ express }, narrowed)}
                    />
                )}
            </FilterBar>
            {filtered && (
                <p className="panel-note">
                    The filter narrows carts by what they chose. Sales, order hours and the reasons the checkout gave
                    cover the whole shop.
                </p>
            )}
            <Loads prop="pulse" title="Sales figures" height={phone ? 269 : 358}>
                {pulse && <SalesMetrics pulse={pulse} scope={figures} phone={phone} />}
            </Loads>
            <div className="dashboard-grid">
                <Loads prop="pulse" title="Sales" height={300}>
                    {pulse && <SalesBreakdown pulse={pulse} compare={figures.compare} />}
                </Loads>
                <Loads prop="checkout" title="Friction & recovery" height={300}>
                    {checkout && (
                        <Friction
                            checkout={checkout}
                            reasons={friction && isCurrent(friction, period) ? friction : undefined}
                            compare={scope.compare}
                        />
                    )}
                </Loads>
            </div>
            <div className="dashboard-grid">
                <Loads prop="checkout" title="Checkout funnel" height={funnelHeight}>
                    {checkout && (
                        <FunnelPanel title="Checkout funnel" steps={checkoutFunnel(checkout)} compare={scope.compare} />
                    )}
                </Loads>
                {/* A filter narrows carts, which the store funnel knows nothing of, so it steps aside. */}
                {!filtered && (
                    <Loads prop="pulse" title="Store funnel" height={funnelHeight}>
                        {pulse && (
                            <FunnelPanel title="Store funnel" steps={storeFunnel(pulse)} compare={figures.compare} />
                        )}
                    </Loads>
                )}
                {choices.map(({ value, label, filter: key }) => {
                    const list = current(props[value]);
                    return (
                        <Panel key={value} title={label}>
                            <Pending prop={value} ready={!!list}>
                                {list && (
                                    <ChoiceList
                                        choices={list}
                                        select={
                                            filter[key] ? undefined : (choice) => change({ [key]: choice }, narrowed)
                                        }
                                    />
                                )}
                            </Pending>
                        </Panel>
                    );
                })}
                <Panel title="Order hours">
                    <Pending prop="hours" ready={!!hours && isCurrent(hours, period)}>
                        {hours && <OrderHeatmap orders={hours.orders} />}
                    </Pending>
                </Panel>
            </div>
            {agents && (
                <Panel title="Storefront & agents">
                    <Surfaces split={agents} />
                </Panel>
            )}
        </main>
    );
}
Sales.layout = adminLayout;

function CheckoutSummary({ checkout }: { checkout: Checkout }) {
    const { began, purchased } = checkout.current;
    if (!began) return null;
    if (began === 1) return <>The only checkout {purchased ? 'ended in a purchase' : 'was left'}.</>;
    return (
        <>
            {number(purchased)} of {number(began)} checkouts ended in a purchase ({percent(purchased / began, 0)}).
        </>
    );
}

const routes: { value: Express; label: string }[] = [
    { value: '', label: 'All' },
    { value: 'express', label: 'Express' },
    { value: 'standard', label: 'Standard' },
];

function ExpressChoice({ express, choose }: { express: Express; choose: (express: Express) => void }) {
    return <Segmented label="Checkout route" options={routes} value={express} onChange={choose} />;
}
