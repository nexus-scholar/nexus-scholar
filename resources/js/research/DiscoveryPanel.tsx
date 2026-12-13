import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty';
import {
    Field,
    FieldDescription,
    FieldError,
    FieldGroup,
    FieldLabel,
    FieldLegend,
    FieldSet,
} from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import {
    Select,
    SelectContent,
    SelectGroup,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Textarea } from '@/components/ui/textarea';

import type { DiscoveryConcept, DiscoveryProvider, DiscoveryQuery, View } from './api';
import { isTerminal, uniqueRecordCount, useDiscovery } from './useDiscovery';

type Discovery = ReturnType<typeof useDiscovery>;

type Props = {
    workspace: string;
    reviewId: string;
    title: string;
    fingerprint?: string;
    view: View;
    disabled: boolean;
    onView: (view: View) => void;
};

const operators = { OR: 'OR', AND: 'AND' } as const;

function statusVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (status) {
        case 'succeeded':
            return 'default';
        case 'running':
            return 'secondary';
        case 'failed':
            return 'destructive';
        default:
            return 'outline';
    }
}

function count(value: number): string {
    return value.toLocaleString();
}

function shortDigest(value?: string): string {
    if (!value) return '';
    return value.replace(/^sha256:/, '').slice(0, 12);
}

function capabilitySummary(provider: DiscoveryProvider): string {
    const c = provider.capabilities;
    const parts = [
        c.year_range && 'year filter',
        c.language_filter && 'language filter',
        c.open_access_filter && 'open access',
        c.resolve_by_doi && 'DOI lookup',
    ].filter(Boolean);
    return parts.length > 0 ? parts.join(' · ') : 'basic search';
}

export default function DiscoveryPanel({ workspace, reviewId, title, fingerprint, view, disabled, onView }: Props) {
    const d = useDiscovery({ workspace, reviewId, enabled: !!workspace && !!reviewId });

    return (
        <div className={view === 'discovery' ? 'flex min-w-0 flex-col gap-4' : 'hidden'}>
            <Card>
                <CardHeader>
                    <CardTitle className="text-3xl" role="heading" aria-level={2}>
                        Find studies
                    </CardTitle>
                    <CardDescription>
                        {title}
                        {fingerprint ? ` · protocol ${shortDigest(fingerprint)}` : ''} · results are provisional
                        until the corpus accepts them.
                    </CardDescription>
                </CardHeader>
                {d.run && (
                    <CardContent className="flex flex-wrap items-center gap-2">
                        <Badge variant={statusVariant(d.run.status)}>{d.run.status}</Badge>
                        <span className="font-mono text-xs text-muted-foreground">{d.run.id}</span>
                        <span className="text-sm text-muted-foreground">
                            {d.run.purpose} · started {new Date(d.run.created_at).toLocaleString()}
                        </span>
                    </CardContent>
                )}
            </Card>

            {d.error && (
                <Alert variant="destructive">
                    <AlertTitle>Request failed</AlertTitle>
                    <AlertDescription>{d.error}</AlertDescription>
                </Alert>
            )}
            {d.notice && (
                <Alert role="status">
                    <AlertDescription>{d.notice}</AlertDescription>
                </Alert>
            )}

            {d.run ? (
                <RunCard d={d} disabled={disabled} onView={onView} />
            ) : (
                <SetupCard d={d} disabled={disabled} />
            )}

            <HistoryCard d={d} disabled={disabled} />
        </div>
    );
}

