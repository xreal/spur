/**
 * A name that may be longer than its place. It ends in an ellipsis and tells the whole of itself on hover. Among
 * names that begin alike, such as the variants of one product, the end is what tells them apart, so there the
 * middle gives way instead.
 */
export default function Name({ children: name, among = [] }: { children: string; among?: string[] }) {
    const end = ending(name, among);
    return (
        <span className="name" title={name}>
            <span>{name.slice(0, name.length - end.length)}</span>
            {end && <span>{end}</span>}
        </span>
    );
}

// Names shorter than this mostly stand whole; what others share up to here is not all that shows.
const long = 24;
const alike = 14;

/** What sets a name apart from those that begin like it, from the last word break they share. */
function ending(name: string, among: string[]) {
    const shared = Math.max(0, ...among.filter((other) => other !== name).map((other) => sharedBeginning(name, other)));
    if (name.length < long || shared < alike) return '';
    const word = name.slice(0, shared).search(/[\s\-_/.][^\s\-_/.]*$/);
    const end = name.slice(word < 0 ? shared : word);
    return end.length <= alike ? end : name.slice(-9);
}

function sharedBeginning(a: string, b: string) {
    let i = 0;
    while (i < a.length && a[i] === b[i]) i++;
    return i;
}
