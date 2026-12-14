import { useState } from 'react';
import { Check, ChevronDown, Copy, Download } from 'lucide-react';

import { buttonVariants } from '@/components/ui/button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';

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
    async function writeClipboard(value: string) {
        try {
            await navigator.clipboard.writeText(value);
        } catch {
            const area = document.createElement('textarea');
            area.value = value;
            document.body.appendChild(area);
            area.select();
            document.execCommand('copy');
            area.remove();
        }
    }
    async function copy(key: string, value: string) {
        await writeClipboard(value);
        setCopied(key);
        window.setTimeout(() => setCopied((c) => (c === key ? '' : c)), 2000);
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
    function copyAction(key: string, value: string, label: string) {
        const done = copied === key;
        return (
            <Tooltip>
                <TooltipTrigger
                    type="button"
                    aria-label={done ? `${label} copied` : label}
                    className={buttonVariants({ variant: 'ghost', size: 'icon-xs' })}
                    onClick={() => void copy(key, value)}
                >
                    {done ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
                </TooltipTrigger>
                <TooltipContent>{done ? 'Copied' : label}</TooltipContent>
            </Tooltip>
        );
    }
    return (
        <details className="group min-w-0 rounded-xl border border-border bg-card text-sm">
            <summary className="flex cursor-pointer list-none items-center gap-2 rounded-xl px-3 py-2.5 font-medium select-none hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none [&::-webkit-details-marker]:hidden">
                Technical details
                <ChevronDown
                    aria-hidden="true"
                    className="ml-auto size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
                />
            </summary>
            <div className="grid min-w-0 gap-4 border-t border-border px-3 py-3">
                <dl className="grid min-w-0 gap-3">
                    {rows.map((row) => (
                        <div key={row.key} className="grid min-w-0 gap-0.5">
                            <dt className="flex min-w-0 items-center gap-1 text-xs font-medium text-muted-foreground">
                                <span className="min-w-0 break-words">{row.label}</span>
                                <span className="ml-auto shrink-0">
                                    {copyAction(row.key, row.value, `Copy ${row.label}`)}
                                </span>
                            </dt>
                            <dd className="min-w-0 font-mono text-[11px] leading-relaxed break-all text-foreground/90">
                                {row.value}
                            </dd>
                        </div>
                    ))}
                </dl>
                {bytes && (
                    <div className="grid min-w-0 gap-2 border-t border-border pt-3">
                        <div className="flex min-w-0 items-center gap-1">
                            <span className="min-w-0 text-xs font-medium text-muted-foreground">{bytesLabel}</span>
                            <span className="ml-auto flex shrink-0 items-center gap-0.5">
                                {copyAction('bytes', bytes, 'Copy canonical bytes')}
                                <Tooltip>
                                    <TooltipTrigger
                                        type="button"
                                        aria-label="Download canonical bytes"
                                        className={buttonVariants({ variant: 'ghost', size: 'icon-xs' })}
                                        onClick={downloadBytes}
                                    >
                                        <Download aria-hidden="true" />
                                    </TooltipTrigger>
                                    <TooltipContent>Download canonical bytes</TooltipContent>
                                </Tooltip>
                            </span>
                        </div>
                        <pre className="max-h-56 min-w-0 overflow-auto rounded-lg bg-muted/60 p-2 font-mono text-[10px] leading-relaxed break-all whitespace-pre-wrap">
                            {bytes}
                        </pre>
                    </div>
                )}
            </div>
        </details>
    );
}
