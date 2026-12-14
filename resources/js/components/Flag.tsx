import { useState } from 'react';

/**
 * A country's round flag, served from the app's own public/flags (circle-flags, MIT). An unknown or missing code
 * shows the neutral flag, so names in a list stay aligned. The name always stands beside it, so screen readers
 * skip the flag.
 */
export default function Flag({ code }: { code: string }) {
    const [missing, setMissing] = useState(false);
    const known = /^[a-z]{2}$/i.test(code) && !missing;

    return (
        <img
            className="flag"
            src={`/flags/${known ? code.toLowerCase() : 'xx'}.svg`}
            alt=""
            width={16}
            height={16}
            loading="lazy"
            decoding="async"
            onError={() => setMissing(true)}
        />
    );
}
