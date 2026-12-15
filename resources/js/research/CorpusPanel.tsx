import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { ChevronDown, ChevronRight, FileText, Search } from 'lucide-react';

import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Field, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';

import type { CorpusPreview, CorpusRecord, CorpusSnapshot, CorpusSource, CorpusStudy } from './api';
import { base, problem, request, xsrfToken } from './api';

type Props = {
    workspace: string;
    reviewId: string;
    title: string;
    disabled?: boolean;
    active?: boolean;
    snapshot: CorpusSnapshot | null;
    onSnapshot: (snapshot: CorpusSnapshot | null) => void;
    onOpenScreening?: () => void;
};

const PAGE_SIZE = 50;

const key = () => crypto.randomUUID();

function count(value: number): string {
    return value.toLocaleString();
}

function shortDigest(value?: string): string {
    if (!value) return '';
    return value.replace(/^sha256:/, '').slice(0, 12);
}

function formatDate(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}

function formatBytes(bytes: number): string {
    if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    const exponent = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
    const value = bytes / 1024 ** exponent;
    return `${value.toFixed(exponent === 0 ? 0 : 1)} ${units[exponent]}`;
}

function representative(study: CorpusStudy): CorpusRecord | undefined {
    return study.records.find((record) => record.id === study.representative_record_id) ?? study.records[0];
}

function studyKey(study: CorpusStudy): string {
    return study.id ?? study.representative_record_id;
}

function studyTitle(study: CorpusStudy): string {
    return representative(study)?.title?.trim() || '(no title)';
}

function studyYear(study: CorpusStudy): number | null {
    return representative(study)?.year ?? null;
}

function studyDOI(study: CorpusStudy): string {
    for (const record of study.records) {
        if (record.doi_normalized) return record.doi_normalized;
    }
    for (const record of study.records) {
        if (record.doi_original) return record.doi_original;
    }
    return '';
}

function authorLine(study: CorpusStudy): string {
    const record = representative(study);
    const authors = record?.authors ?? [];
    if (authors.length === 0) return record?.first_author_surname ?? 'No authors';
    if (authors.length <= 3) return authors.join('; ');
    return `${authors.slice(0, 3).join('; ')} et al.`;
}

function searchText(record: CorpusRecord, source?: string): string {
    return [
        record.title ?? '',
        record.authors.join(' '),
        record.first_author_surname ?? '',
        record.year ? String(record.year) : '',
        record.doi_original ?? '',
        record.doi_normalized ?? '',
        record.pubmed_id ?? '',
        source ?? '',
    ]
        .join(' ')
        .toLowerCase();
}

function ruleLabel(rule: string): string {
    switch (rule) {
        case 'doi':
            return 'Merged by DOI';
        case 'fuzzy_title_author_year':
            return 'Merged by title, author and year';
        case 'singleton':
            return 'Single record';
        default:
            return rule || 'Merged';
    }
}

function recordsID(study: string, surface: 'table' | 'cards'): string {
    return `study-records-${surface}-${study}`;
}

type StageFormProps = {
    label: string;
    file: File | null;
    busy: boolean;
    disabled: boolean;
    onLabel: (value: string) => void;
    onFile: (file: File | null) => void;
    onStage: () => void;
};

