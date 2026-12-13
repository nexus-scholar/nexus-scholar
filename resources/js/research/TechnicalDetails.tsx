import { useState } from 'react';

import { Button } from '@/components/ui/button';

export type DetailRow = { key: string; label: string; value: string };

export default function TechnicalDetails({
    rows,
    bytes,
    bytesLabel,
}: {
    rows: DetailRow[];
    bytes?: string;
    bytesLabel: string;
}) {
    const [copied, setCopied] = useState('');
    async function copy(row: DetailRow) {
        try {
            await navigator.clipboard.writeText(row.value);
        } catch {
            const area = document.createElement('textarea');
            area.value = row.value;
            document.body.appendChild(area);
            area.select();
            document.execCommand('copy');
            area.remove();
        }
        setCopied(row.key);
        window.setTimeout(() => setCopied((c) => (c === row.key ? '' : c)), 2000);
    }
    function downloadBytes() {
        if (!bytes) return;
        const url = URL.createObjectURL(new Blob([bytes], { type: 'text/plain;charset=utf-8' }));
        const link = document.createElement('a');
        link.href = url;
        link.download = 'protocol-v1-canonical-bytes.b64.txt';
        link.click();
        URL.revokeObjectURL(url);
    }
    return (
        <details className="min-w-0 rounded-xl bg-muted/50 p-4">
            <summary className="cursor-pointer font-semibold">Technical details</summary>
            <div className="mt-4 grid min-w-0 gap-4">
                <dl className="grid min-w-0 gap-3">
                    {rows.map((row) => (
                        <div
                            key={row.key}
                            className="grid min-w-0 gap-1 sm:grid-cols-[180px_minmax(0,1fr)_auto] sm:items-start"
                        >
                            <dt className="text-sm font-medium text-muted-foreground">{row.label}</dt>
                            <dd className="min-w-0 font-mono text-xs leading-relaxed break-all">{row.value}</dd>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => void copy(row)}
                                aria-label={`Copy ${row.label}`}
                            >
                                {copied === row.key ? 'Copied' : 'Copy'}
                            </Button>
                        </div>
                    ))}
                </dl>
                {bytes && (
                    <div className="grid min-w-0 gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-medium text-muted-foreground">{bytesLabel}</span>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => void copy({ key: 'bytes', label: bytesLabel, value: bytes })}
                            >
                                {copied === 'bytes' ? 'Copied' : 'Copy canonical bytes'}
                            </Button>
                            <Button type="button" variant="outline" size="sm" onClick={downloadBytes}>
                                Download canonical bytes
                            </Button>
                        </div>
                        <pre className="max-h-64 min-w-0 overflow-auto rounded bg-background p-3 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-all">
                            {bytes}
                        </pre>
                    </div>
                )}
            </div>
        </details>
    );
}
