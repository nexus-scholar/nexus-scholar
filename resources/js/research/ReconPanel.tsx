import { useEffect, useState } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty';
import { Field, FieldDescription, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { Textarea } from '@/components/ui/textarea';

import type {
    DiscoveryRun,
    Draft,
    Problem,
    ReconBinding,
    ReconBindingInput,
    ReconPayload,
    ReconPoolGate,
    ReconScope,
    ReconSession,
    ReconTopic,
    View,
} from './api';
import { useRecon } from './useRecon';

type Props = {
    workspace: string;
    draft: Draft;
    view: View;
    disabled: boolean;
};

const TERM_LIMIT = 12;
const ANCHOR_LIMIT = 6;
const TOPIC_THRESHOLD = 0.5;

type BindChoice = { kind: 'direction'; label: string } | { kind: 'own' } | { kind: 'skip' } | null;

function count(value: number): string {
    return value.toLocaleString();
}

function shortDigest(value?: string): string {
    if (!value) return '';
    return value.replace(/^sha256:/, '').slice(0, 12);
}

function percent(value: number): string {
    return `${(value * 100).toFixed(1)}%`;
}

function scopeText(scope: ReconScope): string {
    const years =
        scope.year_min !== undefined || scope.year_max !== undefined
            ? `${scope.year_min ?? '…'}-${scope.year_max ?? '…'}`
            : 'all years';
    const languages = scope.languages.length > 0 ? scope.languages.join(', ') : 'no language filter';
    return [scope.topic || 'No topic text', years, languages].join(' · ');
}

function anchors(dois: string[]): string {
    if (dois.length === 0) return 'No anchors';
    const shown = dois.slice(0, ANCHOR_LIMIT).join(', ');
    return dois.length > ANCHOR_LIMIT ? `${shown} +${dois.length - ANCHOR_LIMIT} more` : shown;
}

function anchoredDocuments(payload: ReconPayload): number {
    const dois = new Set<string>();
    for (const term of payload.micro_taxonomy) {
        for (const doi of term.anchor_dois) dois.add(doi);
    }
    return dois.size;
}

function topicPurity(topics: ReconTopic[]): { label: string; share?: number; count: number } {
    if (topics.length === 0) return { label: 'indeterminate', count: 0 };
    const ordered = [...topics].sort((a, b) => b.n - a.n);
    const total = ordered.reduce((sum, topic) => sum + topic.n, 0);
    if (total <= 0) return { label: 'indeterminate', count: ordered.length };
    const share = ordered.slice(0, 3).reduce((sum, topic) => sum + topic.n, 0) / total;
    return { label: share >= TOPIC_THRESHOLD ? 'coherent' : 'fragmented', share, count: ordered.length };
}

export default function ReconPanel({ workspace, draft, view, disabled }: Props) {
    const recon = useRecon({ workspace, draftID: draft.id, enabled: view === 'recon' });
    const [runID, setRunID] = useState('');
    const session = recon.session;
    const sessionID = session?.id ?? '';
    const loadBinding = recon.loadBinding;
    useEffect(() => {
        if (sessionID) void loadBinding(sessionID);
    }, [sessionID, loadBinding]);
    const completed = recon.runs === null ? null : recon.runs.filter((run) => run.status === 'succeeded');
    const runOptions = (completed ?? []).map((run) => ({
        value: run.id,
        label: `${new Date(run.created_at).toLocaleString()} · ${count(run.record_count)} records`,
    }));

    return (
        <div className={view === 'recon' ? 'flex min-w-0 flex-col gap-4' : 'hidden'}>
            <Card>
                <CardHeader>
                    <CardTitle className="text-3xl" role="heading" aria-level={2}>
                        Recon
                    </CardTitle>
                    <CardDescription>
                        Freeze one completed discovery run into a read-only pool and distill its evidence. Recon never
                        changes the draft.
                    </CardDescription>
                </CardHeader>
            </Card>

            {recon.error && <ProblemAlert error={recon.error} problem={recon.problem} />}

            {session ? (
                <>
                    <OriginCard
                        session={session}
                        busy={recon.busy}
                        disabled={disabled}
                        onReload={() => void recon.load(session.id)}
                    />
                    <DistillCard
                        session={session}
                        busy={recon.busy}
                        disabled={disabled}
                        onDistill={() => void recon.distill(session.id)}
                    />
                    {session.payload && (
                        <BindCard
                            session={session}
                            draft={draft}
                            binding={recon.binding}
                            busy={recon.busy}
                            disabled={disabled}
                            onBind={(input) => void recon.bind(session.id, input)}
                            onReloadBinding={() => void recon.loadBinding(session.id)}
                        />
                    )}
                </>
            ) : (
                <FreezeCard
                    draft={draft}
                    runs={completed}
                    runOptions={runOptions}
                    runID={runID}
                    onRun={setRunID}
                    onFreeze={() => void recon.freeze(draft.id, draft.revision, runID)}
                    busy={recon.busy}
                    disabled={disabled}
                />
            )}
        </div>
    );
}

function FreezeCard({
    draft,
    runs,
    runOptions,
    runID,
    onRun,
    onFreeze,
    busy,
    disabled,
}: {
    draft: Draft;
    runs: DiscoveryRun[] | null;
    runOptions: { value: string; label: string }[];
    runID: string;
    onRun: (id: string) => void;
    onFreeze: () => void;
    busy: string;
    disabled: boolean;
}) {
    const selected = runs?.find((run) => run.id === runID);
    const blocked = !selected || selected.records_truncated || selected.record_count === 0;
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Freeze origin
                </CardTitle>
                <CardDescription>
                    Draft revision {draft.revision} · the pool is a read-only copy of one completed discovery run.
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
                {runs === null ? (
                    <Skeleton className="h-16 w-full" />
                ) : runs.length === 0 ? (
                    <Empty>
                        <EmptyHeader>
                            <EmptyTitle>No completed discovery run to freeze</EmptyTitle>
                            <EmptyDescription>
                                Run a search against this draft in Find, then return here to freeze its pool.
                            </EmptyDescription>
                        </EmptyHeader>
                    </Empty>
                ) : (
                    <>
                        <Field>
                            <FieldLabel htmlFor="recon-run">Completed discovery run</FieldLabel>
                            <Select
                                value={runID}
                                items={runOptions}
                                onValueChange={(value) => onRun(value ?? '')}
                                disabled={disabled || !!busy}
                            >
                                <SelectTrigger id="recon-run" className="w-full">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    {runOptions.map((option) => (
                                        <SelectItem key={option.value} value={option.value}>
                                            {option.label}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                            <FieldDescription>
                                Only runs planned against this draft revision can be frozen.
                            </FieldDescription>
                        </Field>
                        {selected?.records_truncated && (
                            <Alert>
                                <AlertDescription>
                                    This run has more records than can be frozen and verified.
                                </AlertDescription>
                            </Alert>
                        )}
                        {selected && selected.record_count === 0 && (
                            <Alert>
                                <AlertDescription>An empty run cannot become the current origin.</AlertDescription>
                            </Alert>
                        )}
                        <div>
                            <Button disabled={disabled || !!busy || blocked} onClick={onFreeze}>
                                {busy === 'freeze' && <Spinner />}
                                Freeze origin
                            </Button>
                        </div>
                    </>
                )}
            </CardContent>
        </Card>
    );
}

function OriginCard({
    session,
    busy,
    disabled,
    onReload,
}: {
    session: ReconSession;
    busy: string;
    disabled: boolean;
    onReload: () => void;
}) {
    const gate: ReconPoolGate = session.pool.gate;
    const purity = session.payload ? topicPurity(session.payload.topics) : null;
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3} className="flex flex-wrap items-center gap-2">
                    Frozen origin
                    <Badge variant="outline">{session.status}</Badge>
                    {session.replayed && <Badge variant="secondary">replayed</Badge>}
                </CardTitle>
                <CardDescription className="flex flex-wrap items-center gap-x-2">
                    <span className="font-mono">{session.id}</span>
                    <span>· draft revision {session.draft_revision}</span>
                    <span>· frozen {new Date(session.created_at).toLocaleString()}</span>
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
                <div className="grid gap-3 sm:grid-cols-2">
                    <Stat label="Pool fingerprint" value={shortDigest(session.pool.fingerprint)} mono />
                    <Stat label="Records" value={count(session.pool.record_count)} />
                </div>
                <p className="min-w-0 text-sm break-words text-muted-foreground">
                    Scope: {scopeText(session.pool.scope)}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                    <Badge variant={gate.sufficient ? 'secondary' : 'destructive'}>thin-pool gate · {gate.label}</Badge>
                    <span className="text-sm text-muted-foreground">
                        {count(gate.n_docs)} records · floor {gate.threshold}
                    </span>
                    {purity ? (
                        <Badge
                            variant={
                                purity.label === 'coherent'
                                    ? 'secondary'
                                    : purity.label === 'fragmented'
                                      ? 'destructive'
                                      : 'outline'
                            }
                        >
                            topic purity · {purity.label}
                            {purity.share !== undefined ? ` · top-3 ${percent(purity.share)}` : ''}
                        </Badge>
                    ) : (
                        <Badge variant="outline">topic purity · distill to assess</Badge>
                    )}
                </div>
                {!gate.sufficient && (
                    <Alert>
                        <AlertTitle>Thin pool</AlertTitle>
                        <AlertDescription>
                            {count(gate.n_docs)} records is below the floor of {gate.threshold}; taxonomy terms tend to
                            fragment into noise.
                        </AlertDescription>
                    </Alert>
                )}
                {purity?.label === 'fragmented' && (
                    <Alert variant="destructive">
                        <AlertTitle>Fragmented topics</AlertTitle>
                        <AlertDescription>
                            The three largest topics cover {percent(purity.share ?? 0)} of anchored topic DOIs, below
                            the {percent(TOPIC_THRESHOLD)} threshold.
                        </AlertDescription>
                    </Alert>
                )}
                <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs text-muted-foreground">{session.pool.id}</span>
                    <Button variant="outline" size="sm" disabled={disabled || !!busy} onClick={onReload}>
                        {busy === 'load' && <Spinner />}
                        Reload
                    </Button>
                </div>
            </CardContent>
        </Card>
    );
}

function DistillCard({
    session,
    busy,
    disabled,
    onDistill,
}: {
    session: ReconSession;
    busy: string;
    disabled: boolean;
    onDistill: () => void;
}) {
    const payload = session.payload;
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Distillation
                </CardTitle>
                <CardDescription>
                    {payload
                        ? `${session.distiller_version ?? payload.version} · ${
                              session.distilled_at ? new Date(session.distilled_at).toLocaleString() : 'distilled'
                          } · payload ${shortDigest(session.payload_digest)}`
                        : 'Extract term evidence, school groups, topic metadata and lexicon counts from the frozen pool.'}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                {payload ? (
                    <PayloadView payload={payload} />
                ) : (
                    <div>
                        <Button disabled={disabled || !!busy} onClick={onDistill}>
                            {busy === 'distill' && <Spinner />}
                            Distill origin
                        </Button>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

function BindCard({
    session,
    draft,
    binding,
    busy,
    disabled,
    onBind,
    onReloadBinding,
}: {
    session: ReconSession;
    draft: Draft;
    binding: ReconBinding | null;
    busy: string;
    disabled: boolean;
    onBind: (input: ReconBindingInput) => void;
    onReloadBinding: () => void;
}) {
    const [choice, setChoice] = useState<BindChoice>(null);
    const [own, setOwn] = useState('');
    const [acceptThin, setAcceptThin] = useState(false);
    const directions = session.directions;
    const gate = session.pool.gate;
    const thin = !gate.sufficient;
    const selected = choice?.kind === 'direction' ? directions.find((d) => d.label === choice.label) : undefined;
    const ready =
        choice?.kind === 'skip' ||
        (choice?.kind === 'own' && own.trim() !== '') ||
        (choice?.kind === 'direction' && !!selected);
    const needsAck = thin && choice !== null && choice.kind !== 'skip';
    const canBind = ready && (!needsAck || acceptThin);
    const locked = disabled || !!busy;

    function submit() {
        if (!canBind) return;
        if (choice?.kind === 'skip') {
            onBind({ skip: true, base_updated_at: draft.digest });
        } else if (choice?.kind === 'own') {
            onBind({ own: own.trim(), accept_thin_pool: acceptThin, base_updated_at: draft.digest });
        } else if (choice?.kind === 'direction') {
            onBind({ direction: choice.label, accept_thin_pool: acceptThin, base_updated_at: draft.digest });
        }
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Bind direction
                </CardTitle>
                <CardDescription>
                    Choose what this frozen pool grounds. The server re-derives anchors and term evidence from the
                    pool; your choice never edits the draft.
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                {binding && (
                    <BindingSummary binding={binding} busy={busy} disabled={disabled} onReload={onReloadBinding} />
                )}

                {directions.length === 0 ? (
                    <p className="text-sm text-muted-foreground">
                        No grounded direction was derived from this pool. Write your own direction or record an
                        explicit skip.
                    </p>
                ) : (
                    <FieldSet>
                        <FieldLegend variant="label">Grounded directions</FieldLegend>
                        {directions.map((direction) => {
                            const id = `recon-direction-${direction.label}`;
                            return (
                                <Field key={direction.label} orientation="horizontal" className="items-start">
                                    <input
                                        id={id}
                                        type="radio"
                                        name="recon-binding-choice"
                                        className="mt-0.5 size-4 shrink-0 accent-primary focus:outline-2"
                                        checked={choice?.kind === 'direction' && choice.label === direction.label}
                                        disabled={locked}
                                        onChange={() => setChoice({ kind: 'direction', label: direction.label })}
                                    />
                                    <div className="flex min-w-0 flex-col gap-1">
                                        <FieldLabel htmlFor={id}>{direction.label}</FieldLabel>
                                        <FieldDescription>
                                            {direction.concept} · observed in {count(direction.observed_in)} papers
                                        </FieldDescription>
                                        <p className="min-w-0 font-mono text-xs break-words text-muted-foreground">
                                            {anchors(direction.anchor_dois)}
                                        </p>
                                        {direction.detail && (
                                            <p className="min-w-0 text-sm break-words text-muted-foreground">
                                                {direction.detail}
                                            </p>
                                        )}
                                    </div>
                                </Field>
                            );
                        })}
                    </FieldSet>
                )}

                <FieldSet>
                    <FieldLegend variant="label">Alternative</FieldLegend>
                    <Field orientation="horizontal" className="items-start">
                        <input
                            id="recon-binding-own"
                            type="radio"
                            name="recon-binding-choice"
                            className="mt-0.5 size-4 shrink-0 accent-primary focus:outline-2"
                            checked={choice?.kind === 'own'}
                            disabled={locked}
                            onChange={() => setChoice({ kind: 'own' })}
                        />
                        <div className="flex min-w-0 flex-col gap-1">
                            <FieldLabel htmlFor="recon-binding-own">Own direction</FieldLabel>
                            <FieldDescription>
                                A term of your own, still grounded against this frozen pool.
                            </FieldDescription>
                        </div>
                    </Field>
                    {choice?.kind === 'own' && (
                        <Field>
                            <FieldLabel htmlFor="recon-binding-own-text">Your direction</FieldLabel>
                            <Textarea
                                id="recon-binding-own-text"
                                rows={2}
                                value={own}
                                disabled={locked}
                                onChange={(e) => setOwn(e.target.value)}
                                placeholder="e.g. weed mapping"
                            />
                        </Field>
                    )}
                    <Field
                        orientation="horizontal"
                        className="items-start rounded-lg border border-dashed border-border bg-muted/30 p-3"
                    >
                        <input
                            id="recon-binding-skip"
                            type="radio"
                            name="recon-binding-choice"
                            className="mt-0.5 size-4 shrink-0 accent-primary focus:outline-2"
                            checked={choice?.kind === 'skip'}
                            disabled={locked}
                            onChange={() => setChoice({ kind: 'skip' })}
                        />
                        <div className="flex min-w-0 flex-col gap-1">
                            <FieldLabel htmlFor="recon-binding-skip" className="flex-wrap">
                                Skip - no grounded direction
                                <Badge variant="outline">ungrounded</Badge>
                            </FieldLabel>
                            <FieldDescription>
                                An explicit decision to continue without a grounded direction, not an error. It is
                                recorded as your choice.
                            </FieldDescription>
                        </div>
                    </Field>
                </FieldSet>

                {thin && choice !== null && choice.kind !== 'skip' && (
                    <Field
                        orientation="horizontal"
                        className="items-start rounded-lg border border-destructive/30 bg-destructive/5 p-3"
                    >
                        <Checkbox
                            id="recon-accept-thin"
                            checked={acceptThin}
                            disabled={locked}
                            onCheckedChange={setAcceptThin}
                        />
                        <div className="flex min-w-0 flex-col gap-1">
                            <FieldLabel htmlFor="recon-accept-thin">I accept a thin pool</FieldLabel>
                            <FieldDescription>
                                {count(gate.n_docs)} records is below the floor of {gate.threshold}; a direction from
                                this pool may be a fragment. A skip does not need this acknowledgement.
                            </FieldDescription>
                        </div>
                    </Field>
                )}

                <div className="flex flex-wrap items-center gap-2">
                    <Button disabled={locked || !canBind} onClick={submit}>
                        {busy === 'bind' && <Spinner />}
                        {choice?.kind === 'skip' ? 'Record skip' : 'Bind choice'}
                    </Button>
                    {choice === null && (
                        <span className="text-sm text-muted-foreground">
                            Select a direction, write your own, or skip.
                        </span>
                    )}
                </div>
            </CardContent>
        </Card>
    );
}

function BindingSummary({
    binding,
    busy,
    disabled,
    onReload,
}: {
    binding: ReconBinding;
    busy: string;
    disabled: boolean;
    onReload: () => void;
}) {
    const direction = binding.direction;
    const label =
        binding.choice === 'none'
            ? 'Skip - no grounded direction'
            : binding.choice === 'researcher'
              ? `Own direction · ${direction.label}`
              : direction.label;
    return (
        <section className="flex flex-col gap-3 rounded-lg border border-border p-3">
            <div className="flex flex-wrap items-center gap-2">
                <h4 className="font-semibold">Current binding</h4>
                <Badge variant="secondary">{binding.status}</Badge>
                <Badge variant="outline">{label}</Badge>
                {binding.accept_thin_pool && <Badge variant="outline">thin pool accepted</Badge>}
                {binding.stale && <Badge variant="destructive">stale{binding.stale_code ? ` · ${binding.stale_code}` : ''}</Badge>}
            </div>
            {binding.choice === 'none' ? (
                <p className="text-sm text-muted-foreground">
                    Continue without a grounded direction. This is an explicit ungrounded decision.
                </p>
            ) : (
                <>
                    <p className="flex flex-wrap items-center gap-2 text-sm">
                        <Badge variant={direction.grounded ? 'secondary' : 'destructive'}>
                            {direction.grounded ? 'grounded' : 'ungrounded'}
                        </Badge>
                        <span>observed in {count(direction.observed_in)} papers</span>
                        <span className="text-muted-foreground">source {direction.source}</span>
                    </p>
                    <p className="min-w-0 font-mono text-xs break-words text-muted-foreground">
                        {anchors(direction.anchor_dois)}
                    </p>
                </>
            )}
            <p className="min-w-0 text-xs break-all text-muted-foreground">
                {binding.id} · bound {new Date(binding.created_at).toLocaleString()} · pool{' '}
                {shortDigest(binding.pool_fingerprint)}
            </p>
            {binding.stale && (
                <Alert variant="destructive">
                    <AlertTitle>Stale binding{binding.stale_code ? ` · ${binding.stale_code}` : ''}</AlertTitle>
                    <AlertDescription className="min-w-0 break-words">
                        {binding.stale_reason || 'The bound direction no longer matches the current draft and pool.'}{' '}
                        Reload the binding after reconciling the draft, then choose again.
                    </AlertDescription>
                </Alert>
            )}
            <div>
                <Button variant="outline" size="sm" disabled={disabled || !!busy} onClick={onReload}>
                    {busy === 'binding' && <Spinner />}
                    Reload binding
                </Button>
            </div>
        </section>
    );
}

function PayloadView({ payload }: { payload: ReconPayload }) {
    const documents = anchoredDocuments(payload);
    const terms = payload.micro_taxonomy.slice(0, TERM_LIMIT);
    return (
        <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary">{payload.version}</Badge>
                <Badge variant="outline">{payload.lexicon_version}</Badge>
                {payload.qei !== undefined && (
                    <Badge variant="outline">lexical dispersion (QEI) · {payload.qei.toFixed(4)}</Badge>
                )}
            </div>
            {payload.qei !== undefined && (
                <p className="text-sm text-muted-foreground">
                    QEI measures lexical dispersion only. Topic concentration is reported by the topic-purity gate.
                </p>
            )}
            <div className="grid gap-3 sm:grid-cols-3">
                <Stat label="Micro terms" value={count(payload.micro_taxonomy.length)} />
                <Stat label="Schools" value={count(payload.schools.length)} />
                <Stat label="Topics" value={count(payload.topics.length)} />
            </div>

            <Separator />

            <section className="flex flex-col gap-2">
                <h4 className="font-semibold">Schools</h4>
                {payload.schools.length === 0 ? (
                    <p className="text-sm text-muted-foreground">No lexicon school matched this pool.</p>
                ) : (
                    <ul className="flex flex-col gap-1">
                        {payload.schools.map((school) => (
                            <li key={school.label} className="flex min-w-0 flex-wrap items-baseline gap-2 text-sm">
                                <Badge variant="secondary">{school.label}</Badge>
                                <span>{count(school.n)} papers</span>
                                <span className="min-w-0 font-mono text-xs break-words text-muted-foreground">
                                    {anchors(school.anchor_dois)}
                                </span>
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section className="flex flex-col gap-2">
                <h4 className="font-semibold">Topics</h4>
                {payload.topics.length === 0 ? (
                    <p className="text-sm text-muted-foreground">No topic metadata in this pool.</p>
                ) : (
                    <ul className="flex flex-col gap-1">
                        {payload.topics.map((topic) => (
                            <li key={topic.label} className="flex min-w-0 flex-wrap items-baseline gap-2 text-sm">
                                <Badge variant="secondary">{topic.label}</Badge>
                                <span>{count(topic.n)} papers</span>
                                {topic.score !== null && topic.score !== undefined && (
                                    <span className="text-muted-foreground">mean score {topic.score.toFixed(4)}</span>
                                )}
                                <span className="min-w-0 font-mono text-xs break-words text-muted-foreground">
                                    {anchors(topic.anchor_dois)}
                                </span>
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section className="flex flex-col gap-2">
                <h4 className="font-semibold">Metrics</h4>
                <BadgeList values={payload.metrics} empty="No metric term matched." />
            </section>

            <section className="flex flex-col gap-2">
                <h4 className="font-semibold">Datasets</h4>
                <BadgeList values={payload.datasets} empty="No dataset name matched." />
            </section>

            <Separator />

            <section className="flex flex-col gap-2">
                <h4 className="font-semibold">Term evidence</h4>
                <p className="text-sm text-muted-foreground">
                    Counts are distinct DOI-bearing papers, never provider hits.
                </p>
                <ul className="flex flex-col gap-2">
                    {terms.map((term) => (
                        <li key={term.term} className="min-w-0 rounded-lg border border-border p-3">
                            <p className="flex flex-wrap items-center gap-2">
                                <span className="font-medium">{term.term}</span>
                                <Badge variant="secondary">
                                    observed in {count(term.freq)} of {count(documents)} DOI-bearing papers
                                </Badge>
                            </p>
                            <p className="mt-1 min-w-0 font-mono text-xs break-words text-muted-foreground">
                                {anchors(term.anchor_dois)}
                            </p>
                        </li>
                    ))}
                </ul>
                {payload.micro_taxonomy.length === 0 && (
                    <p className="text-sm text-muted-foreground">No term evidence in this pool.</p>
                )}
                {payload.micro_taxonomy.length > terms.length && (
                    <p className="text-sm text-muted-foreground">
                        Showing the {terms.length} most frequent of {count(payload.micro_taxonomy.length)} terms.
                    </p>
                )}
            </section>
        </div>
    );
}

function BadgeList({ values, empty }: { values: Record<string, number>; empty: string }) {
    const entries = Object.entries(values).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
    if (entries.length === 0) return <p className="text-sm text-muted-foreground">{empty}</p>;
    return (
        <div className="flex flex-wrap gap-2">
            {entries.map(([label, n]) => (
                <Badge key={label} variant="outline">
                    {label} · {count(n)}
                </Badge>
            ))}
        </div>
    );
}

function Stat({ label, value, mono = false }: { label: string; value: string; mono?: boolean }) {
    return (
        <div className="rounded-lg border border-border p-3">
            <p className="text-sm text-muted-foreground">{label}</p>
            <p className={mono ? 'font-mono text-sm break-all' : 'text-2xl font-semibold'}>{value}</p>
        </div>
    );
}

function ProblemAlert({ error, problem }: { error: string; problem: Problem | null }) {
    const details = problem?.details ? Object.entries(problem.details) : [];
    return (
        <Alert variant="destructive">
            <AlertTitle>{problem?.code ?? 'Request failed'}</AlertTitle>
            <AlertDescription className="flex min-w-0 flex-col gap-1">
                <span className="min-w-0 break-words">{problem?.message ?? error}</span>
                {problem?.field && <span className="text-xs">Field: {problem.field}</span>}
                {problem?.reason_code && <span className="text-xs">Reason: {problem.reason_code}</span>}
                {!!problem?.changes?.length && (
                    <span className="text-xs">Changes: {problem.changes.join(', ')}</span>
                )}
                {details.map(([key, value]) => (
                    <span key={key} className="min-w-0 text-xs break-words">
                        {key}: {detailValue(value)}
                    </span>
                ))}
            </AlertDescription>
        </Alert>
    );
}

function detailValue(value: unknown): string {
    if (Array.isArray(value)) return value.map(String).join(', ');
    if (value !== null && typeof value === 'object') return JSON.stringify(value);
    return String(value);
}
