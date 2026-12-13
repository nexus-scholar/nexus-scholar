import type { RefObject } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldLabel } from '@/components/ui/field';
import { Separator } from '@/components/ui/separator';

import type { Draft, Pending, Preview, Readback, Receipt } from './api';
import { decodeProtocol, fmt, text } from './format';
import ReadableProtocol from './ReadableProtocol';
import TechnicalDetails from './TechnicalDetails';

const ackLabels: Record<string, string> = {
    IMMUTABLE_PROTOCOL_V1: 'I understand that confirming locks this protocol as version 1',
};

export type ProtocolFlow = {
    workspace: string;
    draft: Draft | null;
    preview: Preview | null;
    receipt: Receipt | null;
    readback: Readback | null;
    acks: string[];
    dirty: boolean;
    busy: boolean;
    pending: Pending | null;
    auditLocked: boolean;
    current: Draft | null;
    previewStale: boolean;
    reviewTitle: string;
    snapshotLanguageOrigin: string;
    heading: RefObject<HTMLHeadingElement | null>;
    onAck: (code: string, checked: boolean) => void;
    onPreview: () => void;
    onConfirm: () => void;
    onRetryReadback: (receipt: Receipt) => void;
    onViewAudit: () => void;
    onViewCorpus: () => void;
    onViewDraft: () => void;
};

