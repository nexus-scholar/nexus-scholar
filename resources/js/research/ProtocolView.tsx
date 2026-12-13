import type { RefObject } from 'react';

import type { Draft, Pending, Preview, Readback, Receipt } from './api';
import { decodeProtocol, fmt, text } from './format';
import ReadableProtocol from './ReadableProtocol';
import TechnicalDetails from './TechnicalDetails';
import { button, chip, panel, primary } from './ui';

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
                <section className={panel}>
                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">No draft selected</h2>
                    <p className="mt-2 text-zinc-600">Open a draft in Reviews, then review its protocol here.</p>
                    <button className={`${button} mt-3`} onClick={flow.onViewDraft}>
                        Go to Draft
                    </button>
                </section>
            )}
            {draft && !preview && !receipt && (
                <section className={panel}>
                    <h2
                        ref={heading}
                        tabIndex={-1}
                        className="text-base font-semibold tracking-tight text-zinc-950 outline-none"
                    >
                        Protocol preview
                    </h2>
                    <p className="mt-2 text-zinc-600">
                        No preview yet. Save the draft, then choose <strong>Review protocol</strong> in Draft to see the
                        server-compiled preview here before you confirm anything.
                    </p>
                    <p className="mt-2 text-sm text-zinc-600">
                        Saved revision {draft.revision}
                        {dirty ? ' · unsaved edits present — save first' : ''}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-2">
                        <button className={button} onClick={flow.onViewDraft}>
                            Go to Draft
                        </button>
                        <button
                            className={primary}
                            disabled={auditLocked || dirty || busy || !!pending || !!current}
                            onClick={flow.onPreview}
                        >
                            Review protocol
                        </button>
                    </div>
                </section>
            )}
            {draft && preview && !receipt && (
                <section className={`${panel} grid gap-5`} aria-labelledby="protocol-heading">
                    <div className="grid min-w-0 gap-2">
                        <p className="flex flex-wrap items-center gap-2">
                            <span className={`${chip} bg-amber-400/20 text-amber-800 ring-amber-600/20`}>
                                {preview.status || 'Planned, not run'}
                            </span>
                            <span className="text-sm text-zinc-600">
                                Preview expires at{' '}
                                {new Date(preview.expires_at).toLocaleTimeString([], {
                                    hour: 'numeric',
                                    minute: '2-digit',
                                })}
                            </span>
                        </p>
                        <h2
                            id="protocol-heading"
                            ref={heading}
                            tabIndex={-1}
                            className="min-w-0 max-w-[36ch] break-words font-serif text-[clamp(2rem,4vw,3.25rem)] leading-tight"
                        >
                            {flow.reviewTitle}
                        </h2>
                        <p className="text-sm text-zinc-600">Draft revision {preview.draft_revision}</p>
                    </div>
                    {previewStale && (
                        <div role="status" className="min-w-0 rounded-2xl bg-amber-50 p-5 ring-1 ring-amber-600/15">
                            <strong>This preview is out of date.</strong>
                            <p className="mt-1">
                                It was made from revision {preview.draft_revision}
                                {dirty
                                    ? ' and you have unsaved edits'
                                    : `, but the saved draft is now revision ${draft.revision}`}
                                . Preview the latest saved revision before confirming.
                            </p>
                            <button className={`${button} mt-2`} onClick={flow.onViewDraft}>
                                Back to Draft
                            </button>
                            <button
                                className={`${primary} ml-2 mt-2`}
                                disabled={auditLocked || dirty || busy || !!pending || !!current}
                                onClick={flow.onPreview}
                            >
                                Preview latest revision
                            </button>
                            {dirty && <span className="ml-2 text-sm">Save your edits first, then preview again.</span>}
                        </div>
                    )}
                    {previewDoc ? (
                        <ReadableProtocol
                            doc={previewDoc}
                            languageOrigin={preview.effective?.[0]?.origin}
                            languageLabel={preview.effective?.[0]?.label}
                        />
                    ) : (
                        <p role="alert" className="text-red-700">
                            The readable protocol could not be prepared from this preview. The exact bytes remain in
                            Technical details below.
                        </p>
                    )}
                    {querySummary && (
                        <section className="grid min-w-0 gap-2">
                            <h3 className="text-base font-semibold tracking-tight text-zinc-950">Query summary</h3>
                            <p className="min-w-0 break-words rounded-lg bg-zinc-50 p-3 font-mono text-sm">
                                {querySummary}
                            </p>
                        </section>
                    )}
                    {(preview.warnings ?? []).length > 0 && (
                        <section className="grid min-w-0 gap-2">
                            <h3 className="text-base font-semibold tracking-tight text-zinc-950">Warnings</h3>
                            <ul className="grid gap-1">
                                {preview.warnings.map((w, i) => (
                                    <li
                                        key={i}
                                        role="status"
                                        className="min-w-0 break-words rounded-xl bg-amber-50 p-3.5 text-sm ring-1 ring-amber-600/15"
                                    >
                                        {w}
                                    </li>
                                ))}
                            </ul>
                        </section>
                    )}
                    <section className="grid min-w-0 gap-3 border-t border-zinc-950/[0.06] pt-4">
                        <h3 className="text-base font-semibold tracking-tight text-zinc-950">Confirm this protocol</h3>
                        <p className="text-sm text-zinc-600">
                            Confirming creates the immutable protocol version 1. It does not run a search.
                        </p>
                        {(preview.required_acknowledgments ?? []).map((code) => (
                            <label key={code} className="flex min-w-0 gap-2">
                                <input
                                    type="checkbox"
                                    className="mt-0.5 size-4 shrink-0 accent-zinc-900"
                                    disabled={busy || !!pending || previewStale}
                                    checked={acks.includes(code)}
                                    onChange={(e) => flow.onAck(code, e.target.checked)}
                                />
                                <span className="min-w-0">{ackLabels[code] ?? `I acknowledge ${code}`}</span>
                            </label>
                        ))}
                        <div>
                            <button
                                className={primary}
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
                            </button>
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
                </section>
            )}
            {draft && receipt && (
                <section className={`${panel} grid gap-5`} aria-labelledby="protocol-heading">
                    <div className="grid min-w-0 gap-2">
                        <p className="flex flex-wrap items-center gap-2">
                            <span className={`${chip} bg-emerald-500/10 text-emerald-700 ring-emerald-600/20`}>
                                ✓ Approved
                            </span>
                            <span className={`${chip} bg-amber-400/20 text-amber-800 ring-amber-600/20`}>
                                {readback?.status || 'Planned, not run'}
                            </span>
                        </p>
                        <h2
                            id="protocol-heading"
                            ref={heading}
                            tabIndex={-1}
                            className="min-w-0 max-w-[36ch] break-words font-serif text-[clamp(2rem,4vw,3.25rem)] leading-tight"
                        >
                            {flow.reviewTitle}
                        </h2>
                        <p className="text-sm text-zinc-600">
                            Protocol version {receipt.protocol_version} · Draft revision{' '}
                            {text(receipt.draft_revision ?? draft.revision)}
                        </p>
                    </div>
                    {readbackDoc ? (
                        <ReadableProtocol
                            doc={readbackDoc}
                            languageOrigin={readback?.receipt ? flow.snapshotLanguageOrigin : undefined}
                        />
                    ) : readback ? (
                        <p role="alert" className="text-red-700">
                            The readable protocol could not be prepared from the stored bytes. The exact bytes remain in
                            Technical details below.
                        </p>
                    ) : (
                        <div>
                            <p className="text-zinc-600">Loading the stored protocol…</p>
                            <button className={`${button} mt-2`} onClick={() => flow.onRetryReadback(receipt)}>
                                Retry read-back
                            </button>
                        </div>
                    )}
                    <section className="flex min-w-0 flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4">
                        <div>
                            <h3 className="text-base font-semibold text-zinc-950">Approval recorded</h3>
                            <p className="mt-1 text-sm text-zinc-600">
                                View the approval event in the workspace history.
                            </p>
                        </div>
                        <div className="flex flex-wrap gap-2">
                            <button type="button" className={button} onClick={flow.onViewAudit}>
                                View audit history
                            </button>
                            <button type="button" className={primary} onClick={flow.onViewCorpus}>
                                Open corpus
                            </button>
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
                </section>
            )}
        </>
    );
}
