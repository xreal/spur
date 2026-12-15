import Field from './Field';

const named = (days: number) => (days === 0 ? 'Until revoked' : days === 365 ? 'For a year' : `For ${days} days`);

/** How long a share link or an API key may live; 0 keeps it until someone revokes it. */
export default function LifetimeField({
    lifetimes,
    defaultDays,
    error,
}: {
    lifetimes: number[];
    defaultDays: number;
    error?: string;
}) {
    return (
        <Field label="Expires" error={error}>
            <select name="days" defaultValue={defaultDays}>
                {lifetimes.map((days) => (
                    <option key={days} value={days}>
                        {named(days)}
                    </option>
                ))}
            </select>
        </Field>
    );
}
