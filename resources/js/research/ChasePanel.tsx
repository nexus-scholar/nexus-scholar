import { useEffect, useState } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty';
import { Field, FieldDescription, FieldError, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Separator } from '@/components/ui/separator';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Textarea } from '@/components/ui/textarea';

import type {
    ChaseCandidatePage,
    ChaseEdge,
    ChaseEdgePage,
    ChaseEndpoint,
    ChaseLeg,
    ChaseLegRef,
    ChaseSeed,
    DiscoveryProvider,
    DiscoveryScope,
    Draft,
    Problem,
    View,
} from './api';
import { isChaseTerminal, parseChaseSeeds, useChase, validateChaseOptions } from './useChase';

type Chase = ReturnType<typeof useChase>;

type Form = {
    seeds: string;
    fromYear: string;
    toYear: string;
    perLegCap: string;
    limit: string;
    pageSize: string;
};

type Props = {
    workspace: string;
    draft: Draft | null;
    reviewId: string;
    view: View;
    disabled: boolean;
};

const directionOptions = [
    { value: 'backward', label: 'Backward references' },
    { value: 'forward', label: 'Forward citations' },
];

function chaseScope(draft: Draft | null, reviewId: string): DiscoveryScope | null {
    if (draft && draft.state === 'draft' && !draft.review_id) return { kind: 'draft', id: draft.id };
    if (reviewId) return { kind: 'review', id: reviewId };
    return null;
}

function count(value: number): string {
    return value.toLocaleString();
}

function runStatusVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (status) {
        case 'succeeded':
            return 'default';
        case 'running':
        case 'partial':
            return 'secondary';
        case 'failed':
            return 'destructive';
        default:
            return 'outline';
    }
}

function legStatusVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (status) {
        case 'complete':
            return 'default';
        case 'partial':
        case 'capped':
            return 'secondary';
        case 'failed':
            return 'destructive';
        default:
            return 'outline';
    }
}

function directionShort(direction: string): string {
    if (direction === 'backward') return 'refs';
    if (direction === 'forward') return 'cites';
    return direction;
}

function seedLabel(seed: ChaseSeed): string {
    return seed.doi || seed.provider_id || '-';
}

function endpointLabel(endpoint: ChaseEndpoint): string {
    return endpoint.doi || `${endpoint.provider}:${endpoint.provider_id}`;
}

function legNotes(leg: ChaseLeg): string {
    const notes = [
        leg.skip_reason ? `skipped: ${leg.skip_reason}` : '',
        leg.failure_reason ? `failed: ${leg.failure_reason}` : '',
        leg.error?.message ?? '',
        ...(leg.warnings ?? []),
    ].filter(Boolean);
    return [...new Set(notes)].join(' · ') || '-';
}

function provenance(legs: ChaseLegRef[]): string {
    const labels: string[] = [];
    for (const leg of legs) {
        const label = `${leg.provider} · ${directionShort(leg.direction)}`;
        if (!labels.includes(label)) labels.push(label);
    }
    if (labels.length === 0) return '-';
    if (labels.length <= 4) return labels.join(', ');
    return `${labels.slice(0, 4).join(', ')} +${labels.length - 4} more`;
}

function citationSummary(provider: DiscoveryProvider): string {
    const { references, citations } = provider.capabilities;
    if (references === undefined && citations === undefined) return 'citation reads';
    const parts = [references && 'references', citations && 'citations'].filter(Boolean);
    return parts.length > 0 ? parts.join(' · ') : 'no citation reads';
}

function toggle(list: string[], value: string): string[] {
    return list.includes(value) ? list.filter((x) => x !== value) : [...list, value];
}