function SetupCard({ d, disabled }: { d: Discovery; disabled: boolean }) {
    const query = d.editedQuery;
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Search setup
                </CardTitle>
                <CardDescription>Choose providers, review the query and preview the plan before running.</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-5">
                <FieldSet id="discovery-providers">
                    <FieldLegend className="flex flex-wrap items-center gap-2">
                        Providers
                        {!d.live && <Badge variant="outline">live access off</Badge>}
                    </FieldLegend>
                    {d.providers.length === 0 && <Skeleton className="h-16 w-full" />}
                    {d.providers.map((provider) => (
                        <Field key={provider.key} orientation="horizontal" className="items-start">
                            <Checkbox
                                id={`provider-${provider.key}`}
                                checked={d.selected.includes(provider.key)}
                                disabled={!provider.available || disabled}
                                onCheckedChange={() => d.toggleProvider(provider.key)}
                            />
                            <div className="flex min-w-0 flex-col gap-1">
                                <FieldLabel htmlFor={`provider-${provider.key}`}>
                                    {provider.label}
                                    <Badge variant="outline">v{provider.version}</Badge>
                                </FieldLabel>
                                <FieldDescription>
                                    {provider.available
                                        ? capabilitySummary(provider)
                                        : provider.disabled_reason || 'Unavailable'}
                                </FieldDescription>
                            </div>
                        </Field>
                    ))}
                    {d.fieldErrors['discovery-providers'] && (
                        <FieldError>{d.fieldErrors['discovery-providers']}</FieldError>
                    )}
                </FieldSet>

                <Separator />

                <div className="flex flex-col gap-3">
                    <div className="flex flex-wrap items-center gap-2">
                        <h4 className="font-semibold">Query</h4>
                        {!query && <Badge variant="outline">From approved protocol</Badge>}
                        {query ? (
                            <Button type="button" variant="outline" size="sm" onClick={() => d.editQuery(null)}>
                                Use protocol query
                            </Button>
                        ) : (
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => d.editQuery(d.plan?.plan.query ?? { concepts: [] })}
                            >
                                Edit query
                            </Button>
                        )}
                    </div>
                    {query ? (
                        <QueryEditor query={query} errors={d.fieldErrors} onChange={d.editQuery} />
                    ) : d.plan ? (
                        <QuerySummary query={d.plan.plan.query} />
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            The approved protocol&apos;s structured search plan will be used. Preview the plan to see
                            the exact query.
                        </p>
                    )}
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                    <Field>
                        <FieldLabel htmlFor="discovery-limit">Result limit</FieldLabel>
                        <Input
                            id="discovery-limit"
                            inputMode="numeric"
                            placeholder="Server default"
                            value={d.limit}
                            onChange={(e) => d.setLimitValue(e.target.value)}
                        />
                        {d.fieldErrors['discovery-limit'] && (
                            <FieldError>{d.fieldErrors['discovery-limit']}</FieldError>
                        )}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="discovery-page-size">Page size</FieldLabel>
                        <Input
                            id="discovery-page-size"
                            inputMode="numeric"
                            placeholder="Provider default"
                            value={d.pageSize}
                            onChange={(e) => d.setPageSizeValue(e.target.value)}
                        />
                        {d.fieldErrors['discovery-page-size'] && (
                            <FieldError>{d.fieldErrors['discovery-page-size']}</FieldError>
                        )}
                    </Field>
                </div>

                <div className="flex flex-wrap gap-2">
                    <Button
                        variant="outline"
                        disabled={disabled || d.busy === 'plan' || d.providers.length === 0}
                        onClick={() => void d.previewPlan()}
                    >
                        {d.busy === 'plan' && <Spinner />}
                        Preview plan
                    </Button>
                </div>

                {d.plan && <PlanPreview d={d} disabled={disabled} />}
            </CardContent>
        </Card>
    );
}

