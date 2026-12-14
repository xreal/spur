export type ChannelKind = 'email' | 'slack' | 'webhook';

/** Where alerts go. Slack and webhook targets arrive as their host only; the secret reaches admins alone. */
export type Channel = {
    id: number;
    kind: ChannelKind;
    name: string;
    target: string;
    digest: boolean;
    secret?: string;
};

export type Alert = {
    id: number;
    rule: string;
    level: 'warning' | 'critical';
    headline: string;
    detail: string;
    openedAt: string;
    resolvedAt: string | null;
    /** Set while an open alert is silenced. */
    silencedUntil: string | null;
};

/** How long an alert can be silenced, for maintenance or a false alarm. */
export type Silence = { key: string; label: string };

export const kinds: Record<ChannelKind, { label: string; placeholder: string; hint: string }> = {
    email: { label: 'Email', placeholder: 'ops@shop.example', hint: 'One address; a team list works best.' },
    slack: {
        label: 'Slack',
        placeholder: 'https://hooks.slack.com/services/…',
        hint: 'An incoming webhook URL from the Slack app of your workspace.',
    },
    webhook: {
        label: 'Webhook',
        placeholder: 'https://ops.shop.example/hooks/alerts',
        hint: 'A public https endpoint. Requests are signed by the Standard Webhooks scheme.',
    },
};
