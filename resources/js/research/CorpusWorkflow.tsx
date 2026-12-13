import { useState } from 'react';

import type { CorpusSnapshot, View } from './api';
import CorpusPanel from './CorpusPanel';
import ScreeningPanel from './ScreeningPanel';
import { button, panel, primary } from './ui';

export default function CorpusWorkflow({
    workspace,
    reviewId,
    title,
    view,
    disabled,
    onView,
}: {
    workspace: string;
    reviewId: string;
    title: string;
    view: View;
    disabled: boolean;
    onView: (view: View) => void;
}) {
    const [snapshot, setSnapshot] = useState<CorpusSnapshot | null>(null);

    return (
        <div hidden={view !== 'corpus' && view !== 'screening'}>
            <section hidden={view !== 'corpus'} className={panel} aria-labelledby="corpus-view-title">
                <h2 id="corpus-view-title" className="font-serif text-4xl">
                    Corpus
                </h2>
                <p className="mt-1 mb-6 text-sm text-slate-600">{title}</p>
                <CorpusPanel
                    workspace={workspace}
                    reviewId={reviewId}
                    disabled={disabled}
                    active={view === 'corpus'}
                    snapshot={snapshot}
                    onSnapshot={setSnapshot}
                />
                {snapshot && (
                    <button type="button" className={`${primary} mt-5`} onClick={() => onView('screening')}>
                        Open screening
                    </button>
                )}
            </section>
            <section hidden={view !== 'screening'} className={panel} aria-labelledby="screening-view-title">
                <h2 id="screening-view-title" className="font-serif text-4xl">
                    Screening
                </h2>
                <p className="mt-1 mb-6 text-sm text-slate-600">{title}</p>
                {snapshot ? (
                    <ScreeningPanel workspace={workspace} reviewId={reviewId} disabled={disabled} />
                ) : (
                    <>
                        <p className="text-sm text-slate-600">
                            Open Corpus to check its status or accept the records you want to screen.
                        </p>
                        <button type="button" className={`${button} mt-3`} onClick={() => onView('corpus')}>
                            Open corpus
                        </button>
                    </>
                )}
            </section>
        </div>
    );
}
