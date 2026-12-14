// Colour follows a series' position in the caller's fixed order, never its rank in the current period.
export const swatch = (index: number) => 'var(--ts-chart-' + (index + 1) + ')';
