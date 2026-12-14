import { Head } from '@inertiajs/react';
import type { ReactNode, RefObject } from 'react';

import { Button } from '@/components/ui/button';

import type { Workspace, View } from './api';

const tabs: { key: View; label: string }[] = [
    { key: 'draft', label: 'Inception' },
    { key: 'protocol', label: 'Protocol' },
    { key: 'discovery', label: 'Find' },
    { key: 'chase', label: 'Chase' },
    { key: 'recon', label: 'Recon' },
    { key: 'corpus', label: 'Corpus' },
    { key: 'screening', label: 'Screening' },
    { key: 'audit', label: 'Audit' },
    { key: 'settings', label: 'Settings' },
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
        <div className="min-h-screen lg:grid lg:grid-cols-[244px_minmax(0,1fr)]">
            <Head title="Research · Nexus Scholar" />
            <aside className="sidebar-dark sticky top-0 hidden h-dvh min-w-0 self-start overflow-auto bg-background px-4 py-6 text-foreground lg:block">
                <Brand />
                <div className="mt-7">{workspacePanel}</div>
            </aside>
            <div className="min-w-0">
                <header className="sticky top-0 z-30 border-b border-[#dce4e9] bg-white">
                    <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-3 px-4 py-3 sm:px-7">
                        <div className="lg:hidden">
                            <Brand />
                        </div>
                        <p className="hidden text-sm font-medium text-slate-600 lg:block">Research workspace</p>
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
                        <Button
                            ref={reviewsButton}
                            variant="secondary"
                            className="ml-auto sm:ml-0 lg:hidden"
                            aria-haspopup="dialog"
                            aria-expanded={reviewsOpen}
                            onClick={() => onReviewsOpen(true)}
                        >
                            Reviews
                        </Button>
                    </div>
                    <div className="mx-auto max-w-6xl overflow-x-auto px-4 sm:px-7">
                        <nav aria-label="Research views" className="flex min-w-max gap-3 sm:gap-6">
                            {tabs.map((t) => (
                                <button
                                    key={t.key}
                                    type="button"
                                    aria-current={view === t.key ? 'page' : undefined}
                                    onClick={() => onView(t.key)}
                                    className={`min-h-10 border-b-2 px-1 text-sm font-semibold transition-colors ${view === t.key ? 'border-[#234969] text-[#234969]' : 'border-transparent text-slate-600 hover:text-[#182a3a]'}`}
                                >
                                    {t.label}
                                </button>
                            ))}
                        </nav>
                    </div>
                </header>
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
                            className="sidebar-dark grid max-h-[85vh] w-full max-w-md gap-4 overflow-auto rounded-2xl bg-background p-5 text-foreground shadow-2xl"
                        >
                            <div className="flex items-center justify-between">
                                <h2 className="font-serif text-2xl">Reviews</h2>
                                <Button variant="secondary" size="sm" onClick={closeDrawer}>
                                    Close
                                </Button>
                            </div>
                            {workspacePanel}
                        </div>
                    </div>
                )}
                {children}
            </div>
        </div>
    );
}

function Brand() {
    return (
        <div className="flex items-center gap-2.5 font-serif text-2xl">
            <span
                aria-hidden="true"
                className="grid size-8 shrink-0 place-items-center rounded-lg bg-[#e9d9ac] text-xl text-[#203950]"
            >
                N
            </span>
            <span>Nexus Scholar</span>
        </div>
    );
}