export default function CorpusPanel({
    workspace,
    reviewId,
    title,
    disabled = false,
    active = true,
    snapshot,
    onSnapshot,
    onOpenScreening,
}: Props) {
    const [label, setLabel] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [sources, setSources] = useState<CorpusSource[]>([]);
    const [preview, setPreview] = useState<CorpusPreview | null>(null);
    const [busy, setBusy] = useState<'' | 'stage' | 'accept'>('');
    const [message, setMessage] = useState('');
    const [loading, setLoading] = useState(true);
    const [stageOpen, setStageOpen] = useState(false);
    const acceptKey = useRef(key());
    const hasLoaded = useRef(false);

    const corpusPath = `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(reviewId)}/corpus`;

    const reload = useCallback(async () => {
        try {
            const listed = await request<{ items: CorpusSource[] }>(`${corpusPath}/sources`);
            setSources(listed.items ?? []);
            setPreview(await request<CorpusPreview>(`${corpusPath}/preview`));
        } catch (e) {
            setMessage((e as Error).message);
            return;
        } finally {
            hasLoaded.current = true;
            setLoading(false);
        }
        try {
            onSnapshot(await request<CorpusSnapshot>(`${corpusPath}/snapshot`));
        } catch {
            onSnapshot(null);
        }
    }, [corpusPath, onSnapshot]);

    useEffect(() => {
        // Load once on mount, then again whenever the view becomes visible so
        // handoffs and restores from other panels show up without a page reload.
        if (!active && hasLoaded.current) return;
        void reload();
    }, [active, reload]);

    async function stage() {
        if (!file || !label.trim()) return;
        setBusy('stage');
        setMessage('');
        try {
            const form = new FormData();
            form.append('file', file);
            form.append('label', label.trim());
            const response = await fetch(`${corpusPath}/sources`, {
                method: 'POST',
                credentials: 'same-origin',
                cache: 'no-store',
                headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken(), 'Idempotency-Key': key() },
                body: form,
            });
            if (!response.ok) throw await problem(response);
            setFile(null);
            setLabel('');
            setStageOpen(false);
            await reload();
        } catch (e) {
            setMessage((e as Error).message);
        } finally {
            setBusy('');
        }
    }

    async function accept() {
        setBusy('accept');
        setMessage('');
        try {
            const result = await request<CorpusSnapshot>(`${corpusPath}/accept`, 'POST', '{}', acceptKey.current);
            onSnapshot(result);
            await reload();
        } catch (e) {
            setMessage((e as Error).message);
        } finally {
            setBusy('');
        }
    }

    const accepted = !!snapshot;
    const studies = snapshot?.studies?.length ? snapshot.studies : (preview?.studies ?? []);
    const recordCount = snapshot?.record_count ?? preview?.record_count ?? 0;
    const studyCount = snapshot?.study_count ?? preview?.study_count ?? 0;
    const duplicateCount = Math.max(0, recordCount - studyCount);

    const sourceLabels = useMemo(() => new Map(sources.map((source) => [source.id, source.label])), [sources]);

    const stageForm: StageFormProps = {
        label,
        file,
        busy: busy === 'stage',
        disabled,
        onLabel: setLabel,
        onFile: setFile,
        onStage: () => void stage(),
    };

    return (
        <TooltipProvider delay={400}>
            <section className="flex min-w-0 flex-col gap-4" aria-label="Corpus">
                <Card>
                    <CardHeader>
                        <div className="flex min-w-0 flex-wrap items-start justify-between gap-3">
                            <div className="flex min-w-0 flex-col gap-1">
                                <div className="flex flex-wrap items-center gap-2">
                                    <CardTitle
                                        id="corpus-view-title"
                                        role="heading"
                                        aria-level={2}
                                        className="font-serif text-4xl leading-none"
                                    >
                                        Corpus
                                    </CardTitle>
                                    <Badge
                                        variant={accepted ? 'default' : sources.length > 0 ? 'secondary' : 'outline'}
                                    >
                                        {accepted
                                            ? 'Accepted'
                                            : loading
                                              ? 'Loading'
                                              : sources.length > 0
                                                ? 'Staged'
                                                : 'No sources'}
                                    </Badge>
                                </div>
                                <CardDescription className="min-w-0 break-words">
                                    {title}
                                    <span>
                                        {' · '}
                                        {accepted && snapshot
                                            ? `protocol v${snapshot.protocol_version} · snapshot ${shortDigest(snapshot.fingerprint)}`
                                            : sources.length > 0
                                              ? 'provisional until the corpus is accepted'
                                              : 'stage RIS or NBIB exports to build this review’s corpus'}
                                    </span>
                                </CardDescription>
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                                {accepted && onOpenScreening && (
                                    <Button onClick={onOpenScreening}>Open screening</Button>
                                )}
                                {!accepted && preview && preview.record_count > 0 && (
                                    <Button disabled={busy !== '' || disabled} onClick={() => void accept()}>
                                        {busy === 'accept' && <Spinner />}
                                        Accept corpus
                                    </Button>
                                )}
                            </div>
                        </div>
                    </CardHeader>
                </Card>

                {message && (
                    <Alert variant="destructive">
                        <AlertDescription className="min-w-0 break-words">{message}</AlertDescription>
                    </Alert>
                )}

                {loading ? (
                    <CorpusSkeleton />
                ) : (
                    <>
                        {accepted && snapshot && <SnapshotStrip snapshot={snapshot} />}

                        {(recordCount > 0 || sources.length > 0) && (
                            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                                <Counter label="Sources" value={sources.length} />
                                <Counter label="Records" value={recordCount} />
                                <Counter label="Unique studies" value={studyCount} />
                                <Counter label="Duplicates (derived)" value={duplicateCount} />
                            </div>
                        )}

                        {sources.length > 0 && <SourcesCard sources={sources} accepted={accepted} />}

                        {studies.length > 0 ? (
                            <>
                                <StudiesSection
                                    key={accepted ? `snapshot/${snapshot?.id ?? ''}` : 'preview'}
                                    studies={studies}
                                    sources={sources}
                                    sourceLabels={sourceLabels}
                                />
                                {!accepted && (
                                    <Card>
                                        <CardHeader>
                                            <div className="flex min-w-0 flex-wrap items-start justify-between gap-3">
                                                <div className="min-w-0">
                                                    <CardTitle role="heading" aria-level={3}>
                                                        Stage a source
                                                    </CardTitle>
                                                    <CardDescription className="mt-1">
                                                        Add another RIS or NBIB export to this corpus.
                                                    </CardDescription>
                                                </div>
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    aria-expanded={stageOpen}
                                                    aria-controls="corpus-stage-form"
                                                    onClick={() => setStageOpen((open) => !open)}
                                                >
                                                    {stageOpen ? 'Hide' : 'Add source'}
                                                    {stageOpen ? (
                                                        <ChevronDown aria-hidden />
                                                    ) : (
                                                        <ChevronRight aria-hidden />
                                                    )}
                                                </Button>
                                            </div>
                                        </CardHeader>
                                        {stageOpen && (
                                            <CardContent id="corpus-stage-form">
                                                <StageSourceForm {...stageForm} />
                                            </CardContent>
                                        )}
                                    </Card>
                                )}
                            </>
                        ) : (
                            <Card>
                                <CardContent className="flex flex-col gap-4">
                                    <Empty className="border border-dashed">
                                        <EmptyHeader>
                                            <EmptyMedia variant="icon">
                                                <FileText aria-hidden />
                                            </EmptyMedia>
                                            <EmptyTitle>
                                                {sources.length === 0
                                                    ? 'No sources staged yet'
                                                    : 'No records staged yet'}
                                            </EmptyTitle>
                                            <EmptyDescription>
                                                Stage a RIS or NBIB export. Original files are kept unchanged,
                                                duplicates are merged into studies, and nothing enters screening until
                                                you accept the corpus.
                                            </EmptyDescription>
                                        </EmptyHeader>
                                    </Empty>
                                    {!accepted && <StageSourceForm {...stageForm} />}
                                </CardContent>
                            </Card>
                        )}
                    </>
                )}
            </section>
        </TooltipProvider>
    );
}