export default function ProtocolView({ flow }: { flow: ProtocolFlow }) {
    const {
        draft,
        preview,
        receipt,
        readback,
        acks,
        dirty,
        busy,
        pending,
        auditLocked,
        current,
        previewStale,
        heading,
    } = flow;
    const previewDoc = preview ? decodeProtocol(preview.canonical_bytes) : null;
    const readbackDoc = readback ? decodeProtocol(readback.canonical_bytes) : null;
    const querySummary = preview?.search_plan?.query_summary;

    return (
        <>
            {!draft && (
                <Card>
                    <CardHeader>
                        <CardTitle role="heading" aria-level={2}>
                            No draft selected
                        </CardTitle>
                        <CardDescription>Open a draft in Reviews, then review its protocol here.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Button variant="outline" onClick={flow.onViewDraft}>
                            Go to Draft
                        </Button>
                    </CardContent>
                </Card>
            )}
            {draft && !preview && !receipt && (
                <Card>
                    <CardHeader>
                        <h2
                            ref={heading}
                            tabIndex={-1}
                            className="font-heading text-lg leading-snug font-medium outline-none"
                        >
                            Protocol preview
                        </h2>
                        <CardDescription>
                            No preview yet. Save the draft, then choose <strong>Review protocol</strong> in Draft to see
                            the server-compiled preview here before you confirm anything.
                        </CardDescription>
                        <CardDescription>
                            Saved revision {draft.revision}
                            {dirty ? ' · unsaved edits present - save first' : ''}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-wrap gap-2">
                        <Button variant="outline" onClick={flow.onViewDraft}>
                            Go to Draft
                        </Button>
                        <Button
                            disabled={auditLocked || dirty || busy || !!pending || !!current}
                            onClick={flow.onPreview}
                        >
                            Review protocol
                        </Button>
                    </CardContent>
                </Card>
            )}
            {draft && preview && !receipt && (
                <Card aria-labelledby="protocol-heading">
                    <CardHeader>
                        <div className="flex flex-wrap items-center gap-2">
                            <Badge variant="secondary">{preview.status || 'Planned, not run'}</Badge>
                            <span className="text-sm text-muted-foreground">
                                Preview expires at{' '}
                                {new Date(preview.expires_at).toLocaleTimeString([], {
                                    hour: 'numeric',
                                    minute: '2-digit',
                                })}
                            </span>
                        </div>
                        <h2
                            id="protocol-heading"
                            ref={heading}
                            tabIndex={-1}
                            className="min-w-0 max-w-[36ch] break-words font-serif text-[clamp(2rem,4vw,3.25rem)] leading-tight outline-none"
                        >
                            {flow.reviewTitle}
                        </h2>
                        <CardDescription>Draft revision {preview.draft_revision}</CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-col gap-5">
                        {previewStale && (
                            <Alert>
                                <AlertTitle>This preview is out of date.</AlertTitle>
                                <AlertDescription>
                                    It was made from revision {preview.draft_revision}
                                    {dirty
                                        ? ' and you have unsaved edits'
                                        : `, but the saved draft is now revision ${draft.revision}`}
                                    . Preview the latest saved revision before confirming.
                                </AlertDescription>
                                <div className="mt-2 flex flex-wrap items-center gap-2">
                                    <Button variant="outline" size="sm" onClick={flow.onViewDraft}>
                                        Back to Draft
                                    </Button>
                                    <Button
                                        size="sm"
                                        disabled={auditLocked || dirty || busy || !!pending || !!current}
                                        onClick={flow.onPreview}
                                    >
                                        Preview latest revision
                                    </Button>
                                    {dirty && (
                                        <span className="text-sm">Save your edits first, then preview again.</span>
                                    )}
                                </div>
                            </Alert>
                        )}
                        {previewDoc ? (
                            <ReadableProtocol
                                doc={previewDoc}
                                languageOrigin={preview.effective?.[0]?.origin}
                                languageLabel={preview.effective?.[0]?.label}
                            />
                        ) : (
                            <Alert variant="destructive">
                                <AlertDescription>
                                    The readable protocol could not be prepared from this preview. The exact bytes
                                    remain in Technical details below.
                                </AlertDescription>
                            </Alert>
                        )}
                        {querySummary && (
                            <section className="flex min-w-0 flex-col gap-2">
                                <h3 className="font-semibold tracking-tight">Query summary</h3>
                                <p className="min-w-0 rounded-lg bg-muted/50 p-3 font-mono text-sm break-words">
                                    {querySummary}
                                </p>
                            </section>
                        )}
                        {(preview.warnings ?? []).length > 0 && (
                            <section className="flex min-w-0 flex-col gap-2">
                                <h3 className="font-semibold tracking-tight">Warnings</h3>
                                <div className="flex flex-col gap-1">
                                    {preview.warnings.map((w, i) => (
                                        <Alert key={i} role="status">
                                            <AlertDescription className="break-words">{w}</AlertDescription>
                                        </Alert>
                                    ))}
                                </div>
                            </section>
                        )}
                        <Separator />
                        <section className="flex flex-col gap-3">
                            <h3 className="font-semibold tracking-tight">Confirm this protocol</h3>
                            <p className="text-sm text-muted-foreground">
                                Confirming creates the immutable protocol version 1. It does not run a search.
                            </p>
                            {(preview.required_acknowledgments ?? []).map((code) => (
                                <Field key={code} orientation="horizontal" className="items-start">
                                    <Checkbox
                                        id={`ack-${code}`}
                                        disabled={busy || !!pending || previewStale}
                                        checked={acks.includes(code)}
                                        onCheckedChange={(checked) => flow.onAck(code, checked)}
                                    />
                                    <FieldLabel htmlFor={`ack-${code}`} className="font-normal">
                                        {ackLabels[code] ?? `I acknowledge ${code}`}
                                    </FieldLabel>
                                </Field>
                            ))}
                            <div>
                                <Button
                                    disabled={
                                        auditLocked ||
                                        previewStale ||
                                        dirty ||
                                        busy ||
                                        !!pending ||
                                        !!current ||
                                        draft.state !== 'draft' ||
                                        !!draft.review_id ||
                                        acks.length !== (preview.required_acknowledgments ?? []).length
                                    }
                                    onClick={flow.onConfirm}
                                >
                                    Confirm immutable protocol
                                </Button>
                            </div>
                        </section>
                        <TechnicalDetails
                            bytes={preview.canonical_bytes}
                            bytesLabel="Canonical protocol bytes (base64)"
                            rows={[
                                { key: 'fingerprint', label: 'Fingerprint', value: preview.fingerprint },
                                { key: 'preview', label: 'Preview ID', value: preview.preview_id },
                                { key: 'encoding', label: 'Encoding profile', value: preview.encoding_profile ?? '—' },
                                { key: 'revision', label: 'Draft revision', value: text(preview.draft_revision) },
                                {
                                    key: 'template',
                                    label: 'Template',
                                    value: `${preview.template_id ?? ''} ${preview.template_version ?? ''}`.trim() || '—',
                                },
                                { key: 'compiler', label: 'Compiler', value: preview.compiler_version ?? '—' },
                                { key: 'expires', label: 'Expires', value: preview.expires_at },
                            ]}
                        />
                    </CardContent>
                </Card>
            )}
            {draft && receipt && (
                <Card aria-labelledby="protocol-heading">
                    <CardHeader>
                        <div className="flex flex-wrap items-center gap-2">
                            <Badge>✓ Approved</Badge>
                            <Badge variant="secondary">{readback?.status || 'Planned, not run'}</Badge>
                        </div>
                        <h2
                            id="protocol-heading"
                            ref={heading}
                            tabIndex={-1}
                            className="min-w-0 max-w-[36ch] break-words font-serif text-[clamp(2rem,4vw,3.25rem)] leading-tight outline-none"
                        >
                            {flow.reviewTitle}
                        </h2>
                        <CardDescription>
                            Protocol version {receipt.protocol_version} · Draft revision{' '}
                            {text(receipt.draft_revision ?? draft.revision)}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-col gap-5">
                        {readbackDoc ? (
                            <ReadableProtocol
                                doc={readbackDoc}
                                languageOrigin={readback?.receipt ? flow.snapshotLanguageOrigin : undefined}
                            />
                        ) : readback ? (
                            <Alert variant="destructive">
                                <AlertDescription>
                                    The readable protocol could not be prepared from the stored bytes. The exact bytes
                                    remain in Technical details below.
                                </AlertDescription>
                            </Alert>
                        ) : (
                            <div className="flex flex-col items-start gap-2">
                                <p className="text-muted-foreground">Loading the stored protocol…</p>
                                <Button variant="outline" size="sm" onClick={() => flow.onRetryReadback(receipt)}>
                                    Retry read-back
                                </Button>
                            </div>
                        )}
                        <Separator />
                        <section className="flex min-w-0 flex-wrap items-center justify-between gap-3">
                            <div>
                                <h3 className="font-semibold">Approval recorded</h3>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    View the approval event in the workspace history.
                                </p>
                            </div>
                            <div className="flex flex-wrap gap-2">
                                <Button type="button" variant="outline" onClick={flow.onViewAudit}>
                                    View audit history
                                </Button>
                                <Button type="button" onClick={flow.onViewCorpus}>
                                    Open corpus
                                </Button>
                            </div>
                        </section>
                        <TechnicalDetails
                            bytes={readback?.canonical_bytes}
                            bytesLabel="Canonical protocol bytes (base64)"
                            rows={[
                                {
                                    key: 'fingerprint',
                                    label: 'Fingerprint',
                                    value: readback?.fingerprint ?? text(receipt.fingerprint ?? ''),
                                },
                                {
                                    key: 'encoding',
                                    label: 'Encoding profile',
                                    value: readback?.encoding_profile ?? text(receipt.encoding_profile ?? '—'),
                                },
                                { key: 'preview', label: 'Preview ID', value: text(receipt.preview_id ?? '—') },
                                { key: 'draftdigest', label: 'Draft digest', value: text(receipt.draft_digest ?? '—') },
                                { key: 'review', label: 'Review ID', value: text(receipt.review_id ?? '—') },
                                { key: 'event', label: 'Event ID', value: text(receipt.event_id ?? '—') },
                                { key: 'receipt', label: 'Receipt ID', value: text(receipt.receipt_id ?? '—') },
                                { key: 'actor', label: 'Approving actor ID', value: text(receipt.actor_id ?? '—') },
                                { key: 'acks', label: 'Acknowledgment codes', value: fmt(receipt.acknowledgments) },
                            ]}
                        />
                    </CardContent>
                </Card>
            )}
        </>
    );
}
