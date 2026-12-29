import type { LiveCount } from '@/admin/live';
import europe from './europe.json';

const { dots } = europe;
const places = europe.at as unknown as Record<string, [number, number] | undefined>;

export const onMap = (country: string) => places[country.toUpperCase()] !== undefined;

// Zero-length strokes with round caps: one path draws every dot of the land.
const land = Array.from({ length: dots.length / 2 }, (_, i) => `M${dots[2 * i] / 10} ${dots[2 * i + 1] / 10}h0`).join(
    '',
);

/** Europe in dots, each country marked as large as its visitors are many. The list beside it has the figures. */
export default function EuropeMap({ visitors }: { visitors: LiveCount[] }) {
    const shown = visitors.filter((c) => onMap(c.key));
    const most = Math.max(...shown.map((c) => c.visitors));
    return (
        <svg className="map" viewBox="0 0 300 190" preserveAspectRatio="xMidYMid slice" aria-hidden>
            <path className="map-land" d={land} />
            {shown.toReversed().map(({ key, visitors }) => {
                const [x, y] = places[key.toUpperCase()]!;
                return (
                    <g key={key} className="map-mark">
                        <circle cx={x} cy={y} r={4 + 13 * Math.sqrt(visitors / most)} />
                        <circle cx={x} cy={y} r={2.6} />
                    </g>
                );
            })}
        </svg>
    );
}