function CorpusSkeleton() {
    return (
        <div className="flex flex-col gap-4">
            <span className="sr-only" role="status">
                Loading corpus…
            </span>
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4" aria-hidden="true">
                {[0, 1, 2, 3].map((item) => (
                    <Skeleton key={item} className="h-20 rounded-xl" />
                ))}
            </div>
            <Skeleton className="h-24 rounded-xl" aria-hidden="true" />
            <Skeleton className="h-72 rounded-xl" aria-hidden="true" />
        </div>
    );
}

function SnapshotStrip({ snapshot }: { snapshot: CorpusSnapshot }) {
    return (
        <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 rounded-xl border border-border bg-muted/30 px-4 py-2.5 text-xs text-muted-foreground">
            <span className="font-medium text-foreground">Accepted snapshot</span>
            <span className="font-mono">{snapshot.id}</span>
            <span className="min-w-0 font-mono break-all">{snapshot.fingerprint}</span>
            <span>
                protocol v{snapshot.protocol_version} · {shortDigest(snapshot.protocol_fingerprint)}
            </span>
            <span>{snapshot.dedup_algorithm_version}</span>
            <span>
                accepted {formatDate(snapshot.created_at)} by {snapshot.created_by}
            </span>
        </div>
    );
}

function Counter({ label, value }: { label: string; value: number }) {
    return (
        <div className="rounded-xl border border-border bg-card p-4">
            <p className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{label}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums">{count(value)}</p>
        </div>
    );
}

