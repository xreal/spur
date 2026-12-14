import { useMemo, useState } from 'react';
import Field from '@/components/Field';

export type ConsentMode = 'cookieless' | 'consent' | 'full';

/** A site as its settings show it. The public key sits in the shop's HTML, so it is no secret. */
export type SiteDetails = {
    id: number;
    name: string;
    domain: string;
    publicKey: string;
    currency: string;
    timezone: string;
    consentMode: ConsentMode;
    retentionDays: number;
    environment: string;
};

/** The choices the server accepts for a site's details. */
export type SiteOptions = {
    currencies: string[];
    retention: { min: number; max: number };
};

const consentModes: Record<ConsentMode, { label: string; hint: string }> = {
    cookieless: {
        label: 'Cookieless',
        hint: 'Never recognizes a visitor across days and stores nothing in the browser. No banner needed.',
    },
    consent: {
        label: 'After consent',
        hint: 'Cookieless until the shop’s banner reports consent, then recognizes returning visitors.',
    },
    full: {
        label: 'Full recognition',
        hint: 'Recognizes visitors unless they decline or send Global Privacy Control. For shops outside consent-first jurisdictions.',
    },
};

const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

/**
 * The details of a site, to add one or to change it. Field names are what the server validates; members see the
 * same fields disabled, so they can read but not change them.
 */
export default function SiteFields({
    site,
    options,
    errors,
}: {
    /** Missing while adding a site. */
    site?: SiteDetails;
    options: SiteOptions;
    errors: Record<string, string>;
}) {
    const [consent, setConsent] = useState<ConsentMode>(site?.consentMode ?? 'consent');
    const timezone = site?.timezone ?? browserZone();
    const zones = useMemo(
        () => [...new Set([timezone, 'UTC', ...Intl.supportedValuesOf('timeZone')])].sort(),
        [timezone],
    );
    const { min, max } = options.retention;

    return (
        <>
            <div className="field-row">
                <Field label="Name" error={errors.name}>
                    <input name="name" defaultValue={site?.name} maxLength={100} required placeholder="My shop" />
                </Field>
                <Field label="Domain" error={errors.domain} hint="Events from this domain and its subdomains count.">
                    <input
                        name="domain"
                        defaultValue={site?.domain}
                        maxLength={255}
                        required
                        placeholder="shop.com"
                        inputMode="url"
                        autoCapitalize="none"
                        spellCheck={false}
                    />
                </Field>
            </div>
            <div className="field-row">
                <Field label="Currency" error={errors.currency} hint="Revenue is reported in it.">
                    <select name="currency" defaultValue={site?.currency ?? 'EUR'}>
                        {options.currencies.map((currency) => (
                            <option key={currency}>{currency}</option>
                        ))}
                    </select>
                </Field>
                <Field label="Time zone" error={errors.timezone} hint="Report days start at midnight here.">
                    <select name="timezone" defaultValue={timezone}>
                        {zones.map((zone) => (
                            <option key={zone}>{zone}</option>
                        ))}
                    </select>
                </Field>
            </div>
            <Field label="Visitor recognition" error={errors.consent_mode} hint={consentModes[consent].hint}>
                <select
                    name="consent_mode"
                    value={consent}
                    onChange={(event) => setConsent(event.target.value as ConsentMode)}
                >
                    {Object.entries(consentModes).map(([value, { label }]) => (
                        <option key={value} value={value}>
                            {label}
                        </option>
                    ))}
                </select>
            </Field>
            <div className="field-row">
                <Field
                    label="Keep raw events"
                    error={errors.retention_days}
                    hint={`${min} to ${max} days. Reports keep their history.`}
                >
                    <input
                        name="retention_days"
                        type="number"
                        inputMode="numeric"
                        min={min}
                        max={max}
                        defaultValue={site?.retentionDays ?? max}
                        required
                    />
                </Field>
                <Field
                    label="Environment"
                    error={errors.environment}
                    hint="live, or a test environment such as OrbCart’s test."
                >
                    <input
                        name="environment"
                        defaultValue={site?.environment ?? 'live'}
                        maxLength={64}
                        required
                        autoCapitalize="none"
                        spellCheck={false}
                    />
                </Field>
            </div>
        </>
    );
}

/** Form fields arrive as strings; the server wants the retention as a number. */
export const siteData = (data: Record<string, unknown>) => ({ ...data, retention_days: Number(data.retention_days) });
