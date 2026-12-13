import { useCallback, useEffect, useRef, useState } from 'react';

import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';

import type { CorpusPreview, CorpusSnapshot, CorpusSource } from './api';
import { base, problem, request, xsrfToken } from './api';

type Props = {
    workspace: string;
    reviewId: string;
    disabled?: boolean;
    active?: boolean;
    snapshot: CorpusSnapshot | null;
    onSnapshot: (snapshot: CorpusSnapshot | null) => void;
};

const key = () => crypto.randomUUID();

function recordTitle(title?: string | null): string {
    return title?.trim() ? title : '(no title)';
}

export default function CorpusPanel({ workspace, reviewId, disabled = false, active = true, snapshot, onSnapshot }: Props) {
    const [label, setLabel] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [sources, setSources] = useState<CorpusSource[]>([]);
    const [preview, setPreview] = useState<CorpusPreview | null>(null);
    const [busy, setBusy] = useState(false);
    const [message, setMessage] = useState('');
    const acceptKey = useRef(key());

    const corpusPath = `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(reviewId)}/corpus`;

    const reload = useCallback(async () => {
        try {
            const listed = await request<{ items: CorpusSource[] }>(`${corpusPath}/sources`);
            setSources(listed.items ?? []);
            setPreview(await request<CorpusPreview>(`${corpusPath}/preview`));
        } catch (e) {
            setMessage((e as Error).message);
            return;
        }
        try {
            onSnapshot(await request<CorpusSnapshot>(`${corpusPath}/snapshot`));
        } catch {
            onSnapshot(null);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [corpusPath, onSnapshot]);

    const loaded = useRef(false);
    useEffect(() => {
        // Load once on mount, then again whenever the view becomes visible so
        // handoffs and restores from other panels show up without a page reload.
        if (!active && loaded.current) return;
        loaded.current = true;
        void reload();
    }, [active, reload]);

    async function stage() {
        if (!file || !label.trim()) return;
        setBusy(true);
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
            await reload();
        } catch (e) {
            setMessage((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    async function accept() {
        setBusy(true);
        setMessage('');
        try {
            const result = await request<CorpusSnapshot>(`${corpusPath}/accept`, 'POST', '{}', acceptKey.current);
            onSnapshot(result);
            await reload();
        } catch (e) {
            setMessage((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    const accepted = !!snapshot;

    return (
        <section className="flex min-w-0 flex-col gap-3" aria-label="Import corpus">
            {accepted ? (
                <div className="flex min-w-0 flex-col gap-2">
                    <p className="flex flex-wrap items-center gap-2">
                        <Badge>✓ Corpus accepted</Badge>
                        <span className="text-sm text-muted-foreground">
                            {snapshot.study_count} studies from {snapshot.record_count} records
                        </span>
                    </p>
                    <p className="min-w-0 text-sm break-words text-muted-foreground">
                        Snapshot fingerprint <span className="font-mono break-all">{snapshot.fingerprint}</span>
                    </p>
                    <p className="min-w-0 text-sm break-words text-muted-foreground">
                        bound to protocol{' '}
                        <span className="font-mono">{snapshot.protocol_fingerprint.slice(0, 19)}…</span>
                    </p>
                </div>
            ) : (
                <p className="text-sm text-muted-foreground">
                    Stage RIS or NBIB exports for this confirmed protocol. Original files are stored unchanged, then
                    accepted once as the corpus snapshot.
                </p>
            )}
            {!accepted && (
                <div className="grid min-w-0 gap-3 sm:grid-cols-2">
                    <Field>
                        <FieldLabel htmlFor="corpus-source-label">Source label</FieldLabel>
                        <Input
                            id="corpus-source-label"
                            value={label}
                            onChange={(e) => setLabel(e.target.value)}
                        />
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="corpus-source-file">RIS or NBIB file</FieldLabel>
                        <Input
                            id="corpus-source-file"
                            type="file"
                            accept=".ris,.nbib"
                            disabled={busy || disabled}
                            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                        />
                    </Field>
                </div>
            )}
            {!accepted && (
                <div>
                    <Button
                        disabled={busy || disabled || !file || !label.trim()}
                        onClick={() => void stage()}
                    >
                        Stage source
                    </Button>
                </div>
            )}
            {message && (
                <Alert variant="destructive">
                    <AlertDescription className="min-w-0 break-words">{message}</AlertDescription>
                </Alert>
            )}
            {sources.length > 0 && (
                <div className="flex min-w-0 flex-col gap-2">
                    {sources.map((source) => (
                        <div key={source.id} className="flex min-w-0 flex-col gap-1 rounded-lg bg-muted/50 p-3">
                            <p className="flex min-w-0 flex-wrap items-center gap-2 text-sm font-medium break-words">
                                {source.label}
                                <Badge variant="secondary">{source.format.toUpperCase()}</Badge>
                                <span className="text-muted-foreground">{source.record_count} records</span>
                            </p>
                            {source.diagnostics.length > 0 && (
                                <ul className="flex flex-col gap-0.5">
                                    {source.diagnostics.map((diagnostic, i) => (
                                        <li key={i} className="min-w-0 text-sm break-words text-muted-foreground">
                                            Line {diagnostic.line} · {diagnostic.code} · {diagnostic.message}
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </div>
                    ))}
                </div>
            )}
            {preview && preview.record_count > 0 && !accepted && (
                <div className="flex min-w-0 flex-col gap-2">
                    <p className="text-sm font-medium">
                        {preview.record_count} records → {preview.study_count} studies
                    </p>
                    <ul className="flex flex-col gap-1">
                        {preview.studies.map((study, i) => (
                            <li key={i} className="min-w-0 text-sm break-words text-muted-foreground">
                                {recordTitle(study.records[0]?.title)} — {study.records.length}{' '}
                                {study.records.length === 1 ? 'record' : 'records'} ({study.rule})
                                {study.records.length > 1 &&
                                    `: ${study.records.map((r) => recordTitle(r.title)).join(' · ')}`}
                            </li>
                        ))}
                    </ul>
                    <div>
                        <Button disabled={busy || disabled} onClick={() => void accept()}>
                            Accept corpus
                        </Button>
                    </div>
                </div>
            )}
            {preview && preview.record_count > 0 && accepted && (
                <ul className="flex flex-col gap-1">
                    {preview.studies.map((study, i) => (
                        <li key={i} className="min-w-0 text-sm break-words text-muted-foreground">
                            {recordTitle(study.records[0]?.title)} — {study.records.length}{' '}
                            {study.records.length === 1 ? 'record' : 'records'} ({study.rule})
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
