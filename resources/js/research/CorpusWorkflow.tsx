import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

import type { CorpusSnapshot, View } from './api';
import CorpusPanel from './CorpusPanel';
import ScreeningPanel from './ScreeningPanel';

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
            <Card className={view === 'corpus' ? undefined : 'hidden'} aria-labelledby="corpus-view-title">
                <CardHeader>
                    <CardTitle
                        id="corpus-view-title"
                        role="heading"
                        aria-level={2}
                        className="font-serif text-4xl"
                    >
                        Corpus
                    </CardTitle>
                    <CardDescription>{title}</CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col gap-4">
                    <CorpusPanel
                        workspace={workspace}
                        reviewId={reviewId}
                        disabled={disabled}
                        active={view === 'corpus'}
                        snapshot={snapshot}
                        onSnapshot={setSnapshot}
                    />
                    {snapshot && (
                        <div>
                            <Button onClick={() => onView('screening')}>Open screening</Button>
                        </div>
                    )}
                </CardContent>
            </Card>
            <Card className={view === 'screening' ? undefined : 'hidden'} aria-labelledby="screening-view-title">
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
                    {snapshot ? (
                        <ScreeningPanel workspace={workspace} reviewId={reviewId} disabled={disabled} />
                    ) : (
                        <div className="flex flex-col items-start gap-3">
                            <p className="text-sm text-muted-foreground">
                                Open Corpus to check its status or accept the records you want to screen.
                            </p>
                            <Button variant="outline" onClick={() => onView('corpus')}>
                                Open corpus
                            </Button>
                        </div>
                    )}
                </CardContent>
            </Card>
        </div>
    );
}
