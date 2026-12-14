import { usePage } from '@inertiajs/react';
import { useState } from 'react';
import type { AdminProps } from '@/admin/scope';
import { brandOf } from './brands';

type Props = { referrer: string; source?: never } | { source: string; referrer?: never };

/**
 * Where a visit came from at a glance: the logo of a big platform, any other referrer's own icon, else its
 * initial. The server fetches and keeps those icons, so the browser never asks a third party. Screens without a
 * site to ask for (the demo) and campaign sources that are no host show the initial. The name always stands
 * beside the icon, so screen readers skip it.
 */
export default function SourceIcon({ referrer, source }: Props) {
    const name = referrer ?? source ?? '';
    const { base } = usePage<Partial<AdminProps>>().props;
    const [missing, setMissing] = useState(false);
    const brand = brandOf(name);

    if (brand) {
        return (
            <svg className="source-icon" viewBox="0 0 24 24" style={{ color: brand.color }} aria-hidden>
                <path d={brand.path} fill="currentColor" />
            </svg>
        );
    }
    if (referrer && base && !missing) {
        return (
            <img
                className="source-icon"
                src={`${base}/favicons/${encodeURIComponent(referrer)}`}
                alt=""
                width={16}
                height={16}
                loading="lazy"
                decoding="async"
                onError={() => setMissing(true)}
            />
        );
    }
    return (
        <span className="source-icon initial" aria-hidden>
            {name.replace(/^www\./, '')[0]?.toUpperCase()}
        </span>
    );
}