function SourcesCard({ sources, accepted }: { sources: CorpusSource[]; accepted: boolean }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3} className="flex flex-wrap items-center gap-2">
                    Sources <Badge variant="outline">{sources.length}</Badge>
                </CardTitle>
                <CardDescription>
                    Original files are stored unchanged.
                    {accepted
                        ? ' The corpus is accepted; sources are frozen.'
                        : ' Records from every source are merged into studies below.'}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
                {sources.map((source) => (
                    <SourceRow key={source.id} source={source} accepted={accepted} />
                ))}
            </CardContent>
        </Card>
    );
}

function SourceRow({ source, accepted }: { source: CorpusSource; accepted: boolean }) {
    return (
        <div className="flex min-w-0 flex-wrap items-start justify-between gap-3 rounded-xl border border-border p-3">
            <div className="flex min-w-0 items-start gap-3">
                <span
                    aria-hidden="true"
                    className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground"
                >
                    <FileText className="size-4" />
                </span>
                <div className="min-w-0">
                    <p className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                        <span className="break-words">{source.label}</span>
                        <Badge variant="outline">{source.format.toUpperCase()}</Badge>
                        <Badge variant={accepted ? 'default' : 'secondary'}>{accepted ? 'Accepted' : 'Staged'}</Badge>
                    </p>
                    <p className="mt-0.5 truncate font-mono text-xs text-muted-foreground" title={source.file_name}>
                        {source.file_name}
                    </p>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                        Staged {formatDate(source.created_at)} · {formatBytes(source.byte_size)} · sha256{' '}
                        {shortDigest(source.sha256)}
                    </p>
                    {source.diagnostics.length > 0 && (
                        <details className="mt-1 text-xs text-amber-700">
                            <summary className="cursor-pointer">
                                {source.diagnostics.length} parser diagnostic
                                {source.diagnostics.length === 1 ? '' : 's'}
                            </summary>
                            <ul className="mt-1 flex flex-col gap-0.5">
                                {source.diagnostics.map((diagnostic, index) => (
                                    <li key={index} className="min-w-0 break-words">
                                        Line {diagnostic.line} · {diagnostic.code} · {diagnostic.message}
                                    </li>
                                ))}
                            </ul>
                        </details>
                    )}
                </div>
            </div>
            <div className="text-right">
                <p className="text-sm font-semibold tabular-nums">{count(source.record_count)} records</p>
                <p className="text-xs text-muted-foreground">source #{source.staging_seq}</p>
            </div>
        </div>
    );
}

function StageSourceForm({ label, file, busy, disabled, onLabel, onFile, onStage }: StageFormProps) {
    return (
        <div className="flex flex-col gap-3">
            <div className="grid min-w-0 gap-3 sm:grid-cols-2">
                <Field>
                    <FieldLabel htmlFor="corpus-source-label">Source label</FieldLabel>
                    <Input
                        id="corpus-source-label"
                        value={label}
                        disabled={disabled}
                        placeholder="e.g. Harvest"
                        onChange={(e) => onLabel(e.target.value)}
                    />
                </Field>
                <Field>
                    <FieldLabel htmlFor="corpus-source-file">RIS or NBIB file</FieldLabel>
                    <Input
                        id="corpus-source-file"
                        type="file"
                        accept=".ris,.nbib"
                        disabled={busy || disabled}
                        onChange={(e) => onFile(e.target.files?.[0] ?? null)}
                    />
                </Field>
            </div>
            <div className="flex flex-wrap items-center gap-2">
                <Button disabled={busy || disabled || !file || !label.trim()} onClick={onStage}>
                    {busy && <Spinner />}
                    Stage source
                </Button>
                {file && <span className="min-w-0 truncate text-xs text-muted-foreground">{file.name}</span>}
            </div>
        </div>
    );
}