export default function ChasePanel({ workspace, draft, reviewId, view, disabled }: Props) {
    const scope = chaseScope(draft, reviewId);
    const chase = useChase({ workspace, scopeID: scope?.id ?? '', enabled: !!workspace && !!scope });
    const [form, setForm] = useState<Form>({
        seeds: '',
        fromYear: '',
        toYear: '',
        perLegCap: '',
        limit: '',
        pageSize: '',
    });
    const [selected, setSelected] = useState<string[]>([]);
    const [directions, setDirections] = useState<string[]>(['backward', 'forward']);
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

    useEffect(() => {
        setSelected(chase.providers.filter((p) => p.available).map((p) => p.key));
    }, [chase.providers]);

    const seeds = parseChaseSeeds(form.seeds);

    function change(patch: Partial<Form>) {
        setForm((current) => ({ ...current, ...patch }));
        setFieldErrors({});
    }

    function start() {
        if (!scope || seeds.length === 0) return;
        const errors = validateChaseOptions(form);
        if (Object.keys(errors).length > 0) {
            setFieldErrors(errors);
            return;
        }
        setFieldErrors({});
        void chase.start({
            scope,
            seeds,
            ...(selected.length ? { providers: selected } : {}),
            ...(directions.length ? { directions } : {}),
            ...(form.fromYear.trim() ? { from_year: Number(form.fromYear) } : {}),
            ...(form.toYear.trim() ? { to_year: Number(form.toYear) } : {}),
            ...(form.perLegCap.trim() ? { per_leg_cap: Number(form.perLegCap) } : {}),
            ...(form.limit.trim() ? { limit: Number(form.limit) } : {}),
            ...(form.pageSize.trim() ? { page_size: Number(form.pageSize) } : {}),
        });
    }

    return (
        <div className={view === 'chase' ? 'flex min-w-0 flex-col gap-4' : 'hidden'}>
            <Card>
                <CardHeader>
                    <CardTitle className="text-3xl" role="heading" aria-level={2}>
                        Citation chase
                    </CardTitle>
                    <CardDescription>
                        Walk references and citations from known seeds. Candidates are provisional and never change the
                        draft.
                    </CardDescription>
                </CardHeader>
                {chase.run && (
                    <CardContent className="flex flex-wrap items-center gap-2">
                        <Badge variant={runStatusVariant(chase.run.status)}>{chase.run.status}</Badge>
                        <span className="font-mono text-xs text-muted-foreground">{chase.run.id}</span>
                        <span className="text-sm text-muted-foreground">
                            {chase.run.options.seeds.length} seed(s) · started{' '}
                            {new Date(chase.run.created_at).toLocaleString()}
                        </span>
                    </CardContent>
                )}
            </Card>

            {chase.error && <ProblemAlert error={chase.error} problem={chase.problem} />}
            {chase.notice && (
                <Alert role="status">
                    <AlertDescription>{chase.notice}</AlertDescription>
                </Alert>
            )}

            {!workspace || !scope ? (
                <Card>
                    <CardContent>
                        <Empty>
                            <EmptyHeader>
                                <EmptyTitle>No citation chase scope</EmptyTitle>
                                <EmptyDescription>
                                    Open a draft or an approved review to chase its citation graph.
                                </EmptyDescription>
                            </EmptyHeader>
                        </Empty>
                    </CardContent>
                </Card>
            ) : chase.run ? (
                <RunCard chase={chase} disabled={disabled} />
            ) : (
                <SetupCard
                    providers={chase.providers}
                    form={form}
                    fieldErrors={fieldErrors}
                    selected={selected}
                    directions={directions}
                    seedCount={seeds.length}
                    busy={chase.busy}
                    disabled={disabled}
                    onChange={change}
                    onToggleProvider={(provider) => setSelected((current) => toggle(current, provider))}
                    onToggleDirection={(direction) => setDirections((current) => toggle(current, direction))}
                    onStart={start}
                />
            )}

            {workspace && scope && <HistoryCard chase={chase} disabled={disabled} />}
        </div>
    );
}

