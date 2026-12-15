import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

import type { CorpusSnapshot, View } from './api';
import CorpusPanel from './CorpusPanel';
import ScreeningPanel from './screening/ScreeningPanel';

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
            <div className={view === 'corpus' ? undefined : 'hidden'}>
                <CorpusPanel
                    workspace={workspace}
                    reviewId={reviewId}
                    title={title}
                    disabled={disabled}
                    active={view === 'corpus'}
                    snapshot={snapshot}
                    onSnapshot={setSnapshot}
                    onOpenScreening={() => onView('screening')}
                />
            </div>
            <div className={view === 'screening' ? undefined : 'hidden'}>
                {snapshot ? (
                    <ScreeningPanel
                        workspace={workspace}
                        reviewId={reviewId}
                        title={title}
                        active={view === 'screening'}
                        disabled={disabled}
                    />
                ) : (
                    <Card aria-labelledby="screening-view-title">
                        <CardHeader>
                            <CardTitle
                                id="screening-view-title"
                                role="heading"
                                aria-level={2}
                                className="font-serif text-4xl"
                            >
                                Screening
                            </CardTitle>
                            <CardDescription>{title}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="flex flex-col items-start gap-3">
                                <p className="text-sm text-muted-foreground">
                                    Open Corpus to check its status or accept the records you want to screen.
                                </p>
                                <Button variant="outline" onClick={() => onView('corpus')}>
                                    Open corpus
                                </Button>
                            </div>
                        </CardContent>
                    </Card>
                )}
            </div>
        </div>
    );
}
