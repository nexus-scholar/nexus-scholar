import { Head } from '@inertiajs/react';
import type { ReactNode, RefObject } from 'react';

import type { Workspace, View } from './api';
import { button } from './ui';

const tabs: { key: View; label: string }[] = [
    { key: 'draft', label: 'Draft' },
    { key: 'protocol', label: 'Protocol' },
    { key: 'audit', label: 'Audit' },
];

export default function ResearchFrame({
    workspaces,
    workspace,
    busy,
    view,
    onView,
    reviewsOpen,
    onReviewsOpen,
    reviewsButton,
    drawerPanel,
    workspacePanel,
    onSelectWorkspace,
    children,
}: {
    workspaces: Workspace[];
    workspace: string;
    busy: boolean;
    view: View;
    onView: (view: View) => void;
    reviewsOpen: boolean;
    onReviewsOpen: (open: boolean) => void;
    reviewsButton: RefObject<HTMLButtonElement | null>;
    drawerPanel: RefObject<HTMLDivElement | null>;
    workspacePanel: ReactNode;
    onSelectWorkspace: (id: string) => void;
    children: ReactNode;
}) {
    function closeDrawer() {
        onReviewsOpen(false);
        reviewsButton.current?.focus();
    }
    return (
        <>
            <Head title="Research · Nexus Scholar" />
            <header className="sticky top-0 z-30 border-b border-zinc-950/[0.07] bg-white/95 backdrop-blur-md">
                <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 sm:px-6">
                    <span
                        aria-hidden="true"
                        className="grid size-8 shrink-0 place-items-center rounded-lg bg-indigo-700 text-sm font-semibold text-white"
                    >
                        N
                    </span>
                    <strong className="text-[15px] font-semibold tracking-tight">Nexus Scholar</strong>
                    <label className="order-last flex min-w-0 basis-full items-center gap-2 text-sm text-zinc-600 sm:order-none sm:ml-auto sm:basis-auto">
                        <span className="sr-only">Workspace</span>
                        <select
                            aria-label="Select workspace"
                            className="min-h-10 min-w-0 max-w-full rounded-lg bg-zinc-100 px-3 text-sm font-medium text-zinc-900 hover:bg-zinc-200/70 sm:max-w-64"
                            disabled={busy}
                            value={workspace}
                            onChange={(e) => onSelectWorkspace(e.target.value)}
                        >
                            <option value="">Select workspace</option>
                            {workspaces.map((w) => (
                                <option key={w.id} value={w.id}>
                                    {w.name}
                                </option>
                            ))}
                        </select>
                    </label>
                    <button
                        ref={reviewsButton}
                        type="button"
                        className={`${button} ml-auto bg-indigo-50 text-indigo-800 sm:ml-0 lg:hidden`}
                        aria-haspopup="dialog"
                        aria-expanded={reviewsOpen}
                        onClick={() => onReviewsOpen(true)}
                    >
                        Reviews
                    </button>
                </div>
            </header>
            <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-6 gap-y-2 px-4 pt-3 sm:px-6">
                <h1 className="sr-only">Research workspace</h1>
                <nav aria-label="Research views" className="flex w-full gap-5 border-b border-zinc-950/10">
                    {tabs.map((t) => (
                        <button
                            key={t.key}
                            type="button"
                            aria-current={view === t.key ? 'page' : undefined}
                            onClick={() => onView(t.key)}
                            className={`min-h-11 border-b-2 px-1 text-sm font-semibold transition-colors ${view === t.key ? 'border-indigo-700 text-indigo-800' : 'border-transparent text-zinc-600 hover:text-zinc-950'}`}
                        >
                            {t.label}
                        </button>
                    ))}
                </nav>
            </div>
            {reviewsOpen && (
                <div
                    className="fixed inset-0 z-40 flex items-start justify-center bg-zinc-900/50 p-4 lg:hidden"
                    onClick={(e) => {
                        if (e.target === e.currentTarget) closeDrawer();
                    }}
                >
                    <div
                        ref={drawerPanel}
                        role="dialog"
                        aria-modal="true"
                        aria-label="Reviews and drafts"
                        className="grid max-h-[85vh] w-full max-w-md gap-4 overflow-auto rounded-3xl bg-white p-5 shadow-2xl ring-1 ring-zinc-950/10"
                    >
                        <div className="flex items-center justify-between">
                            <h2 className="text-base font-semibold tracking-tight text-zinc-950">Reviews</h2>
                            <button type="button" className={button} onClick={closeDrawer}>
                                Close
                            </button>
                        </div>
                        {workspacePanel}
                    </div>
                </div>
            )}
            {children}
        </>
    );
}
