import type { ReactNode } from 'react';
import type { PeriodScope } from '@/lib/period';
import PeriodPicker from './PeriodPicker';
import PeriodPresets from './PeriodPresets';

// The one-sentence answer to "how is it going?", next to the controls that scope it. Screens outside the reporting
// period, such as settings, leave the report out.
export default function PageHeading({
    report,
    summary,
    children,
}: {
    report?: PeriodScope;
    summary: ReactNode;
    children?: ReactNode;
}) {
    return (
        <div className="page-heading">
            <p className="summary">{summary}</p>
            {(report || children) && (
                <div className="actions">
                    {report && (
                        <>
                            <PeriodPresets report={report} />
                            <PeriodPicker report={report} />
                        </>
                    )}
                    {children}
                </div>
            )}
        </div>
    );
}