function SetupCard({
    providers,
    form,
    fieldErrors,
    selected,
    directions,
    seedCount,
    busy,
    disabled,
    onChange,
    onToggleProvider,
    onToggleDirection,
    onStart,
}: {
    providers: DiscoveryProvider[];
    form: Form;
    fieldErrors: Record<string, string>;
    selected: string[];
    directions: string[];
    seedCount: number;
    busy: string;
    disabled: boolean;
    onChange: (patch: Partial<Form>) => void;
    onToggleProvider: (provider: string) => void;
    onToggleDirection: (direction: string) => void;
    onStart: () => void;
}) {
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Chase setup
                </CardTitle>
                <CardDescription>
                    Seeds are explicit records; providers and directions decide which legs run.
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-5">
                <Field>
                    <FieldLabel htmlFor="chase-seeds">Seed DOIs</FieldLabel>
                    <Textarea
                        id="chase-seeds"
                        rows={4}
                        value={form.seeds}
                        disabled={disabled}
                        placeholder={'10.1000/example\nhttps://doi.org/10.1000/other'}
                        onChange={(e) => onChange({ seeds: e.target.value })}
                    />
                    <FieldDescription>
                        One DOI per line. DOI URLs, doi: prefixes and bare DOIs are normalized; blanks and repeats are
                        dropped.
                    </FieldDescription>
                    {fieldErrors['chase-seeds'] && <FieldError>{fieldErrors['chase-seeds']}</FieldError>}
                </Field>

                <FieldSet id="chase-providers">
                    <FieldLegend>Providers</FieldLegend>
                    {providers.length === 0 && <Skeleton className="h-16 w-full" />}
                    {providers.map((provider) => (
                        <Field key={provider.key} orientation="horizontal" className="items-start">
                            <Checkbox
                                id={`chase-provider-${provider.key}`}
                                checked={selected.includes(provider.key)}
                                disabled={!provider.available || disabled}
                                onCheckedChange={() => onToggleProvider(provider.key)}
                            />
                            <div className="flex min-w-0 flex-col gap-1">
                                <FieldLabel htmlFor={`chase-provider-${provider.key}`}>
                                    {provider.label}
                                    <Badge variant="outline">v{provider.version}</Badge>
                                </FieldLabel>
                                <FieldDescription>
                                    {provider.available
                                        ? citationSummary(provider)
                                        : provider.disabled_reason || 'Unavailable'}
                                </FieldDescription>
                            </div>
                        </Field>
                    ))}
                    {fieldErrors['chase-providers'] && <FieldError>{fieldErrors['chase-providers']}</FieldError>}
                </FieldSet>

                <FieldSet id="chase-directions">
                    <FieldLegend>Directions</FieldLegend>
                    {directionOptions.map((option) => (
                        <Field key={option.value} orientation="horizontal">
                            <Checkbox
                                id={`chase-direction-${option.value}`}
                                checked={directions.includes(option.value)}
                                disabled={disabled}
                                onCheckedChange={() => onToggleDirection(option.value)}
                            />
                            <FieldLabel htmlFor={`chase-direction-${option.value}`}>{option.label}</FieldLabel>
                        </Field>
                    ))}
                    <FieldDescription>Both directions run when none is selected.</FieldDescription>
                </FieldSet>

                <div className="grid gap-3 sm:grid-cols-2">
                    <Field>
                        <FieldLabel htmlFor="chase-from-year">From year</FieldLabel>
                        <Input
                            id="chase-from-year"
                            inputMode="numeric"
                            placeholder="Any"
                            value={form.fromYear}
                            onChange={(e) => onChange({ fromYear: e.target.value })}
                        />
                        {fieldErrors['chase-from-year'] && <FieldError>{fieldErrors['chase-from-year']}</FieldError>}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="chase-to-year">To year</FieldLabel>
                        <Input
                            id="chase-to-year"
                            inputMode="numeric"
                            placeholder="Any"
                            value={form.toYear}
                            onChange={(e) => onChange({ toYear: e.target.value })}
                        />
                        {fieldErrors['chase-to-year'] && <FieldError>{fieldErrors['chase-to-year']}</FieldError>}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="chase-per-leg-cap">Per-leg cap</FieldLabel>
                        <Input
                            id="chase-per-leg-cap"
                            inputMode="numeric"
                            placeholder="Server default"
                            value={form.perLegCap}
                            onChange={(e) => onChange({ perLegCap: e.target.value })}
                        />
                        {fieldErrors['chase-per-leg-cap'] && (
                            <FieldError>{fieldErrors['chase-per-leg-cap']}</FieldError>
                        )}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="chase-limit">Result limit</FieldLabel>
                        <Input
                            id="chase-limit"
                            inputMode="numeric"
                            placeholder="Server default"
                            value={form.limit}
                            onChange={(e) => onChange({ limit: e.target.value })}
                        />
                        {fieldErrors['chase-limit'] && <FieldError>{fieldErrors['chase-limit']}</FieldError>}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="chase-page-size">Page size</FieldLabel>
                        <Input
                            id="chase-page-size"
                            inputMode="numeric"
                            placeholder="Provider default"
                            value={form.pageSize}
                            onChange={(e) => onChange({ pageSize: e.target.value })}
                        />
                        {fieldErrors['chase-page-size'] && <FieldError>{fieldErrors['chase-page-size']}</FieldError>}
                    </Field>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <Button disabled={disabled || busy === 'start' || seedCount === 0} onClick={onStart}>
                        {busy === 'start' && <Spinner />}
                        Start chase
                    </Button>
                    {seedCount === 0 && (
                        <span className="text-sm text-muted-foreground">Add at least one DOI to start.</span>
                    )}
                </div>
            </CardContent>
        </Card>
    );
}

