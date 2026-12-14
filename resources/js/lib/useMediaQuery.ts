import { useEffect, useMemo, useState } from 'react';

export default function useMediaQuery(query: string) {
    const media = useMemo(() => matchMedia(query), [query]);
    const [matches, setMatches] = useState(media.matches);
    useEffect(() => {
        function update() {
            setMatches(media.matches);
        }
        update();
        media.addEventListener('change', update);
        return () => media.removeEventListener('change', update);
    }, [media]);
    return matches;
}
