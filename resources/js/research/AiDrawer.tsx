import { useEffect, useRef } from 'react';
import type { ReactNode, RefObject } from 'react';

import { Button } from '@/components/ui/button';

/**
 * Right slide-over used by the Inception AI panel. The panel stays mounted
 * while closed so an in-flight assistance run keeps its state, and focus moves
 * into the panel on open and back to the trigger on close. `active` is false
 * while the Inception view is hidden: the drawer keeps its open state, but the
 * body scroll lock, Escape handling and focus leave the hidden view alone.
 */
export default function AiDrawer({
    open,
    active,
    onClose,
    trigger,
    children,
}: {
    open: boolean;
    active: boolean;
    onClose: () => void;
    trigger: RefObject<HTMLButtonElement | null>;
    children: ReactNode;
}) {
    const panel = useRef<HTMLDivElement>(null);
    const close = useRef(onClose);
    const wasOpen = useRef(false);
    useEffect(() => {
        close.current = onClose;
    });

    useEffect(() => {
        if (!open || !active) return;
        wasOpen.current = true;
        const previousOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        panel.current?.focus();
        const onKey = (e: KeyboardEvent) => {
            if (e.key === 'Escape') {
                e.preventDefault();
                close.current();
            }
        };
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('keydown', onKey);
            document.body.style.overflow = previousOverflow;
        };
    }, [open, active]);

    useEffect(() => {
        if (open && active) return;
        if (!open && wasOpen.current) {
            wasOpen.current = false;
            trigger.current?.focus();
        }
    }, [open, active, trigger]);

    return (
        <div
            className={open && active ? 'fixed inset-0 z-40 flex justify-end bg-zinc-900/50' : 'hidden'}
            onClick={(e) => {
                if (e.target === e.currentTarget) onClose();
            }}
        >
            <div
                ref={panel}
                role="dialog"
                aria-modal="true"
                aria-label="AI assistance"
                tabIndex={-1}
                className="flex h-dvh max-h-dvh w-full max-w-2xl flex-col overflow-auto bg-background shadow-2xl outline-none"
            >
                <div className="sticky top-0 z-10 flex items-center justify-between gap-3 border-b bg-background px-4 py-3">
                    <h2 className="font-serif text-xl">AI assistance</h2>
                    <Button variant="secondary" size="sm" onClick={onClose}>
                        Close
                    </Button>
                </div>
                <div className="min-w-0 p-4">{children}</div>
            </div>
        </div>
    );
}
