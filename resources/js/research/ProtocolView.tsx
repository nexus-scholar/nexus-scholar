import type { RefObject } from 'react';
import { Pencil, RefreshCw } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button, buttonVariants } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldLabel } from '@/components/ui/field';
import { Spinner } from '@/components/ui/spinner';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';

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

type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'outline';

function IconAction({ label, icon: Icon, onClick }: { label: string; icon: LucideIcon; onClick: () => void }) {
    return (
        <Tooltip>
            <TooltipTrigger
                type="button"
                aria-label={label}
                className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
                onClick={onClick}
            >
                <Icon aria-hidden="true" />
            </TooltipTrigger>
            <TooltipContent>{label}</TooltipContent>
        </Tooltip>
    );
}

function statusBadge(
    approved: boolean,
    readback: Readback | null,
    readbackDoc: Record<string, unknown> | null,
): { label: string; variant: BadgeVariant } {
    if (!approved) return { label: 'Preview', variant: 'secondary' };
    if (readback && !readbackDoc) return { label: 'Read-back failed', variant: 'destructive' };
    return { label: '✓ Approved', variant: 'default' };
}

function confirmHint({
    auditLocked,
    previewStale,
    dirty,
    busy,
    pending,
    current,
    draft,
    ackCount,
    requiredCount,
}: {
    auditLocked: boolean;
    previewStale: boolean;
    dirty: boolean;
    busy: boolean;
    pending: Pending | null;
    current: Draft | null;
    draft: Draft;
    ackCount: number;
    requiredCount: number;
}): string {
    if (auditLocked) return 'Blocked by the audit integrity lock.';
    if (previewStale) return 'Preview the latest saved revision before confirming.';
    if (dirty) return 'Save your edits before confirming.';
    if (busy || pending) return 'A request is in progress.';
    if (current) return 'Resolve the draft conflict in Inception first.';
    if (draft.state !== 'draft' || draft.review_id) return 'This draft is already confirmed.';
    if (ackCount !== requiredCount) return 'Acknowledge the statement above to enable confirmation.';
    return '';
}