function QueryEditor({
    query,
    errors,
    onChange,
}: {
    query: DiscoveryQuery;
    errors: Record<string, string>;
    onChange: (query: DiscoveryQuery) => void;
}) {
    const concepts = query.concepts ?? [];
    const update = (patch: Partial<DiscoveryQuery>) => onChange({ ...query, ...patch });
    const updateConcept = (index: number, patch: Partial<DiscoveryConcept>) =>
        update({ concepts: concepts.map((c, i) => (i === index ? { ...c, ...patch } : c)) });
    return (
        <FieldGroup>
            {concepts.map((concept, i) => (
                <FieldSet key={i} className="gap-3 rounded-lg border border-border p-3">
                    <FieldLegend variant="label">Concept {i + 1}</FieldLegend>
                    <Field>
                        <FieldLabel htmlFor={`discovery-concept-${i}-terms`}>Terms (one per line)</FieldLabel>
                        <Textarea
                            id={`discovery-concept-${i}-terms`}
                            rows={3}
                            value={(concept.terms ?? []).join('\n')}
                            onChange={(e) => updateConcept(i, { terms: e.target.value.split('\n') })}
                        />
                        {errors[`discovery-concept-${i}-terms`] && (
                            <FieldError>{errors[`discovery-concept-${i}-terms`]}</FieldError>
                        )}
                    </Field>
                    <Field>
                        <FieldLabel htmlFor={`discovery-concept-${i}-operator`}>Operator</FieldLabel>
                        <Select
                            value={concept.operator ?? 'OR'}
                            items={operators}
                            onValueChange={(value) => updateConcept(i, { operator: value ?? 'OR' })}
                        >
                            <SelectTrigger id={`discovery-concept-${i}-operator`} className="w-full">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectGroup>
                                    {Object.entries(operators).map(([value, text]) => (
                                        <SelectItem key={value} value={value}>
                                            {text}
                                        </SelectItem>
                                    ))}
                                </SelectGroup>
                            </SelectContent>
                        </Select>
                    </Field>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="justify-self-start"
                        onClick={() => update({ concepts: concepts.filter((_, n) => n !== i) })}
                    >
                        Remove concept
                    </Button>
                </FieldSet>
            ))}
            <Button
                type="button"
                variant="outline"
                size="sm"
                className="justify-self-start"
                onClick={() => update({ concepts: [...concepts, { terms: [], operator: 'OR' }] })}
            >
                Add concept
            </Button>
            <div className="grid gap-3 sm:grid-cols-2">
                <Field>
                    <FieldLabel htmlFor="discovery-from-year">From year</FieldLabel>
                    <Input
                        id="discovery-from-year"
                        type="number"
                        value={query.from_year ?? ''}
                        onChange={(e) => update({ from_year: e.target.value ? Number(e.target.value) : undefined })}
                    />
                </Field>
                <Field>
                    <FieldLabel htmlFor="discovery-to-year">To year</FieldLabel>
                    <Input
                        id="discovery-to-year"
                        type="number"
                        value={query.to_year ?? ''}
                        onChange={(e) => update({ to_year: e.target.value ? Number(e.target.value) : undefined })}
                    />
                </Field>
            </div>
            <Field>
                <FieldLabel htmlFor="discovery-languages">Languages (one per line)</FieldLabel>
                <Textarea
                    id="discovery-languages"
                    rows={2}
                    value={(query.languages ?? []).join('\n')}
                    onChange={(e) =>
                        update({ languages: e.target.value.split('\n').filter((code) => code.trim() !== '') })
                    }
                />
            </Field>
            <Field orientation="horizontal">
                <Checkbox
                    id="discovery-open-access"
                    checked={!!query.open_access}
                    onCheckedChange={(checked) => update({ open_access: checked })}
                />
                <FieldLabel htmlFor="discovery-open-access">Only open-access records</FieldLabel>
            </Field>
            {errors['discovery-query'] && <FieldError>{errors['discovery-query']}</FieldError>}
        </FieldGroup>
    );
}

function QuerySummary({ query }: { query: DiscoveryQuery }) {
    const concepts = query.concepts ?? [];
    const filters = [
        query.from_year || query.to_year ? `${query.from_year ?? '…'}-${query.to_year ?? '…'}` : '',
        (query.languages ?? []).length > 0 ? `languages ${(query.languages ?? []).join(', ')}` : '',
        query.open_access ? 'open access only' : '',
    ].filter(Boolean);
    return (
        <div className="flex flex-col gap-2 rounded-lg bg-muted/50 p-3 text-sm">
            {concepts.length === 0 && <span>The protocol query has no concepts.</span>}
            {concepts.map((concept, i) => (
                <div key={i} className="flex flex-wrap items-baseline gap-2">
                    <Badge variant="outline">{concept.operator ?? 'OR'}</Badge>
                    <span className="min-w-0 break-words">{(concept.terms ?? []).join(', ')}</span>
                </div>
            ))}
            {filters.length > 0 && <span className="text-muted-foreground">{filters.join(' · ')}</span>}
        </div>
    );
}