function RunCard({ chase, disabled }: { chase: Chase; disabled: boolean }) {
    const run = chase.run;
    if (!run) return null;
    const running = !isChaseTerminal(run.status);
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3} className="flex flex-wrap items-center gap-2">
                    Chase <Badge variant={runStatusVariant(run.status)}>{run.status}</Badge>
                    {run.aggregate_status && run.aggregate_status !== run.status && (
                        <Badge variant="outline">aggregate · {run.aggregate_status}</Badge>
                    )}
                    {running && <Spinner />}
                </CardTitle>
                <CardDescription>
                    {run.leg_count} legs · started {new Date(run.created_at).toLocaleString()}
                    {run.finished_at ? ` · finished ${new Date(run.finished_at).toLocaleTimeString()}` : ''}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <Counter label="Legs" value={run.leg_count} />
                    <Counter label="Candidates" value={run.candidate_count} />
                    <Counter label="Edges" value={run.edge_count} />
                    <Counter label="Excluded" value={run.excluded_count} />
                </div>
                {run.warnings.map((warning, i) => (
                    <Alert key={i}>
                        <AlertDescription>{warning}</AlertDescription>
                    </Alert>
                ))}
                {run.error && (
                    <Alert variant="destructive">
                        <AlertDescription>{run.error}</AlertDescription>
                    </Alert>
                )}
                {chase.pollStopped && (
                    <Alert>
                        <AlertDescription className="flex flex-wrap items-center gap-2">
                            Progress updates stopped.
                            <Button variant="outline" size="sm" onClick={chase.retry}>
                                Retry
                            </Button>
                        </AlertDescription>
                    </Alert>
                )}
                <LegsTable legs={run.legs} />
                <div className="flex flex-wrap gap-2">
                    {running && (
                        <Button
                            variant="outline"
                            size="sm"
                            disabled={disabled || chase.busy === 'cancel'}
                            onClick={() => void chase.cancel()}
                        >
                            {chase.busy === 'cancel' && <Spinner />}
                            Cancel chase
                        </Button>
                    )}
                    <Button variant="outline" size="sm" onClick={chase.reset}>
                        New chase
                    </Button>
                </div>

                <Separator />

                <CandidatesSection chase={chase} running={running} />

                <Separator />

                <EdgesSection chase={chase} running={running} />
            </CardContent>
        </Card>
    );
}

