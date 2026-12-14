import { useState } from 'react';

/** The value, or the last one it had while it was defined, such as the product a closing drawer still shows. */
export default function useLast<T>(value: T | undefined): T | undefined {
    const [last, setLast] = useState(value);
    if (value !== undefined && value !== last) setLast(value);
    return value ?? last;
}