function StudiesSection({
    studies,
    sources,
    sourceLabels,
}: {
    studies: CorpusStudy[];
    sources: CorpusSource[];
    sourceLabels: Map<string, string>;
}) {
    const [query, setQuery] = useState('');
    const [duplicatesOnly, setDuplicatesOnly] = useState(false);
    const [sourceFilter, setSourceFilter] = useState('all');
    const [page, setPage] = useState(0);
    const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());

    const sourceItems = useMemo(() => {
        const items: Record<string, string> = { all: 'All sources' };
        for (const source of sources) items[source.id] = source.label;
        return items;
    }, [sources]);

    const mergedStudies = useMemo(() => studies.filter((study) => study.records.length > 1).length, [studies]);

    const filtered = useMemo(() => {
        const needle = query.trim().toLowerCase();
        return studies.filter((study) => {
            if (duplicatesOnly && study.records.length < 2) return false;
            if (sourceFilter !== 'all' && !study.records.some((record) => record.source_id === sourceFilter)) {
                return false;
            }
            if (!needle) return true;
            return study.records.some((record) =>
                searchText(record, sourceLabels.get(record.source_id)).includes(needle),
            );
        });
    }, [studies, query, duplicatesOnly, sourceFilter, sourceLabels]);

    const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
    const currentPage = Math.min(page, pageCount - 1);
    const start = currentPage * PAGE_SIZE;
    const paged = filtered.slice(start, start + PAGE_SIZE);

    function toggleStudy(id: string) {
        setExpanded((current) => {
            const next = new Set(current);
            if (next.has(id)) next.delete(id);
            else next.add(id);
            return next;
        });
    }

    function resetFilters() {
        setQuery('');
        setDuplicatesOnly(false);
        setSourceFilter('all');
        setPage(0);
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle role="heading" aria-level={3} className="flex flex-wrap items-center gap-2">
                    Studies <Badge variant="outline">{count(studies.length)}</Badge>
                    {mergedStudies > 0 && <Badge variant="secondary">{count(mergedStudies)} merged</Badge>}
                </CardTitle>
                <CardDescription>
                    One row per unique study. Expand a merged row to see each underlying record and its identifiers.
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
                <div className="flex min-w-0 flex-col gap-2 lg:flex-row lg:items-center">
                    <div className="relative min-w-0 flex-1">
                        <Search
                            aria-hidden="true"
                            className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                        />
                        <Input
                            aria-label="Search studies"
                            className="pl-8"
                            placeholder="Search title, DOI or author…"
                            value={query}
                            onChange={(e) => {
                                setQuery(e.target.value);
                                setPage(0);
                            }}
                        />
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                        <FilterChip
                            active={!duplicatesOnly}
                            onClick={() => {
                                setDuplicatesOnly(false);
                                setPage(0);
                            }}
                        >
                            All
                        </FilterChip>
                        <FilterChip
                            active={duplicatesOnly}
                            onClick={() => {
                                setDuplicatesOnly((value) => !value);
                                setPage(0);
                            }}
                        >
                            Duplicates only
                            <span className="tabular-nums opacity-70">{count(mergedStudies)}</span>
                        </FilterChip>
                        {sources.length > 1 && (
                            <Select
                                value={sourceFilter}
                                items={sourceItems}
                                onValueChange={(value) => {
                                    setSourceFilter(value ?? 'all');
                                    setPage(0);
                                }}
                            >
                                <SelectTrigger aria-label="Filter studies by source" className="h-8">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectGroup>
                                        {Object.entries(sourceItems).map(([value, text]) => (
                                            <SelectItem key={value} value={value}>
                                                {text}
                                            </SelectItem>
                                        ))}
                                    </SelectGroup>
                                </SelectContent>
                            </Select>
                        )}
                    </div>
                </div>

                {filtered.length === 0 ? (
                    <Empty className="border border-dashed">
                        <EmptyHeader>
                            <EmptyTitle>No studies match</EmptyTitle>
                            <EmptyDescription>Clear the search or filters to see the full corpus.</EmptyDescription>
                        </EmptyHeader>
                        <EmptyContent>
                            <Button variant="outline" size="sm" onClick={resetFilters}>
                                Clear filters
                            </Button>
                        </EmptyContent>
                    </Empty>
                ) : (
                    <>
                        <div className="hidden max-h-[68vh] min-w-0 overflow-auto rounded-xl border border-border [&_[data-slot=table-container]]:overflow-visible md:block">
                            <Table className="table-fixed">
                                <TableCaption className="sr-only">Studies in the corpus</TableCaption>
                                <TableHeader className="[&_th]:sticky [&_th]:top-0 [&_th]:z-10 [&_th]:bg-card [&_th]:shadow-[0_1px_0_0_var(--border)]">
                                    <TableRow className="hover:bg-transparent">
                                        <TableHead className="w-10">
                                            <span className="sr-only">Merge details</span>
                                        </TableHead>
                                        <TableHead>Study</TableHead>
                                        <TableHead className="w-44">DOI</TableHead>
                                        <TableHead className="w-24">Records</TableHead>
                                        <TableHead className="w-36">Source</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {paged.map((study) => {
                                        const id = studyKey(study);
                                        const open = expanded.has(id);
                                        const merged = study.records.length > 1;
                                        return (
                                            <Fragment key={id}>
                                                <TableRow>
                                                    <TableCell className="align-top">
                                                        {merged && (
                                                            <Button
                                                                variant="ghost"
                                                                size="icon-xs"
                                                                className="mt-0.5 -ml-1"
                                                                aria-expanded={open}
                                                                aria-controls={recordsID(id, 'table')}
                                                                aria-label={
                                                                    open
                                                                        ? 'Hide merged records'
                                                                        : `Show ${study.records.length} merged records`
                                                                }
                                                                onClick={() => toggleStudy(id)}
                                                            >
                                                                {open ? (
                                                                    <ChevronDown aria-hidden="true" />
                                                                ) : (
                                                                    <ChevronRight aria-hidden="true" />
                                                                )}
                                                            </Button>
                                                        )}
                                                    </TableCell>
                                                    <TableCell className="min-w-0 align-top whitespace-normal">
                                                        <p className="line-clamp-2 text-sm leading-snug font-medium">
                                                            <Truncated text={studyTitle(study)} />
                                                            {studyYear(study) && (
                                                                <span className="text-muted-foreground">
                                                                    {' '}
                                                                    ({studyYear(study)})
                                                                </span>
                                                            )}
                                                        </p>
                                                        <p className="truncate text-xs text-muted-foreground">
                                                            {authorLine(study)}
                                                        </p>
                                                    </TableCell>
                                                    <TableCell className="align-top whitespace-normal">
                                                        <StudyDOI study={study} />
                                                    </TableCell>
                                                    <TableCell className="align-top">
                                                        <Badge
                                                            variant={merged ? 'secondary' : 'outline'}
                                                            title={`${study.records.length} record${study.records.length === 1 ? '' : 's'} merged into this study`}
                                                        >
                                                            {study.records.length}
                                                        </Badge>
                                                    </TableCell>
                                                    <TableCell className="align-top whitespace-normal">
                                                        <StudySources study={study} labels={sourceLabels} />
                                                    </TableCell>
                                                </TableRow>
                                                {open && (
                                                    <TableRow
                                                        id={recordsID(id, 'table')}
                                                        className="bg-muted/30 hover:bg-muted/30"
                                                    >
                                                        <TableCell colSpan={5} className="p-0 whitespace-normal">
                                                            <StudyRecords study={study} labels={sourceLabels} />
                                                        </TableCell>
                                                    </TableRow>
                                                )}
                                            </Fragment>
                                        );
                                    })}
                                </TableBody>
                            </Table>
                        </div>

                        <ul className="flex flex-col gap-2 md:hidden" aria-label="Studies">
                            {paged.map((study) => {
                                const id = studyKey(study);
                                const open = expanded.has(id);
                                const merged = study.records.length > 1;
                                const doi = studyDOI(study);
                                return (
                                    <li
                                        key={id}
                                        className="flex min-w-0 flex-col gap-2 rounded-xl border border-border bg-card p-3"
                                    >
                                        <div className="flex min-w-0 items-start justify-between gap-2">
                                            <div className="min-w-0">
                                                <p className="line-clamp-2 text-sm leading-snug font-medium">
                                                    {studyTitle(study)}
                                                    {studyYear(study) && (
                                                        <span className="text-muted-foreground">
                                                            {' '}
                                                            ({studyYear(study)})
                                                        </span>
                                                    )}
                                                </p>
                                                <p className="mt-0.5 truncate font-mono text-xs text-muted-foreground">
                                                    {doi || 'No DOI'}
                                                </p>
                                            </div>
                                            <Badge variant={merged ? 'secondary' : 'outline'} className="shrink-0">
                                                {study.records.length}
                                            </Badge>
                                        </div>
                                        <StudySources study={study} labels={sourceLabels} />
                                        {merged && (
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                className="justify-self-start self-start"
                                                aria-expanded={open}
                                                aria-controls={recordsID(id, 'cards')}
                                                onClick={() => toggleStudy(id)}
                                            >
                                                {open ? (
                                                    <ChevronDown aria-hidden="true" />
                                                ) : (
                                                    <ChevronRight aria-hidden="true" />
                                                )}
                                                {open ? 'Hide records' : `View ${study.records.length} records`}
                                            </Button>
                                        )}
                                        {open && (
                                            <div id={recordsID(id, 'cards')}>
                                                <StudyRecords study={study} labels={sourceLabels} className="pt-1" />
                                            </div>
                                        )}
                                    </li>
                                );
                            })}
                        </ul>

                        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3 text-sm text-muted-foreground">
                            <span className="tabular-nums">
                                {count(start + 1)}-{count(Math.min(start + PAGE_SIZE, filtered.length))} of{' '}
                                {count(filtered.length)} studies
                                {filtered.length !== studies.length && ` · filtered from ${count(studies.length)}`}
                            </span>
                            <div className="flex items-center gap-2">
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={currentPage === 0}
                                    onClick={() => setPage(currentPage - 1)}
                                >
                                    Previous
                                </Button>
                                <span className="text-xs tabular-nums">
                                    Page {currentPage + 1} of {pageCount}
                                </span>
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={currentPage + 1 >= pageCount}
                                    onClick={() => setPage(currentPage + 1)}
                                >
                                    Next
                                </Button>
                            </div>
                        </div>
                    </>
                )}
            </CardContent>
        </Card>
    );
}