function PlanPreview({ d, disabled }: { d: Discovery; disabled: boolean }) {
    const plan = d.plan;
    if (!plan) return null;
    return (
        <div className="flex flex-col gap-3 rounded-lg border border-border p-3">
            <div className="flex flex-wrap items-center gap-2">
                <h4 className="font-semibold">Plan preview</h4>
                {plan.derived && <Badge variant="outline">From approved protocol</Badge>}
                <Badge variant="secondary">{plan.purpose}</Badge>
            </div>
            <pre className="min-w-0 overflow-auto rounded bg-muted/50 p-3 font-mono text-xs whitespace-pre-wrap break-words">
                {plan.plan.query_text}
            </pre>
            {plan.warnings.map((warning, i) => (
                <Alert key={i}>
                    <AlertDescription>{warning}</AlertDescription>
                </Alert>
            ))}
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Provider</TableHead>
                        <TableHead>Cap</TableHead>
                        <TableHead>Page size</TableHead>
                        <TableHead>Notes</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {plan.plan.legs.map((leg) => (
                        <TableRow key={leg.provider}>
                            <TableCell>
                                {leg.label || leg.provider}
                                {leg.skipped && (
                                    <Badge variant="outline" className="ml-2">
                                        skipped
                                    </Badge>
                                )}
                            </TableCell>
                            <TableCell>
                                {count(leg.cap)} <span className="text-muted-foreground">({leg.cap_source})</span>
                            </TableCell>
                            <TableCell>{count(leg.page_size)}</TableCell>
                            <TableCell className="max-w-112 whitespace-normal">
                                {(leg.skipped
                                    ? [leg.skip_reason]
                                    : [...(leg.translated.unapplied ?? []), ...(leg.translated.notes ?? [])]
                                )
                                    .filter(Boolean)
                                    .join(' · ') || '-'}
                            </TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
            <span className="font-mono text-xs text-muted-foreground">plan {plan.plan.digest}</span>
            <div className="flex flex-wrap gap-2">
                <Button variant="outline" size="sm" onClick={() => d.editQuery(plan.plan.query)}>
                    Back to query
                </Button>
                <Button size="sm" disabled={disabled || d.busy === 'run'} onClick={() => void d.runSearch()}>
                    {d.busy === 'run' && <Spinner />}
                    Run search
                </Button>
            </div>
        </div>
    );
}

function RunCard({ d, disabled, onView }: { d: Discovery; disabled: boolean; onView: (view: View) => void }) {
    const run = d.run;
    if (!run) return null;
    const running = run.status === 'running';
    const handoffBlocked = ['cancelled', 'failed', 'interrupted'].includes(run.status) || run.record_count === 0;
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3} className="flex flex-wrap items-center gap-2">
                    Run <Badge variant={statusVariant(run.status)}>{run.status}</Badge>
                    {running && <Spinner />}
                </CardTitle>
                <CardDescription>
                    {run.legs.length} provider legs · started {new Date(run.created_at).toLocaleString()}
                    {run.finished_at ? ` · finished ${new Date(run.finished_at).toLocaleTimeString()}` : ''}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                <div className="grid gap-3 sm:grid-cols-3">
                    <Counter label="Fetched" value={run.record_count} />
                    <Counter label="Duplicates marked" value={run.duplicate_count} />
                    <Counter label="Unique after dedup (derived)" value={uniqueRecordCount(run)} />
                </div>
                {run.records_truncated && (
                    <p className="text-sm text-muted-foreground">
                        The run holds more records than one response returns; the table below pages through them.
                    </p>
                )}
                {run.error && (
                    <Alert variant="destructive">
                        <AlertDescription>{run.error}</AlertDescription>
                    </Alert>
                )}
                {d.pollStopped && (
                    <Alert>
                        <AlertDescription className="flex flex-wrap items-center gap-2">
                            Progress updates stopped.
                            <Button variant="outline" size="sm" onClick={d.retry}>
                                Retry
                            </Button>
                        </AlertDescription>
                    </Alert>
                )}
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Provider</TableHead>
                            <TableHead>Status</TableHead>
                            <TableHead>Fetched</TableHead>
                            <TableHead>Reported total</TableHead>
                            <TableHead>Notes</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {run.legs.map((leg) => (
                            <TableRow key={leg.provider}>
                                <TableCell>{leg.provider}</TableCell>
                                <TableCell>
                                    <Badge variant={statusVariant(leg.status)}>{leg.status}</Badge>
                                </TableCell>
                                <TableCell>{count(leg.fetched)}</TableCell>
                                <TableCell>
                                    {leg.reported_total === undefined ? (
                                        <span className="text-muted-foreground">not reported</span>
                                    ) : (
                                        count(leg.reported_total)
                                    )}
                                </TableCell>
                                <TableCell className="max-w-112 whitespace-normal">
                                    {leg.error?.message ||
                                        [...new Set([...(leg.notes ?? []), ...(leg.translated.notes ?? [])])].join(
                                            ' · ',
                                        ) ||
                                        '-'}
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
                <div className="flex flex-wrap gap-2">
                    {running && (
                        <Button
                            variant="outline"
                            size="sm"
                            disabled={disabled || d.busy === 'cancel'}
                            onClick={() => void d.cancelRun()}
                        >
                            {d.busy === 'cancel' && <Spinner />}
                            Cancel run
                        </Button>
                    )}
                    <Button variant="outline" size="sm" onClick={d.reset}>
                        New search
                    </Button>
                </div>

                <Separator />

                <section className="flex flex-col gap-2">
                    <h4 className="font-semibold">Records</h4>
                    {!d.records ? (
                        <p className="flex items-center gap-2 text-sm text-muted-foreground">
                            {running ? 'Records load when the run finishes.' : <><Spinner /> Loading records…</>}
                        </p>
                    ) : d.records.items.length === 0 ? (
                        <Empty>
                            <EmptyHeader>
                                <EmptyTitle>No records</EmptyTitle>
                                <EmptyDescription>No records matched this run.</EmptyDescription>
                            </EmptyHeader>
                        </Empty>
                    ) : (
                        <>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Title</TableHead>
                                        <TableHead>Year</TableHead>
                                        <TableHead>Provider</TableHead>
                                        <TableHead>DOI</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {d.records.items.map((record) => (
                                        <TableRow key={`${record.provider}-${record.provider_id}`}>
                                            <TableCell className="max-w-128 whitespace-normal">
                                                {record.title || '(untitled)'}
                                                {record.duplicate && (
                                                    <Badge variant="outline" className="ml-1">
                                                        duplicate
                                                    </Badge>
                                                )}
                                            </TableCell>
                                            <TableCell>{record.year ?? '-'}</TableCell>
                                            <TableCell>{record.provider}</TableCell>
                                            <TableCell className="font-mono text-xs">{record.doi || '-'}</TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                            <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                                <span>
                                    {d.records.offset + 1}-
                                    {Math.min(d.records.offset + d.records.limit, d.records.total)} of{' '}
                                    {count(d.records.total)}
                                </span>
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={d.records.offset === 0}
                                    onClick={() => d.pageRecords(Math.max(0, d.records!.offset - d.records!.limit))}
                                >
                                    Previous
                                </Button>
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={d.records.offset + d.records.limit >= d.records.total}
                                    onClick={() => d.pageRecords(d.records!.offset + d.records!.limit)}
                                >
                                    Next
                                </Button>
                            </div>
                        </>
                    )}
                </section>

                {isTerminal(run.status) && (
                    <>
                        <Separator />
                        <FieldSet>
                            <FieldLegend>Send to Corpus</FieldLegend>
                            <FieldDescription>
                                Staged records are not authoritative until the corpus is accepted.
                            </FieldDescription>
                            <Field>
                                <FieldLabel htmlFor="discovery-handoff-label">Label</FieldLabel>
                                <Input
                                    id="discovery-handoff-label"
                                    value={d.label}
                                    onChange={(e) => d.setLabelValue(e.target.value)}
                                />
                            </Field>
                            <div className="flex flex-wrap items-center gap-2">
                                <Button
                                    disabled={
                                        disabled ||
                                        handoffBlocked ||
                                        !d.label.trim() ||
                                        d.busy === 'handoff'
                                    }
                                    onClick={() => void d.handOff()}
                                >
                                    {d.busy === 'handoff' && <Spinner />}
                                    Send to Corpus
                                </Button>
                                {d.staged && (
                                    <Button variant="outline" onClick={() => onView('corpus')}>
                                        Open corpus
                                    </Button>
                                )}
                            </div>
                        </FieldSet>
                    </>
                )}
            </CardContent>
        </Card>
    );
}

function HistoryCard({ d, disabled }: { d: Discovery; disabled: boolean }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3}>
                    Previous runs
                </CardTitle>
            </CardHeader>
            <CardContent>
                {d.runs.length === 0 ? (
                    <Empty>
                        <EmptyHeader>
                            <EmptyTitle>No searches yet</EmptyTitle>
                            <EmptyDescription>Runs for this protocol appear here.</EmptyDescription>
                        </EmptyHeader>
                    </Empty>
                ) : (
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Started</TableHead>
                                <TableHead>Purpose</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Fetched</TableHead>
                                <TableHead>Duplicates</TableHead>
                                <TableHead />
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {d.runs.map((run) => (
                                <TableRow key={run.id}>
                                    <TableCell>{new Date(run.created_at).toLocaleString()}</TableCell>
                                    <TableCell>{run.purpose}</TableCell>
                                    <TableCell>
                                        <Badge variant={statusVariant(run.status)}>{run.status}</Badge>
                                    </TableCell>
                                    <TableCell>{count(run.record_count)}</TableCell>
                                    <TableCell>{count(run.duplicate_count)}</TableCell>
                                    <TableCell className="text-right">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            disabled={disabled}
                                            onClick={() => void d.openRun(run.id)}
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

function Counter({ label, value }: { label: string; value: number }) {
    return (
        <div className="rounded-lg border border-border p-3">
            <p className="text-sm text-muted-foreground">{label}</p>
            <p className="text-2xl font-semibold">{count(value)}</p>
        </div>
    );
}
