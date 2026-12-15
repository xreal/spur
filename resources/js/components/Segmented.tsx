type Option<T extends string> = {
    value: T;
    label: string;
    /** What a short label stands for, such as "Last 7 days" for 7D. */
    name?: string;
    title?: string;
    disabled?: boolean;
};

/** One choice out of a few, all of them in view. Without a match, such as a custom period, none is pressed. */
export default function Segmented<T extends string>({
    label,
    options,
    value,
    onChange,
}: {
    label: string;
    options: readonly Option<T>[];
    value?: T;
    onChange: (value: T) => void;
}) {
    return (
        <div className="segmented" role="group" aria-label={label}>
            {options.map((option) => (
                <button
                    key={option.value}
                    type="button"
                    aria-label={option.name}
                    aria-pressed={option.value === value}
                    title={option.title}
                    disabled={option.disabled}
                    onClick={() => onChange(option.value)}
                >
                    {option.label}
                </button>
            ))}
        </div>
    );
}