function StudyDOI({ study }: { study: CorpusStudy }) {
    const doi = studyDOI(study);
    if (!doi) return <span className="text-xs text-muted-foreground">-</span>;
    return (
        <Truncated
            text={doi}
            className="block max-w-full truncate font-mono text-xs"
            tooltipClassName="max-w-sm whitespace-normal break-all"
        />
    );
}

function StudySources({ study, labels }: { study: CorpusStudy; labels: Map<string, string> }) {
    const unique = [...new Set(study.records.map((record) => labels.get(record.source_id) ?? 'Unknown source'))];
    if (unique.length === 0) return <span className="text-xs text-muted-foreground">-</span>;
    return (
        <div className="flex min-w-0 flex-wrap gap-1">
            {unique.slice(0, 2).map((source) => (
                <Badge key={source} variant="outline" className="max-w-full min-w-0 truncate">
                    {source}
                </Badge>
            ))}
            {unique.length > 2 && <Badge variant="ghost">+{unique.length - 2}</Badge>}
        </div>
    );
}

function StudyRecords({
    study,
    labels,
    className = 'px-4 py-3',
}: {
    study: CorpusStudy;
    labels: Map<string, string>;
    className?: string;
}) {
    return (
        <div className={`flex min-w-0 flex-col gap-2 ${className}`}>
            <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <Badge variant="outline">{ruleLabel(study.rule)}</Badge>
                <span>
                    {study.records.length} {study.records.length === 1 ? 'record' : 'records'} for this study
                </span>
            </div>
            {study.display_abstract && (
                <p className="line-clamp-2 text-xs text-muted-foreground">{study.display_abstract}</p>
            )}
            <ul className="flex min-w-0 flex-col divide-y divide-border overflow-hidden rounded-lg border border-border bg-card">
                {study.records.map((record) => (
                    <li key={record.id} className="flex min-w-0 flex-col gap-1 p-3">
                        <p className="min-w-0 text-sm leading-snug font-medium break-words">
                            {record.title?.trim() || '(no title)'}
                        </p>
                        <p className="text-xs text-muted-foreground">
                            {record.authors.length > 0 ? record.authors.join('; ') : 'No authors'}
                            {record.year ? ` · ${record.year}` : ''}
                            {' · '}
                            {labels.get(record.source_id) ?? 'Unknown source'}
                        </p>
                        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                            {record.doi_normalized && (
                                <span className="font-mono break-all">doi:{record.doi_normalized}</span>
                            )}
                            {record.doi_original && record.doi_original !== record.doi_normalized && (
                                <span className="font-mono break-all">as staged:{record.doi_original}</span>
                            )}
                            {record.pubmed_id && <span className="font-mono">PMID {record.pubmed_id}</span>}
                            <span>record #{record.position + 1}</span>
                        </div>
                    </li>
                ))}
            </ul>
        </div>
    );
}

function FilterChip({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            aria-pressed={active}
            onClick={onClick}
            className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors ${
                active
                    ? 'border-primary bg-primary text-primary-foreground'
                    : 'border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground'
            }`}
        >
            {children}
        </button>
    );
}

function Truncated({
    text,
    className,
    tooltipClassName,
}: {
    text: string;
    className?: string;
    tooltipClassName?: string;
}) {
    return (
        <Tooltip>
            <TooltipTrigger render={<span className={className} />}>{text}</TooltipTrigger>
            <TooltipContent className={tooltipClassName}>{text}</TooltipContent>
        </Tooltip>
    );
}
