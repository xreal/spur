import type { Tracking as TrackingFigures } from '@/admin/health';
import Panel from '@/components/Panel';
import { number, percent } from '@/lib/format';

const hour = 60 * 60 * 1000;
const when = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

const providers: Record<string, string> = {
    orbcart: 'OrbCart',
    shopify: 'Shopify',
    shopware: 'Shopware',
    woocommerce: 'WooCommerce',
};

// Events count by the hour they arrived in: the current or the last hour is live, anything older is quiet.
function events(lastHour: string | null, now: number) {
    if (!lastHour) return { tone: 'negative', label: 'No events yet', detail: 'Add the script to the shop to start.' };
    const quiet = now - Date.parse(lastHour);
    if (quiet < 2 * hour) return { tone: 'positive', label: 'Arriving', detail: 'Events in the last hour.' };
    return {
        tone: 'warning',
        label: 'Quiet',
        detail: 'Last events in the hour from ' + when.format(Date.parse(lastHour)) + '.',
    };
}

function orders({ providers: connected, lastDelivery, pending, retrying }: TrackingFigures['webhooks']) {
    if (!connected.length) return { tone: undefined, label: 'Not connected', detail: 'No shop sends its orders yet.' };
    if (retrying)
        return {
            tone: 'warning',
            label: 'Retrying',
            detail: `${number(retrying)} of ${number(pending)} orders wait to be counted after a failed write.`,
        };
    return {
        tone: 'positive',
        label: 'Connected',
        detail: lastDelivery
            ? 'Last delivery ' + when.format(Date.parse(lastDelivery)) + '.'
            : 'No delivery in the last 35 days.',
    };
}

/** Whether events and orders reach Spur, and how many visitors agreed to be recognised in the period. */
export default function Tracking({ tracking, now }: { tracking: TrackingFigures; now: number }) {
    const tracker = events(tracking.lastHour, now);
    const shop = orders(tracking.webhooks);
    const names = tracking.webhooks.providers.map((p) => providers[p] ?? p).join(', ');
    return (
        <Panel title="Tracking" className="tracking">
            <dl className="tracking-facts">
                <div>
                    <dt>Storefront events</dt>
                    <dd>
                        <span className="status" data-tone={tracker.tone}>
                            {tracker.label}
                        </span>
                        <small>{tracker.detail}</small>
                    </dd>
                </div>
                <div>
                    <dt>Orders{names && ' from ' + names}</dt>
                    <dd>
                        <span className="status" data-tone={shop.tone}>
                            {shop.label}
                        </span>
                        <small>{shop.detail}</small>
                    </dd>
                </div>
                <div>
                    <dt>Consent</dt>
                    <dd>
                        <strong>
                            {tracking.visitors ? percent(tracking.consentedVisitors / tracking.visitors, 0) : '–'}
                        </strong>
                        <small>
                            {tracking.visitors
                                ? `${number(tracking.consentedVisitors)} of ${number(tracking.visitors)} visitors agreed to be recognised.`
                                : 'No visitors in this period.'}
                        </small>
                    </dd>
                </div>
            </dl>
        </Panel>
    );
}
