import type { ReactNode } from 'react';
import type { PeriodScope } from '@/lib/period';
import Compare from './Compare';
import PeriodPicker from './PeriodPicker';
import PeriodPresets from './PeriodPresets';

// The one-sentence answer to "how is it going?", next to the controls that scope it. Screens outside the reporting
// period, such as settings, leave the report out. A title puts the controls in a row of their own below it.
export default function PageHeading({
    report,
    title,
    summary,
    children,
}: {
    report?: PeriodScope;
    title?: string;
    summary: ReactNode;
    children?: ReactNode;
}) {
    const controls = report && (
        <>
            <PeriodPresets report={report} />
            <PeriodPicker report={report} />
            {report.comparing && <Compare comparing={report.comparing} />}
        </>
    );
    if (title) {
        return (
            <div className="page-heading">
                <div className="page-title">
                    <h2>{title}</h2>
                    <p>{summary}</p>
                </div>
                {children && <div className="actions">{children}</div>}
                {controls && <div className="actions page-controls">{controls}</div>}
            </div>
        );
    }
    return (
        <div className="page-heading">
            <p className="summary">{summary}</p>
            {(controls || children) && (
                <div className="actions">
                    {controls}
                    {children}
                </div>
            )}
        </div>
    );
}