function LegsTable({ legs }: { legs: ChaseLeg[] }) {
    if (legs.length === 0) return <p className="text-sm text-muted-foreground">No legs recorded yet.</p>;
    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Seed</TableHead>
                    <TableHead>Leg</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Fetched</TableHead>
                    <TableHead>Reported</TableHead>
                    <TableHead>Cap</TableHead>
                    <TableHead>Notes</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                {legs.map((leg, i) => (
                    <TableRow key={`${leg.provider}-${leg.direction}-${seedLabel(leg.seed)}-${i}`}>
                        <TableCell className="font-mono text-xs">{seedLabel(leg.seed)}</TableCell>
                        <TableCell className="whitespace-normal">
                            <Badge variant="outline">{directionShort(leg.direction)}</Badge> {leg.provider}
                        </TableCell>
                        <TableCell>
                            <div className="flex flex-wrap gap-1">
                                <Badge variant={legStatusVariant(leg.status)}>{leg.status}</Badge>
                                {leg.bounded && <Badge variant="outline">bounded</Badge>}
                                {leg.capped && <Badge variant="outline">capped</Badge>}
                            </div>
                        </TableCell>
                        <TableCell>{count(leg.fetched)}</TableCell>
                        <TableCell>
                            {leg.reported_total === undefined ? (
                                <span className="text-muted-foreground">not reported</span>
                            ) : (
                                count(leg.reported_total)
                            )}
                        </TableCell>
                        <TableCell className="whitespace-normal">
                            {leg.cap ? count(leg.cap) : '-'}
                            {leg.cap_source && <span className="text-muted-foreground"> · {leg.cap_source}</span>}
                        </TableCell>
                        <TableCell className="max-w-96 whitespace-normal">{legNotes(leg)}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}

function CandidatesSection({ chase, running }: { chase: Chase; running: boolean }) {
    const page: ChaseCandidatePage | null = chase.candidates;
    return (
        <section className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
                <h4 className="font-semibold">Candidates</h4>
                {chase.run?.candidates_truncated && <Badge variant="outline">paged</Badge>}
            </div>
            {!page ? (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                    {running ? (
                        'Candidates load when the chase finishes.'
                    ) : (
                        <>
                            <Spinner /> Loading candidates…
                        </>
                    )}
                </p>
            ) : page.items.length === 0 ? (
                <Empty>
                    <EmptyHeader>
                        <EmptyTitle>No candidates</EmptyTitle>
                        <EmptyDescription>No record was reached from these seeds.</EmptyDescription>
                    </EmptyHeader>
                </Empty>
            ) : (
                <>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Title</TableHead>
                                <TableHead>Year</TableHead>
                                <TableHead>Venue</TableHead>
                                <TableHead>DOI</TableHead>
                                <TableHead>Provenance</TableHead>
                                <TableHead>Merged</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {page.items.map((candidate, i) => (
                                <TableRow key={`${candidate.record.provider}-${candidate.record.provider_id}-${i}`}>
                                    <TableCell className="max-w-96 whitespace-normal">
                                        {candidate.record.title || '(untitled)'}
                                    </TableCell>
                                    <TableCell>{candidate.record.year ?? '-'}</TableCell>
                                    <TableCell className="max-w-48 whitespace-normal">
                                        {candidate.record.venue || '-'}
                                    </TableCell>
                                    <TableCell className="font-mono text-xs">{candidate.record.doi || '-'}</TableCell>
                                    <TableCell className="max-w-64 whitespace-normal text-xs">
                                        {provenance(candidate.legs)}
                                    </TableCell>
                                    <TableCell>{candidate.merged ?? 0}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                    <Pager page={page} onPage={chase.pageCandidates} />
                </>
            )}
        </section>
    );
}

function EdgesSection({ chase, running }: { chase: Chase; running: boolean }) {
    const page: ChaseEdgePage | null = chase.edges;
    return (
        <section className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
                <h4 className="font-semibold">Edges</h4>
                {chase.run?.edges_truncated && <Badge variant="outline">paged</Badge>}
            </div>
            {!page ? (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                    {running ? (
                        'Edges load when the chase finishes.'
                    ) : (
                        <>
                            <Spinner /> Loading edges…
                        </>
                    )}
                </p>
            ) : page.items.length === 0 ? (
                <Empty>
                    <EmptyHeader>
                        <EmptyTitle>No edges</EmptyTitle>
                        <EmptyDescription>No citation edge was read from these seeds.</EmptyDescription>
                    </EmptyHeader>
                </Empty>
            ) : (
                <>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Direction</TableHead>
                                <TableHead>From</TableHead>
                                <TableHead>To</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {page.items.map((edge: ChaseEdge, i) => (
                                <TableRow
                                    key={`${edge.from.provider}-${edge.from.provider_id}-${edge.to.provider}-${edge.to.provider_id}-${i}`}
                                >
                                    <TableCell className="whitespace-normal">
                                        <Badge variant="outline">{directionShort(edge.leg.direction)}</Badge>{' '}
                                        <span className="text-xs text-muted-foreground">{edge.leg.provider}</span>
                                    </TableCell>
                                    <TableCell className="max-w-64 whitespace-normal font-mono text-xs">
                                        {endpointLabel(edge.from)}
                                    </TableCell>
                                    <TableCell className="max-w-64 whitespace-normal font-mono text-xs">
                                        {endpointLabel(edge.to)}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                    <Pager page={page} onPage={chase.pageEdges} />
                </>
            )}
        </section>
    );
}

function HistoryCard({ chase, disabled }: { chase: Chase; disabled: boolean }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Previous chases
                </CardTitle>
            </CardHeader>
            <CardContent>
                {chase.runs.length === 0 ? (
                    <Empty>
                        <EmptyHeader>
                            <EmptyTitle>No chases yet</EmptyTitle>
                            <EmptyDescription>Runs for this scope appear here.</EmptyDescription>
                        </EmptyHeader>
                    </Empty>
                ) : (
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Started</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Legs</TableHead>
                                <TableHead>Candidates</TableHead>
                                <TableHead>Edges</TableHead>
                                <TableHead />
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {chase.runs.map((run) => (
                                <TableRow key={run.id}>
                                    <TableCell>{new Date(run.created_at).toLocaleString()}</TableCell>
                                    <TableCell>
                                        <Badge variant={runStatusVariant(run.status)}>{run.status}</Badge>
                                    </TableCell>
                                    <TableCell>{count(run.leg_count)}</TableCell>
                                    <TableCell>{count(run.candidate_count)}</TableCell>
                                    <TableCell>{count(run.edge_count)}</TableCell>
                                    <TableCell className="text-right">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            disabled={disabled || chase.busy === 'open'}
                                            onClick={() => void chase.load(run.id)}
                                        >
                                            Open
                                        </Button>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                )}
            </CardContent>
        </Card>
    );
}

function Pager({
    page,
    onPage,
}: {
    page: { offset: number; limit: number; total: number };
    onPage: (offset: number) => void;
}) {
    return (
        <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <span>
                {page.total === 0 ? '0' : `${page.offset + 1}-${Math.min(page.offset + page.limit, page.total)}`} of{' '}
                {count(page.total)}
            </span>
            <Button
                variant="outline"
                size="sm"
                disabled={page.offset === 0}
                onClick={() => onPage(Math.max(0, page.offset - page.limit))}
            >
                Previous
            </Button>
            <Button
                variant="outline"
                size="sm"
                disabled={page.offset + page.limit >= page.total}
                onClick={() => onPage(page.offset + page.limit)}
            >
                Next
            </Button>
        </div>
    );
}

function Counter({ label, value }: { label: string; value: number }) {
    return (
        <div className="rounded-lg border border-border p-3">
            <p className="text-sm text-muted-foreground">{label}</p>
            <p className="text-2xl font-semibold">{count(value)}</p>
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
                {!!problem?.changes?.length && <span className="text-xs">Changes: {problem.changes.join(', ')}</span>}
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