function WarningList({ warnings }: { warnings: string[] }) {
    return (
        <Alert role="status" className="border-amber-400/60 bg-amber-50 text-amber-950">
            <AlertTitle>Warnings</AlertTitle>
            <AlertDescription className="text-amber-900">
                <ul className="list-disc space-y-1 pl-5">
                    {warnings.map((warning, i) => (
                        <li key={i} className="break-words">
                            {warning}
                        </li>
                    ))}
                </ul>
            </AlertDescription>
        </Alert>
    );
}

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
    const approved = !!receipt;
    const previewDoc = preview ? decodeProtocol(preview.canonical_bytes) : null;
    const readbackDoc = readback ? decodeProtocol(readback.canonical_bytes) : null;
    const querySummary = preview?.search_plan?.query_summary;
    const warnings = preview?.warnings ?? [];
    const requiredAcks = preview?.required_acknowledgments ?? [];
    const status = statusBadge(approved, readback, readbackDoc);
    const hint =
        preview && draft
            ? confirmHint({
                  auditLocked,
                  previewStale,
                  dirty,
                  busy,
                  pending,
                  current,
                  draft,
                  ackCount: acks.length,
                  requiredCount: requiredAcks.length,
              })
            : '';

    return (
        <TooltipProvider>
            <div className="flex min-w-0 flex-col gap-4">
                {!draft && (
                    <Card size="sm">
                        <CardHeader>
                            <CardTitle role="heading" aria-level={2}>
                                No draft selected
                            </CardTitle>
                            <CardDescription>Open a draft in Reviews, then review its protocol here.</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <Button variant="outline" size="sm" onClick={flow.onViewDraft}>
                                Go to Draft
                            </Button>
                        </CardContent>
                    </Card>
                )}
                {draft && !preview && !receipt && (
                    <Card size="sm">
                        <CardHeader>
                            <h2
                                ref={heading}
                                tabIndex={-1}
                                className="font-heading text-lg leading-snug font-medium outline-none"
                            >
                                Protocol preview
                            </h2>
                            <CardDescription>
                                No preview yet. Save the draft, then choose <strong>Review protocol</strong> in Draft to
                                see the server-compiled preview here before you confirm anything.
                            </CardDescription>
                            <CardDescription>
                                Saved revision {draft.revision}
                                {dirty ? ' · unsaved edits present - save first' : ''}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-2">
                            <Button variant="outline" size="sm" onClick={flow.onViewDraft}>
                                Go to Draft
                            </Button>
                            <Button
                                size="sm"
                                disabled={auditLocked || dirty || busy || !!pending || !!current}
                                onClick={flow.onPreview}
                            >
                                Review protocol
                            </Button>
                        </CardContent>
                    </Card>
                )}
                {draft && (preview || receipt) && (
                    <Card aria-labelledby="protocol-heading" className="overflow-visible">
                        <CardHeader className="gap-2 border-b border-border/70 pb-4">
                            <div className="flex min-w-0 flex-wrap items-center gap-2">
                                <Badge variant={status.variant}>{status.label}</Badge>
                                {!approved && preview && (
                                    <>
                                        <Badge variant="outline" className="font-normal">
                                            Revision {preview.draft_revision}
                                        </Badge>
                                        <span className="text-xs text-muted-foreground">
                                            Expires{' '}
                                            {new Date(preview.expires_at).toLocaleTimeString([], {
                                                hour: 'numeric',
                                                minute: '2-digit',
                                            })}
                                        </span>
                                    </>
                                )}
                                {approved && receipt && (
                                    <>
                                        <Badge variant="outline" className="font-normal">
                                            Protocol version {receipt.protocol_version}
                                        </Badge>
                                        <span className="text-xs text-muted-foreground">
                                            Draft revision {text(receipt.draft_revision ?? draft.revision)}
                                        </span>
                                    </>
                                )}
                                <span className="ml-auto">
                                    <IconAction label="Go to Draft" icon={Pencil} onClick={flow.onViewDraft} />
                                </span>
                            </div>
                            <h2
                                id="protocol-heading"
                                ref={heading}
                                tabIndex={-1}
                                className="min-w-0 break-words font-serif text-xl leading-tight outline-none sm:text-2xl"
                            >
                                {flow.reviewTitle}
                            </h2>
                        </CardHeader>
                        <CardContent className="flex min-w-0 flex-col gap-5 pt-1">
                            {previewStale && preview && (
                                <Alert className="border-amber-400/60 bg-amber-50 text-amber-950">
                                    <AlertTitle>This preview is out of date.</AlertTitle>
                                    <AlertDescription className="text-amber-900">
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
                            <div className="grid min-w-0 gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(280px,320px)] lg:items-start">
                                <div className="flex min-w-0 flex-col gap-6">
                                    {approved ? (
                                        readbackDoc ? (
                                            <ReadableProtocol
                                                doc={readbackDoc}
                                                languageOrigin={
                                                    readback?.receipt ? flow.snapshotLanguageOrigin : undefined
                                                }
                                            />
                                        ) : readback ? (
                                            <Alert variant="destructive">
                                                <AlertTitle>Read-back unavailable</AlertTitle>
                                                <AlertDescription>
                                                    The readable protocol could not be prepared from the stored bytes.
                                                    The exact bytes remain in Technical details.
                                                </AlertDescription>
                                            </Alert>
                                        ) : (
                                            <p className="flex items-center gap-2 rounded-xl bg-muted/50 p-4 text-sm text-muted-foreground">
                                                <Spinner />
                                                Loading the stored protocol…
                                            </p>
                                        )
                                    ) : previewDoc ? (
                                        <ReadableProtocol
                                            doc={previewDoc}
                                            languageOrigin={preview?.effective?.[0]?.origin}
                                            languageLabel={preview?.effective?.[0]?.label}
                                        />
                                    ) : (
                                        <Alert variant="destructive">
                                            <AlertTitle>Preview unavailable</AlertTitle>
                                            <AlertDescription>
                                                The readable protocol could not be prepared from this preview. The exact
                                                bytes remain in Technical details.
                                            </AlertDescription>
                                        </Alert>
                                    )}
                                    {!approved && querySummary && (
                                        <section className="flex min-w-0 flex-col gap-2">
                                            <h3 className="font-semibold tracking-tight">Query summary</h3>
                                            <p className="min-w-0 rounded-lg bg-muted/50 p-3 font-mono text-xs leading-relaxed break-words sm:text-sm">
                                                {querySummary}
                                            </p>
                                        </section>
                                    )}
                                    {!approved && warnings.length > 0 && <WarningList warnings={warnings} />}
                                </div>
                                <aside
                                    aria-label={approved ? 'Protocol approval and details' : 'Protocol confirmation'}
                                    className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-28 lg:self-start"
                                >
                                    {approved && receipt ? (
                                        <section
                                            aria-labelledby="approved-heading"
                                            className="flex flex-col gap-3 rounded-xl border border-border bg-muted/30 p-4"
                                        >
                                            <h3 id="approved-heading" className="font-serif text-lg leading-snug">
                                                Approval recorded
                                            </h3>
                                            <p className="text-sm text-muted-foreground">
                                                View the approval event in the workspace history.
                                            </p>
                                            <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm">
                                                {readback ? (
                                                    <Badge variant="secondary" className="font-normal">
                                                        {readback.status || 'Read back'}
                                                    </Badge>
                                                ) : (
                                                    <>
                                                        <Spinner />
                                                        <span className="text-muted-foreground">
                                                            Reading back the stored protocol…
                                                        </span>
                                                        <IconAction
                                                            label="Retry read-back"
                                                            icon={RefreshCw}
                                                            onClick={() => flow.onRetryReadback(receipt)}
                                                        />
                                                    </>
                                                )}
                                            </div>
                                            <div className="flex flex-wrap gap-2">
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={flow.onViewAudit}
                                                >
                                                    View audit history
                                                </Button>
                                                <Button type="button" size="sm" onClick={flow.onViewCorpus}>
                                                    Open corpus
                                                </Button>
                                            </div>
                                        </section>
                                    ) : (
                                        preview && (
                                            <section
                                                aria-labelledby="confirm-heading"
                                                className="flex flex-col gap-3 rounded-xl border border-border bg-muted/30 p-4"
                                            >
                                                <h3 id="confirm-heading" className="font-serif text-lg leading-snug">
                                                    Confirm this protocol
                                                </h3>
                                                <p className="text-sm text-muted-foreground">
                                                    Confirming creates the immutable protocol version 1. It does not run
                                                    a search.
                                                </p>
                                                {requiredAcks.map((code) => (
                                                    <Field
                                                        key={code}
                                                        orientation="horizontal"
                                                        className="items-start gap-3 rounded-lg border border-border bg-background p-3 transition-colors has-data-checked:border-primary/40 has-data-checked:bg-primary/5"
                                                    >
                                                        <Checkbox
                                                            id={`ack-${code}`}
                                                            className="mt-0.5"
                                                            disabled={busy || !!pending || previewStale}
                                                            checked={acks.includes(code)}
                                                            onCheckedChange={(checked) => flow.onAck(code, checked)}
                                                        />
                                                        <FieldLabel
                                                            htmlFor={`ack-${code}`}
                                                            className="min-w-0 font-normal leading-snug"
                                                        >
                                                            {ackLabels[code] ?? `I acknowledge ${code}`}
                                                        </FieldLabel>
                                                    </Field>
                                                ))}
                                                <Button
                                                    className="w-full"
                                                    disabled={
                                                        auditLocked ||
                                                        previewStale ||
                                                        dirty ||
                                                        busy ||
                                                        !!pending ||
                                                        !!current ||
                                                        draft.state !== 'draft' ||
                                                        !!draft.review_id ||
                                                        acks.length !== requiredAcks.length
                                                    }
                                                    onClick={flow.onConfirm}
                                                >
                                                    Confirm immutable protocol
                                                </Button>
                                                {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
                                            </section>
                                        )
                                    )}
                                    {approved ? (
                                        <TechnicalDetails
                                            bytes={readback?.canonical_bytes}
                                            bytesLabel="Canonical protocol bytes (base64)"
                                            rows={[
                                                {
                                                    key: 'fingerprint',
                                                    label: 'Fingerprint',
                                                    value: readback?.fingerprint ?? text(receipt?.fingerprint ?? ''),
                                                },
                                                {
                                                    key: 'encoding',
                                                    label: 'Encoding profile',
                                                    value:
                                                        readback?.encoding_profile ??
                                                        text(receipt?.encoding_profile ?? '—'),
                                                },
                                                {
                                                    key: 'preview',
                                                    label: 'Preview ID',
                                                    value: text(receipt?.preview_id ?? '—'),
                                                },
                                                {
                                                    key: 'draftdigest',
                                                    label: 'Draft digest',
                                                    value: text(receipt?.draft_digest ?? '—'),
                                                },
                                                {
                                                    key: 'review',
                                                    label: 'Review ID',
                                                    value: text(receipt?.review_id ?? '—'),
                                                },
                                                {
                                                    key: 'event',
                                                    label: 'Event ID',
                                                    value: text(receipt?.event_id ?? '—'),
                                                },
                                                {
                                                    key: 'receipt',
                                                    label: 'Receipt ID',
                                                    value: text(receipt?.receipt_id ?? '—'),
                                                },
                                                {
                                                    key: 'actor',
                                                    label: 'Approving actor ID',
                                                    value: text(receipt?.actor_id ?? '—'),
                                                },
                                                {
                                                    key: 'acks',
                                                    label: 'Acknowledgment codes',
                                                    value: fmt(receipt?.acknowledgments),
                                                },
                                                {
                                                    key: 'readback',
                                                    label: 'Read-back status',
                                                    value: text(readback?.status ?? 'Not read back'),
                                                },
                                            ]}
                                        />
                                    ) : (
                                        preview && (
                                            <TechnicalDetails
                                                bytes={preview.canonical_bytes}
                                                bytesLabel="Canonical protocol bytes (base64)"
                                                rows={[
                                                    {
                                                        key: 'fingerprint',
                                                        label: 'Fingerprint',
                                                        value: preview.fingerprint,
                                                    },
                                                    { key: 'preview', label: 'Preview ID', value: preview.preview_id },
                                                    {
                                                        key: 'encoding',
                                                        label: 'Encoding profile',
                                                        value: preview.encoding_profile ?? '—',
                                                    },
                                                    {
                                                        key: 'revision',
                                                        label: 'Draft revision',
                                                        value: text(preview.draft_revision),
                                                    },
                                                    {
                                                        key: 'template',
                                                        label: 'Template',
                                                        value:
                                                            `${preview.template_id ?? ''} ${preview.template_version ?? ''}`.trim() ||
                                                            '—',
                                                    },
                                                    {
                                                        key: 'compiler',
                                                        label: 'Compiler',
                                                        value: preview.compiler_version ?? '—',
                                                    },
                                                    { key: 'expires', label: 'Expires', value: preview.expires_at },
                                                    {
                                                        key: 'status',
                                                        label: 'Preview status',
                                                        value: preview.status || '—',
                                                    },
                                                ]}
                                            />
                                        )
                                    )}
                                </aside>
                            </div>
                        </CardContent>
                    </Card>
                )}
            </div>
        </TooltipProvider>
    );
}
