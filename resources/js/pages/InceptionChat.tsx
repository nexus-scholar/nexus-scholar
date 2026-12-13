import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import { ConversationDivider } from '../components/chatcn-conversation-divider';
import '../components/inception-chat.css';

const templates = [
    {
        id: 'Systematic',
        icon: '≡',
        description: 'Answer a focused question with a reproducible method.',
        when: 'Use when you need a defensible answer to a focused question.',
        setup: 'Eligibility criteria, a reproducible search plan, and screening against the approved protocol.',
        guidance: 'Set explicit inclusion and exclusion criteria and record a search another researcher could repeat.',
    },
    {
        id: 'Scoping',
        icon: '⊞',
        description: 'Map the literature, concepts and gaps in an area.',
        when: 'Use when the area is broad or the key concepts are not yet settled.',
        setup: 'Broad eligibility, wide search concepts, and evidence-charting fields instead of effect synthesis.',
        guidance:
            'Chart what each source reports — characteristics, concepts, methods, and gaps — rather than pooling results.',
        prototype: true,
    },
    {
        id: 'Rapid',
        icon: '↗',
        description: 'Answer a focused question within stated shortcuts.',
        when: 'Use when an answer is needed quickly and trade-offs are acceptable.',
        setup: 'A focused question with explicit, reasoned shortcuts (for example bounded dates, sources, or single screening).',
        guidance: 'State every shortcut and why it is acceptable; anything unstated does not count as a shortcut.',
        prototype: true,
    },
] as const;

const scopingChartingDefault =
    'Study characteristics\nPopulation and context\nConcepts addressed\nMethods used\nGaps identified';
const scopingChartingOrigin = 'Template default (Scoping)';

const sampleBrief =
    'I want to review how UAV multispectral weed segmentation holds up when spectral bands are missing or misaligned, or when the sensor changes.';
const sampleQuestion =
    'How do missing bands, band misregistration, and sensor changes affect UAV multispectral weed segmentation performance?';
const sampleCriteria =
    'Include empirical UAV studies that report a segmentation metric under a sensor change or spectral fault. Exclude studies without a measured segmentation outcome.';
const sampleConcepts =
    'UAV OR drone\nmultispectral\nweed segmentation OR weed mapping\nmissing bands\nband misregistration\nsensor change';
const sampleQuery = '("weed segmentation" OR "weed mapping") AND (UAV OR drone) AND multispectral';

type Template = (typeof templates)[number]['id'];
type Mode = 'none' | 'example' | 'manual' | 'custom';
type SectionId = 'type' | 'question' | 'criteria' | 'search' | 'preview';
type ProposalKey = 'question' | 'criteria' | 'concepts';
type ProposalState = 'pending' | 'accepted' | 'edited' | 'dismissed';
type ScopeChoice = 'contextual' | 'require-evaluation' | '';
type Note = { text: string; reply: string };
type Proposal = { state: ProposalState; text: string };
type Draft = {
    id: string;
    title: string;
    brief: string;
    mode: Mode;
    step: number;
    completed: number;
    template: Template | '';
    question: string;
    criteria: string;
    concepts: string;
    query: string;
    scope: ScopeChoice;
    charting: string;
    shortcuts: string;
    templateNotice: string;
    language: 'Unrestricted' | 'English only' | '';
    origins: Record<string, string>;
    proposals: Record<ProposalKey, Proposal>;
    previewSnapshot: string | null;
    simulatedApproved: boolean;
    notes: Note[];
};
type Desk = { drafts: Draft[]; selected: string };

const sections: { id: SectionId; label: string }[] = [
    { id: 'type', label: 'Review type' },
    { id: 'question', label: 'Research questions' },
    { id: 'criteria', label: 'Eligibility criteria' },
    { id: 'search', label: 'Search plan' },
    { id: 'preview', label: 'Protocol preview' },
];

const proposalMeta: { key: ProposalKey; label: string; section: SectionId; sample: string }[] = [
    { key: 'question', label: 'Research question', section: 'question', sample: sampleQuestion },
    { key: 'criteria', label: 'Eligibility criteria', section: 'criteria', sample: sampleCriteria },
    { key: 'concepts', label: 'Search concepts', section: 'search', sample: sampleConcepts },
];

const originProposal = 'Simulated proposal (example brief) — accepted by you';
const originEdited = 'Your edit of a simulated proposal';

function freshProposals(): Record<ProposalKey, Proposal> {
    return {
        question: { state: 'pending', text: sampleQuestion },
        criteria: { state: 'pending', text: sampleCriteria },
        concepts: { state: 'pending', text: sampleConcepts },
    };
}

function makeDraft(id: string, mode: Mode = 'none'): Draft {
    return {
        id,
        title: mode === 'example' ? 'UAV weed segmentation' : 'Untitled review',
        brief: mode === 'example' ? sampleBrief : '',
        mode,
        step: 0,
        completed: 0,
        template: '',
        question: '',
        criteria: '',
        concepts: '',
        query: '',
        scope: '',
        charting: '',
        shortcuts: '',
        templateNotice: '',
        language: '',
        origins: {},
        proposals: freshProposals(),
        previewSnapshot: null,
        simulatedApproved: false,
        notes: [],
    };
}

// Stored drafts from the earlier wizard prototype lack the new fields; fill defaults without losing text.
function normalizeDraft(saved: Partial<Draft> & { id: string }): Draft {
    const base = makeDraft(saved.id, saved.mode ?? (saved.brief ? 'custom' : 'none'));
    return {
        ...base,
        ...saved,
        mode: saved.mode ?? base.mode,
        question: saved.question ?? '',
        criteria: saved.criteria ?? '',
        concepts: saved.concepts ?? '',
        query: saved.query ?? '',
        scope: saved.scope ?? '',
        charting: saved.charting ?? '',
        shortcuts: saved.shortcuts ?? '',
        templateNotice: saved.templateNotice ?? '',
        origins: saved.origins ?? {},
        proposals: { ...freshProposals(), ...saved.proposals },
        previewSnapshot: saved.previewSnapshot ?? null,
        simulatedApproved: saved.simulatedApproved ?? false,
        notes: saved.notes ?? [],
    };
}

const initialDesk: Desk = { drafts: [makeDraft('example', 'example')], selected: 'example' };
const storageKey = 'nexus-inception-chat-wireframe-v1';

function materialSnapshot(draft: Draft): string {
    return JSON.stringify({
        template: draft.template,
        question: draft.question,
        criteria: draft.criteria,
        scope: draft.scope,
        charting: draft.charting,
        shortcuts: draft.shortcuts,
        concepts: draft.concepts,
        query: draft.query,
        language: draft.language,
    });
}

type Blocker = { section: SectionId; text: string };

function blockers(draft: Draft): Blocker[] {
    if (draft.mode === 'none') return [{ section: 'type', text: 'Start with an example brief or your own brief.' }];
    const list: Blocker[] = [];
    if (!draft.template) list.push({ section: 'type', text: 'Choose a review type.' });
    if (!draft.question.trim())
        list.push({ section: 'question', text: 'Add a research question the review will answer.' });
    if (!draft.criteria.trim()) list.push({ section: 'criteria', text: 'Set the eligibility criteria.' });
    if (draft.mode === 'example' && !draft.scope)
        list.push({ section: 'criteria', text: 'Decide whether registration-only studies are eligible.' });
    if (draft.template === 'Scoping' && !draft.charting.trim())
        list.push({ section: 'criteria', text: 'Choose the evidence-charting fields for scoping.' });
    if (draft.template === 'Rapid' && !draft.shortcuts.trim())
        list.push({ section: 'criteria', text: 'State each rapid-review shortcut and why it is acceptable.' });
    if (!draft.concepts.trim()) list.push({ section: 'search', text: 'Add the search concepts.' });
    if (!draft.query.trim()) list.push({ section: 'search', text: 'Record the planned search query.' });
    if (!draft.language) list.push({ section: 'search', text: 'Choose a language rule.' });
    return list;
}

function sectionState(
    draft: Draft,
    id: SectionId,
): { label: string; tone: 'accepted' | 'proposed' | 'decision' | 'todo' } {
    if (draft.mode === 'none') return { label: 'Not started', tone: 'todo' };
    if (id === 'type')
        return draft.template
            ? { label: 'Accepted', tone: 'accepted' }
            : { label: 'Needs your decision', tone: 'decision' };
    if (id === 'preview') {
        const open = blockers(draft).length;
        return open
            ? { label: `Blocked — ${open} decision${open === 1 ? '' : 's'} left`, tone: 'decision' }
            : { label: draft.simulatedApproved ? 'Simulated approval recorded' : 'Ready to preview', tone: 'accepted' };
    }
    const field =
        id === 'question'
            ? draft.question
            : id === 'criteria'
              ? `${draft.criteria}${draft.template === 'Scoping' ? draft.charting : ''}${draft.template === 'Rapid' ? draft.shortcuts : ''}`
              : `${draft.concepts}${draft.query}`;
    const originKey = id === 'search' ? 'concepts' : id;
    const origin = draft.origins[originKey] ?? '';
    if (id === 'criteria' && draft.mode === 'example' && !draft.scope)
        return { label: 'Needs your decision', tone: 'decision' };
    if (field.trim()) {
        if (origin === originEdited) return { label: 'Edited by you', tone: 'proposed' };
        return { label: 'Accepted', tone: 'accepted' };
    }
    const proposalKey: ProposalKey | null =
        id === 'question' ? 'question' : id === 'criteria' ? 'criteria' : id === 'search' ? 'concepts' : null;
    if (proposalKey && draft.mode === 'example' && draft.proposals[proposalKey].state === 'pending')
        return { label: 'Proposed — review the suggestion', tone: 'proposed' };
    return { label: 'Not started', tone: 'todo' };
}

const proposalStateLabel: Record<ProposalState, string> = {
    pending: 'Proposed',
    accepted: 'Accepted',
    edited: 'Edited by you',
    dismissed: 'Dismissed',
};

function ChatNotes({ notes }: { notes: Note[] }) {
    return notes.map((note, index) => (
        <div className="ic-note" key={index}>
            <div className="ic-user-turn">
                <div>
                    <span>You</span>
                    <p>{note.text}</p>
                </div>
            </div>
            <div className="ic-assistant-turn">
                <span className="ic-assistant-icon" aria-hidden="true">
                    ✦
                </span>
                <div className="ic-assistant-body">
                    <div className="ic-speaker">Inception assistant</div>
                    <p className="ic-prompt">{note.reply}</p>
                </div>
            </div>
        </div>
    ));
}

function TemplateChoices({
    name,
    value,
    suggested,
    onChange,
}: {
    name: string;
    value: Template | '';
    suggested?: boolean;
    onChange: (template: Template) => void;
}) {
    return (
        <div className="ic-template-grid" role="radiogroup" aria-label="Review template">
            {templates.map((item) => (
                <label key={item.id} className="ic-template-option">
                    <input
                        type="radio"
                        name={name}
                        value={item.id}
                        checked={value === item.id}
                        onChange={() => onChange(item.id)}
                    />
                    <span className="ic-template-icon" aria-hidden="true">
                        {item.icon}
                    </span>
                    <span>
                        <strong>{item.id}</strong>
                        <small className="ic-template-when">{item.when}</small>
                        <small>{item.setup}</small>
                        {suggested && item.id === 'Systematic' && (
                            <small className="ic-template-suggest">Suggested for the example brief</small>
                        )}
                        {'prototype' in item && item.prototype && (
                            <small className="ic-template-suggest">Prototype template</small>
                        )}
                    </span>
                </label>
            ))}
        </div>
    );
}

export default function InceptionChat() {
    const [desk, setDesk] = useState(initialDesk);
    const [loaded, setLoaded] = useState(false);
    const [resumed, setResumed] = useState(false);
    const [savedLocally, setSavedLocally] = useState(false);
    const [composer, setComposer] = useState('');
    const [showOutline, setShowOutline] = useState(false);
    const [view, setView] = useState<'draft' | 'preview'>('draft');
    const [activeSection, setActiveSection] = useState<SectionId>('type');
    const [editingProposal, setEditingProposal] = useState<ProposalKey | null>(null);
    const [editText, setEditText] = useState('');
    const conversation = useRef<HTMLDivElement>(null);
    const sectionRefs = useRef<Partial<Record<SectionId, HTMLElement | null>>>({});
    const previewHeading = useRef<HTMLHeadingElement>(null);
    const draft = desk.drafts.find(({ id }) => id === desk.selected) ?? desk.drafts[0];
    const draftBlockers = blockers(draft);
    const previewStale = draft.previewSnapshot !== null && draft.previewSnapshot !== materialSnapshot(draft);
    const ready = draftBlockers.length === 0;

    useEffect(() => {
        try {
            const raw = localStorage.getItem(storageKey);
            if (raw) {
                const saved = JSON.parse(raw) as Desk;
                if (saved.drafts?.some(({ id }) => id === saved.selected)) {
                    setDesk({
                        selected: saved.selected,
                        drafts: saved.drafts.map((item) => normalizeDraft(item as Draft)),
                    });
                    setResumed(true);
                }
            }
        } catch {
            // The preview can also run with browser storage blocked.
        }
        setLoaded(true);
    }, []);

    useEffect(() => {
        if (!loaded) return;
        try {
            localStorage.setItem(storageKey, JSON.stringify(desk));
            setSavedLocally(true);
        } catch {
            setSavedLocally(false);
        }
    }, [desk, loaded]);

    useEffect(() => {
        if (view === 'preview') previewHeading.current?.focus({ preventScroll: true });
    }, [view]);

    function update(changes: Partial<Draft>) {
        setDesk((current) => ({
            ...current,
            drafts: current.drafts.map((item) => (item.id === draft.id ? { ...item, ...changes } : item)),
        }));
    }

    function openDraft(id: string) {
        setDesk((current) => ({ ...current, selected: id }));
        setView('draft');
        setComposer('');
        setEditingProposal(null);
    }

    function newDraft() {
        const item = makeDraft(crypto.randomUUID());
        setDesk((current) => ({ selected: item.id, drafts: [...current.drafts, item] }));
        setView('draft');
        setComposer('');
        setEditingProposal(null);
    }

    function chooseTemplate(next: Template) {
        if (draft.template === next) return;
        const previous = draft.template;
        const changes: Partial<Draft> = {
            template: next,
            simulatedApproved: false,
            origins: { ...draft.origins, type: 'You' },
        };
        const notes: string[] = [
            `Switched review type${previous ? ` from ${previous}` : ''} to ${next}. Your entered text was kept.`,
        ];
        // Template-supplied defaults that you never edited are withdrawn; your own text is never overwritten.
        if (previous === 'Scoping' && draft.origins.charting === scopingChartingOrigin) {
            changes.charting = '';
            changes.origins = { ...changes.origins, charting: '' };
            notes.push('Cleared the Scoping template\u2019s charting-field default.');
        }
        if (next === 'Scoping' && !draft.charting.trim()) {
            changes.charting = scopingChartingDefault;
            changes.origins = { ...changes.origins, charting: scopingChartingOrigin };
            notes.push('Added the Scoping template default charting fields — edit them freely.');
        }
        if (next === 'Rapid') {
            notes.push(
                draft.shortcuts.trim()
                    ? 'Your stated shortcuts were kept.'
                    : 'Rapid shortcuts are unset: state each shortcut and its reason before this outline is ready.',
            );
        }
        if (next === 'Systematic') {
            notes.push(
                'Systematic adds no template settings — eligibility and the reproducible search plan remain your choices.',
            );
        }
        changes.templateNotice = notes.join(' ');
        update(changes);
    }

    function startWithBrief(text: string, mode: Exclude<Mode, 'none'>) {
        const trimmed = text.trim();
        const title =
            mode === 'example'
                ? 'UAV weed segmentation'
                : trimmed.split(/\s+/).slice(0, 8).join(' ') || 'Manual review';
        setDesk((current) => ({
            ...current,
            drafts: current.drafts.map((item) =>
                item.id === draft.id
                    ? {
                          ...makeDraft(item.id, mode),
                          brief: mode === 'manual' ? 'I’ll enter my own protocol decisions.' : trimmed || sampleBrief,
                          title,
                          notes: item.notes,
                          template: mode === 'example' ? 'Systematic' : item.template,
                          charting: mode === 'example' ? '' : item.charting,
                          shortcuts: mode === 'example' ? '' : item.shortcuts,
                          templateNotice: mode === 'example' ? '' : item.templateNotice,
                          origins: mode === 'example' ? { type: 'Example walkthrough (Systematic)' } : item.origins,
                      }
                    : item,
            ),
        }));
        setView('draft');
        setComposer('');
        setEditingProposal(null);
        setActiveSection('type');
    }

    function send() {
        const text = composer.trim();
        if (!text) return;
        if (draft.mode === 'none') {
            startWithBrief(text, 'custom');
            return;
        }
        update({
            notes: [
                ...draft.notes,
                {
                    text,
                    reply: 'Noted in this conversation. Put protocol decisions in the draft sections below — the outline tracks what is still open.',
                },
            ],
        });
        setComposer('');
    }

    function goToSection(id: SectionId) {
        setActiveSection(id);
        setShowOutline(false);
        if (id === 'preview') {
            setView('preview');
            return;
        }
        setView('draft');
        window.setTimeout(() => {
            const el = sectionRefs.current[id];
            if (!el) return;
            el.scrollIntoView({ behavior: 'smooth', block: 'start' });
            el.querySelector<HTMLElement>('textarea, select, input, button:not([disabled])')?.focus({
                preventScroll: true,
            });
        }, 60);
    }

    function openPreview() {
        if (!previewStale && draft.previewSnapshot === null) update({ previewSnapshot: materialSnapshot(draft) });
        setActiveSection('preview');
        setView('preview');
        setShowOutline(false);
    }

    function refreshPreview() {
        update({ previewSnapshot: materialSnapshot(draft), simulatedApproved: false });
    }

    function acceptProposal(key: ProposalKey) {
        const proposal = draft.proposals[key];
        const changes: Partial<Draft> = {
            proposals: { ...draft.proposals, [key]: { ...proposal, state: 'accepted' } },
        };
        if (key === 'question')
            Object.assign(changes, {
                question: proposal.text,
                origins: { ...draft.origins, question: originProposal },
            });
        if (key === 'criteria')
            Object.assign(changes, {
                criteria: proposal.text,
                origins: { ...draft.origins, criteria: originProposal },
            });
        if (key === 'concepts')
            Object.assign(changes, {
                concepts: proposal.text,
                query: draft.query || sampleQuery,
                origins: { ...draft.origins, concepts: originProposal },
            });
        update(changes);
        setEditingProposal(null);
    }

    function keepProposalEdit(key: ProposalKey) {
        const text = editText.trim();
        if (!text) return;
        const changes: Partial<Draft> = {
            proposals: { ...draft.proposals, [key]: { state: 'edited', text } },
        };
        if (key === 'question')
            Object.assign(changes, { question: text, origins: { ...draft.origins, question: originEdited } });
        if (key === 'criteria')
            Object.assign(changes, { criteria: text, origins: { ...draft.origins, criteria: originEdited } });
        if (key === 'concepts')
            Object.assign(changes, { concepts: text, origins: { ...draft.origins, concepts: originEdited } });
        update(changes);
        setEditingProposal(null);
    }

    function dismissProposal(key: ProposalKey) {
        update({ proposals: { ...draft.proposals, [key]: { ...draft.proposals[key], state: 'dismissed' } } });
        setEditingProposal(null);
    }

    function restoreProposal(key: ProposalKey) {
        update({ proposals: { ...draft.proposals, [key]: { ...draft.proposals[key], state: 'pending' } } });
    }

    function setField(field: 'question' | 'criteria' | 'concepts' | 'query', value: string) {
        const originKey = field === 'query' ? 'concepts' : field;
        update({ [field]: value, origins: { ...draft.origins, [originKey]: 'You' } } as Partial<Draft>);
    }

    const firstBlocker = draftBlockers[0];
    const scopeSentence =
        draft.scope === 'contextual'
            ? 'Registration-only papers are included as contextual evidence and are not counted as segmentation-performance evidence.'
            : draft.scope === 'require-evaluation'
              ? 'Every included study must report a weed-segmentation evaluation; registration-only papers without one are excluded.'
              : 'Not decided yet.';

    return (
        <div className="ic-desk">
            <Head title="Inception · Nexus Scholar" />
            <aside className="ic-sidebar" aria-label="Drafts">
                <div className="ic-brand">
                    <span className="ic-mark" aria-hidden="true">
                        N
                    </span>
                    <span>Nexus Scholar</span>
                </div>
                <div className="ic-workspace">
                    <span className="ic-workspace-icon" aria-hidden="true">
                        ▱
                    </span>
                    <span>
                        Research workspace<small>On this device</small>
                    </span>
                </div>
                <button className="ic-new" type="button" onClick={newDraft}>
                    <span aria-hidden="true">＋</span> New review
                </button>
                <div className="ic-thread-heading">Review drafts</div>
                <div className="ic-threads">
                    {desk.drafts.map((item) => {
                        const open = blockers(item);
                        return (
                            <button
                                type="button"
                                key={item.id}
                                aria-current={item.id === draft.id ? 'page' : undefined}
                                onClick={() => openDraft(item.id)}
                            >
                                <span aria-hidden="true">▤</span>
                                <span>
                                    {item.title}
                                    <small>
                                        {item.simulatedApproved
                                            ? 'Simulated approval'
                                            : item.mode === 'none'
                                              ? 'Not started'
                                              : open.length
                                                ? `Next: ${sections.find((s) => s.id === open[0].section)?.label ?? ''}`
                                                : 'Ready to preview'}
                                    </small>
                                </span>
                            </button>
                        );
                    })}
                </div>
                <div className="ic-sidebar-foot">
                    <span aria-hidden="true">◈</span> Inception prototype
                </div>
            </aside>

            <main className="ic-main">
                <header className="ic-header">
                    <div className="ic-breadcrumb">
                        <span>Inception</span>
                        <span aria-hidden="true">/</span>
                        <strong>{draft.title}</strong>
                    </div>
                    <button type="button" className="ic-mobile-new" onClick={newDraft}>
                        New review
                    </button>
                    <button
                        type="button"
                        className="ic-outline-toggle"
                        aria-expanded={showOutline}
                        onClick={() => setShowOutline(!showOutline)}
                    >
                        Outline
                    </button>
                    {view === 'draft' ? (
                        <button type="button" className="ic-primary ic-header-action" onClick={openPreview}>
                            Preview protocol
                        </button>
                    ) : (
                        <button type="button" className="ic-primary ic-header-action" onClick={() => setView('draft')}>
                            Back to draft
                        </button>
                    )}
                    <span className="ic-demo">
                        <i /> Scripted demo
                    </span>
                </header>

                {view === 'preview' ? (
                    <div className="ic-conversation">
                        <div className="ic-transcript">
                            <div className="ic-intro">
                                <div className="ic-eyebrow">PROTOCOL PREVIEW · SIMULATED</div>
                                <h1 ref={previewHeading} tabIndex={-1}>
                                    {draft.title}
                                </h1>
                                <p>
                                    <span className="ic-state-chip ic-state-proposed">Planned, not run</span>{' '}
                                    {(draft.template === 'Scoping' || draft.template === 'Rapid') && (
                                        <>
                                            <span className="ic-state-chip ic-state-decision">
                                                Prototype template: {draft.template}
                                            </span>{' '}
                                        </>
                                    )}
                                    <span className="ic-state-chip ic-state-todo">
                                        Prototype preview — no server check
                                    </span>
                                </p>
                            </div>
                            {previewStale && (
                                <section className="ic-card ic-stale" role="status">
                                    <div className="ic-card-inner">
                                        <h2>Draft changed since this preview</h2>
                                        <p>
                                            A material field changed after this preview was taken. Review the current
                                            draft again before any approval — the button below stays disabled until you
                                            refresh the preview.
                                        </p>
                                        <div className="ic-actions">
                                            <button type="button" className="ic-primary" onClick={refreshPreview}>
                                                Refresh preview
                                            </button>
                                            <button
                                                type="button"
                                                className="ic-secondary"
                                                onClick={() => setView('draft')}
                                            >
                                                Back to draft
                                            </button>
                                        </div>
                                    </div>
                                </section>
                            )}
                            {draftBlockers.length > 0 && (
                                <section className="ic-card ic-blockers" aria-label="Decisions still needed">
                                    <div className="ic-card-inner">
                                        <h2>Decisions still needed</h2>
                                        <ul>
                                            {draftBlockers.map((blocker) => (
                                                <li key={blocker.text}>
                                                    {blocker.text}{' '}
                                                    <button
                                                        type="button"
                                                        className="ic-link"
                                                        onClick={() => goToSection(blocker.section)}
                                                    >
                                                        Go to {sections.find((s) => s.id === blocker.section)?.label}
                                                    </button>
                                                </li>
                                            ))}
                                        </ul>
                                    </div>
                                </section>
                            )}
                            <section className="ic-card" aria-label="Resolved protocol">
                                <div className="ic-card-inner">
                                    <h2>Resolved protocol</h2>
                                    <dl className="ic-summary">
                                        <div>
                                            <dt>Review type</dt>
                                            <dd>
                                                {draft.template || 'Not chosen'}{' '}
                                                <small className="ic-origin">
                                                    {draft.origins.type ?? (draft.template ? 'You' : '')}
                                                </small>
                                            </dd>
                                        </div>
                                        {draft.template === 'Scoping' && (
                                            <div>
                                                <dt>Evidence charting</dt>
                                                <dd>
                                                    {draft.charting || 'Not chosen yet'}{' '}
                                                    <small className="ic-origin">{draft.origins.charting ?? ''}</small>
                                                </dd>
                                            </div>
                                        )}
                                        {draft.template === 'Rapid' && (
                                            <div>
                                                <dt>Shortcuts and reasons</dt>
                                                <dd>
                                                    {draft.shortcuts || 'Not stated yet'}{' '}
                                                    <small className="ic-origin">{draft.origins.shortcuts ?? ''}</small>
                                                </dd>
                                            </div>
                                        )}
                                        {draft.template === 'Systematic' && (
                                            <div>
                                                <dt>Method settings</dt>
                                                <dd>
                                                    Eligibility criteria with a reproducible search plan{' '}
                                                    <small className="ic-origin">Template default (Systematic)</small>
                                                </dd>
                                            </div>
                                        )}
                                        <div>
                                            <dt>Research question</dt>
                                            <dd>
                                                {draft.question || 'Not added yet'}{' '}
                                                <small className="ic-origin">{draft.origins.question ?? ''}</small>
                                            </dd>
                                        </div>
                                        <div>
                                            <dt>Eligibility</dt>
                                            <dd>
                                                {draft.criteria || 'Not added yet'}{' '}
                                                <small className="ic-origin">{draft.origins.criteria ?? ''}</small>
                                            </dd>
                                        </div>
                                        <div>
                                            <dt>Registration-only papers</dt>
                                            <dd>
                                                {scopeSentence}{' '}
                                                <small className="ic-origin">
                                                    {draft.scope ? 'Your decision' : ''}
                                                </small>
                                            </dd>
                                        </div>
                                        <div>
                                            <dt>Search concepts</dt>
                                            <dd>
                                                {draft.concepts || 'Not added yet'}{' '}
                                                <small className="ic-origin">{draft.origins.concepts ?? ''}</small>
                                            </dd>
                                        </div>
                                        <div>
                                            <dt>Planned query</dt>
                                            <dd>{draft.query || 'Not recorded yet'}</dd>
                                        </div>
                                        <div>
                                            <dt>Language rule</dt>
                                            <dd>
                                                {draft.language === 'Unrestricted'
                                                    ? 'No language restriction'
                                                    : draft.language || 'Not chosen'}
                                            </dd>
                                        </div>
                                    </dl>
                                    <p className="ic-preview-note">
                                        Who supplied each choice is shown beside it. Simulated proposals are editing
                                        suggestions for the example brief only — accepting one records it as your
                                        decision; editing one stays marked as your edit.
                                    </p>
                                </div>
                                <div className="ic-card-footer">
                                    <span>
                                        {ready ? 'Ready for simulated approval' : 'Resolve the decisions above first'}
                                    </span>
                                    <button
                                        type="button"
                                        className="ic-primary"
                                        disabled={!ready || previewStale}
                                        onClick={() => update({ simulatedApproved: true })}
                                    >
                                        Simulate approval
                                    </button>
                                </div>
                            </section>
                            {draft.simulatedApproved && !previewStale && (
                                <section className="ic-card ic-simulated-done" role="status">
                                    <div className="ic-card-inner">
                                        <h2>Simulated approval recorded in this browser</h2>
                                        <p>
                                            This is a prototype simulation only. No server receipt or fingerprint was
                                            created, and nothing was approved in Nexus. The real protocol approval still
                                            happens in the Research workspace.
                                        </p>
                                        <div className="ic-actions">
                                            <button
                                                type="button"
                                                className="ic-secondary"
                                                onClick={() => setView('draft')}
                                            >
                                                Back to draft
                                            </button>
                                        </div>
                                    </div>
                                </section>
                            )}
                        </div>
                    </div>
                ) : (
                    <>
                        <div className="ic-conversation" ref={conversation}>
                            <div className="ic-transcript">
                                <div className="ic-intro">
                                    <div className="ic-eyebrow">REVIEW DESIGN</div>
                                    <h1>Build your protocol</h1>
                                    <p>
                                        Start with a brief, review the consequential choices, then shape one working
                                        draft.
                                    </p>
                                </div>
                                {resumed && draft.mode !== 'none' && firstBlocker && (
                                    <div className="ic-resume" role="status">
                                        <strong>Welcome back — your draft is saved in this browser.</strong>
                                        <span> Next decision: {firstBlocker.text} </span>
                                        <button
                                            type="button"
                                            className="ic-link"
                                            onClick={() => goToSection(firstBlocker.section)}
                                        >
                                            Go to {sections.find((s) => s.id === firstBlocker.section)?.label}
                                        </button>
                                    </div>
                                )}
                                {draft.mode === 'none' ? (
                                    <section className="ic-starter">
                                        <h2>How would you like to start?</h2>
                                        <p>
                                            Paste your own brief below, step through the sample to see how decisions
                                            work, or start with empty sections and write everything yourself.
                                        </p>
                                        <label className="ic-field">
                                            Your research brief
                                            <textarea
                                                aria-label="Research brief"
                                                rows={3}
                                                placeholder="Paste your research brief…"
                                                value={composer}
                                                onChange={(event) => setComposer(event.target.value)}
                                                onKeyDown={(event) => {
                                                    if (
                                                        event.key === 'Enter' &&
                                                        !event.shiftKey &&
                                                        !event.nativeEvent.isComposing
                                                    ) {
                                                        event.preventDefault();
                                                        send();
                                                    }
                                                }}
                                            />
                                        </label>
                                        <fieldset className="ic-template-fieldset">
                                            <legend>Choose a review template</legend>
                                            <TemplateChoices
                                                name={`starter-template-${draft.id}`}
                                                value={draft.template}
                                                onChange={chooseTemplate}
                                            />
                                        </fieldset>
                                        <div className="ic-actions">
                                            <button
                                                type="button"
                                                className="ic-primary"
                                                disabled={!composer.trim()}
                                                onClick={send}
                                            >
                                                Start from my brief
                                            </button>
                                            <button
                                                type="button"
                                                className="ic-primary"
                                                onClick={() => startWithBrief(sampleBrief, 'example')}
                                            >
                                                Use example brief — Systematic UAV walkthrough{' '}
                                                <span aria-hidden="true">↗</span>
                                            </button>
                                            <button
                                                type="button"
                                                className="ic-secondary"
                                                onClick={() => startWithBrief('', 'manual')}
                                            >
                                                Start manually
                                            </button>
                                        </div>
                                    </section>
                                ) : (
                                    <>
                                        <ConversationDivider>Research brief</ConversationDivider>
                                        <div className="ic-user-turn">
                                            <div>
                                                <span>You</span>
                                                <p>{draft.brief}</p>
                                            </div>
                                        </div>
                                        <div className="ic-assistant-turn">
                                            <span className="ic-assistant-icon" aria-hidden="true">
                                                ✦
                                            </span>
                                            <div className="ic-assistant-body">
                                                <div className="ic-speaker">
                                                    {draft.mode === 'example'
                                                        ? 'Inception assistant (simulated)'
                                                        : 'Inception guide'}
                                                </div>
                                                <p className="ic-prompt">
                                                    {draft.mode === 'example'
                                                        ? 'Here is a first draft group from the example brief. The suggestions below are scripted sample output, not a live model — accept, edit, or dismiss each one. One eligibility decision needs your ruling before this outline is ready.'
                                                        : draft.mode === 'custom'
                                                          ? 'Your brief is saved in the draft. This prototype does not analyze arbitrary briefs, so no proposals were generated from it. Add questions, criteria, and concepts yourself in the sections below — or use the example brief to see simulated proposals.'
                                                          : 'Manual draft — no suggestions. Fill each section directly; the outline shows what is still open, and you never need the chat to finish.'}
                                                </p>
                                            </div>
                                        </div>

                                        {draft.mode === 'example' && (
                                            <section className="ic-proposals" aria-label="Suggested first draft">
                                                <h2>First draft — suggested starting points</h2>
                                                <p className="ic-proposal-note">
                                                    Scripted sample output for the example brief. Nothing here enters
                                                    your draft until you accept it or keep your own edit.
                                                </p>
                                                {proposalMeta.map(({ key, label, section }) => {
                                                    const proposal = draft.proposals[key];
                                                    const editing = editingProposal === key;
                                                    return (
                                                        <article key={key} className="ic-proposal">
                                                            <header>
                                                                <h3>{label}</h3>
                                                                <span
                                                                    className={`ic-state-chip ic-state-${proposal.state === 'dismissed' ? 'todo' : proposal.state === 'pending' ? 'proposed' : 'accepted'}`}
                                                                >
                                                                    {proposalStateLabel[proposal.state]}
                                                                </span>
                                                            </header>
                                                            {proposal.state === 'dismissed' ? (
                                                                <>
                                                                    <p className="ic-proposal-text">
                                                                        Suggestion dismissed. This section stays
                                                                        editable below — write your own wording there.
                                                                    </p>
                                                                    <div className="ic-proposal-actions">
                                                                        <button
                                                                            type="button"
                                                                            className="ic-secondary"
                                                                            onClick={() => restoreProposal(key)}
                                                                        >
                                                                            Restore suggestion
                                                                        </button>
                                                                        <button
                                                                            type="button"
                                                                            className="ic-secondary"
                                                                            onClick={() => goToSection(section)}
                                                                        >
                                                                            Write your own
                                                                        </button>
                                                                    </div>
                                                                </>
                                                            ) : editing ? (
                                                                <>
                                                                    <label className="ic-field">
                                                                        Your version of the {label.toLowerCase()}
                                                                        <textarea
                                                                            value={editText}
                                                                            onChange={(e) =>
                                                                                setEditText(e.target.value)
                                                                            }
                                                                            rows={4}
                                                                            autoFocus
                                                                        />
                                                                    </label>
                                                                    <div className="ic-proposal-actions">
                                                                        <button
                                                                            type="button"
                                                                            className="ic-primary"
                                                                            disabled={!editText.trim()}
                                                                            onClick={() => keepProposalEdit(key)}
                                                                        >
                                                                            Keep my edit
                                                                        </button>
                                                                        <button
                                                                            type="button"
                                                                            className="ic-secondary"
                                                                            onClick={() => setEditingProposal(null)}
                                                                        >
                                                                            Cancel edit
                                                                        </button>
                                                                    </div>
                                                                </>
                                                            ) : (
                                                                <>
                                                                    <p className="ic-proposal-text">{proposal.text}</p>
                                                                    {proposal.state === 'pending' && (
                                                                        <div className="ic-proposal-actions">
                                                                            <button
                                                                                type="button"
                                                                                className="ic-primary"
                                                                                onClick={() => acceptProposal(key)}
                                                                            >
                                                                                Accept
                                                                            </button>
                                                                            <button
                                                                                type="button"
                                                                                className="ic-secondary"
                                                                                onClick={() => {
                                                                                    setEditingProposal(key);
                                                                                    setEditText(proposal.text);
                                                                                }}
                                                                            >
                                                                                Edit
                                                                            </button>
                                                                            <button
                                                                                type="button"
                                                                                className="ic-secondary"
                                                                                onClick={() => dismissProposal(key)}
                                                                            >
                                                                                Dismiss
                                                                            </button>
                                                                        </div>
                                                                    )}
                                                                    {proposal.state !== 'pending' && (
                                                                        <p className="ic-proposal-note">
                                                                            In your draft below. Edit it there any time
                                                                            using{' '}
                                                                            <button
                                                                                type="button"
                                                                                className="ic-link"
                                                                                onClick={() => goToSection(section)}
                                                                            >
                                                                                the {label.toLowerCase()} section
                                                                            </button>
                                                                            .
                                                                        </p>
                                                                    )}
                                                                </>
                                                            )}
                                                        </article>
                                                    );
                                                })}
                                            </section>
                                        )}

                                        {sections.slice(0, 4).map((section) => {
                                            const state = sectionState(draft, section.id);
                                            return (
                                                <section
                                                    key={section.id}
                                                    className="ic-card ic-section"
                                                    aria-labelledby={`ic-${section.id}-title`}
                                                    ref={(el) => {
                                                        sectionRefs.current[section.id] = el;
                                                    }}
                                                >
                                                    <div className="ic-card-inner">
                                                        <div className="ic-section-head">
                                                            <h2 id={`ic-${section.id}-title`} tabIndex={-1}>
                                                                {section.label}
                                                            </h2>
                                                            <span className={`ic-state-chip ic-state-${state.tone}`}>
                                                                {state.label}
                                                            </span>
                                                        </div>
                                                        {section.id === 'type' && (
                                                            <>
                                                                <TemplateChoices
                                                                    name={`template-${draft.id}`}
                                                                    value={draft.template}
                                                                    suggested={draft.mode === 'example'}
                                                                    onChange={chooseTemplate}
                                                                />
                                                                {draft.template && (
                                                                    <p className="ic-template-guidance">
                                                                        {
                                                                            templates.find(
                                                                                (item) => item.id === draft.template,
                                                                            )?.guidance
                                                                        }
                                                                    </p>
                                                                )}
                                                                {draft.templateNotice && (
                                                                    <p className="ic-template-notice" role="status">
                                                                        {draft.templateNotice}
                                                                    </p>
                                                                )}
                                                            </>
                                                        )}
                                                        {section.id === 'question' && (
                                                            <label className="ic-field">
                                                                {draft.template === 'Scoping'
                                                                    ? 'Scoping question — what will you map?'
                                                                    : draft.template === 'Rapid'
                                                                      ? 'Focused question for a rapid answer'
                                                                      : 'Research question'}
                                                                <textarea
                                                                    value={draft.question}
                                                                    onChange={(e) =>
                                                                        setField('question', e.target.value)
                                                                    }
                                                                    rows={3}
                                                                    placeholder={
                                                                        draft.template === 'Scoping'
                                                                            ? 'Which concepts, evidence types, and gaps should this review map?'
                                                                            : 'What should this review answer?'
                                                                    }
                                                                />
                                                            </label>
                                                        )}
                                                        {section.id === 'criteria' && (
                                                            <>
                                                                <label className="ic-field">
                                                                    Inclusion and exclusion criteria
                                                                    <textarea
                                                                        value={draft.criteria}
                                                                        onChange={(e) =>
                                                                            setField('criteria', e.target.value)
                                                                        }
                                                                        rows={3}
                                                                    />
                                                                </label>
                                                                {draft.template === 'Scoping' && (
                                                                    <label className="ic-field">
                                                                        Evidence charting fields
                                                                        <textarea
                                                                            value={draft.charting}
                                                                            onChange={(e) =>
                                                                                update({
                                                                                    charting: e.target.value,
                                                                                    origins: {
                                                                                        ...draft.origins,
                                                                                        charting: 'You',
                                                                                    },
                                                                                })
                                                                            }
                                                                            rows={4}
                                                                            placeholder="Which fields will you chart from each source?"
                                                                        />
                                                                        {draft.origins.charting && (
                                                                            <small className="ic-origin-note">
                                                                                Supplied by: {draft.origins.charting}
                                                                            </small>
                                                                        )}
                                                                    </label>
                                                                )}
                                                                {draft.template === 'Rapid' && (
                                                                    <label className="ic-field">
                                                                        Rapid-review shortcuts and reasons
                                                                        <textarea
                                                                            value={draft.shortcuts}
                                                                            onChange={(e) =>
                                                                                update({
                                                                                    shortcuts: e.target.value,
                                                                                    origins: {
                                                                                        ...draft.origins,
                                                                                        shortcuts: 'You',
                                                                                    },
                                                                                })
                                                                            }
                                                                            rows={3}
                                                                            placeholder="List each shortcut — sources, dates, screening depth — and why it is acceptable."
                                                                        />
                                                                    </label>
                                                                )}
                                                                {draft.mode === 'example' && (
                                                                    <fieldset className="ic-choices">
                                                                        <legend>
                                                                            Registration-only papers: include as
                                                                            contextual evidence, or require a
                                                                            weed-segmentation evaluation?
                                                                        </legend>
                                                                        <div className="ic-scope-options">
                                                                            <label className="ic-scope-option">
                                                                                <input
                                                                                    type="radio"
                                                                                    name="scope"
                                                                                    checked={
                                                                                        draft.scope === 'contextual'
                                                                                    }
                                                                                    onChange={() =>
                                                                                        update({
                                                                                            scope: 'contextual',
                                                                                            origins: {
                                                                                                ...draft.origins,
                                                                                                scope: 'Your decision',
                                                                                            },
                                                                                        })
                                                                                    }
                                                                                />
                                                                                <span>
                                                                                    <strong>
                                                                                        Include as contextual evidence
                                                                                    </strong>
                                                                                    <small>
                                                                                        Broader corpus: registration and
                                                                                        methods papers without a
                                                                                        segmentation evaluation stay in,
                                                                                        as context on setups and faults
                                                                                        — but they are not counted as
                                                                                        segmentation-performance
                                                                                        evidence.
                                                                                    </small>
                                                                                </span>
                                                                            </label>
                                                                            <label className="ic-scope-option">
                                                                                <input
                                                                                    type="radio"
                                                                                    name="scope"
                                                                                    checked={
                                                                                        draft.scope ===
                                                                                        'require-evaluation'
                                                                                    }
                                                                                    onChange={() =>
                                                                                        update({
                                                                                            scope: 'require-evaluation',
                                                                                            origins: {
                                                                                                ...draft.origins,
                                                                                                scope: 'Your decision',
                                                                                            },
                                                                                        })
                                                                                    }
                                                                                />
                                                                                <span>
                                                                                    <strong>
                                                                                        Require a weed-segmentation
                                                                                        evaluation
                                                                                    </strong>
                                                                                    <small>
                                                                                        Narrower corpus: every included
                                                                                        study must report a segmentation
                                                                                        evaluation or metric.
                                                                                        Registration-only papers are
                                                                                        excluded, giving a cleaner
                                                                                        performance comparison.
                                                                                    </small>
                                                                                </span>
                                                                            </label>
                                                                        </div>
                                                                    </fieldset>
                                                                )}
                                                            </>
                                                        )}
                                                        {section.id === 'search' && (
                                                            <>
                                                                <label className="ic-field">
                                                                    Search concepts (one per line)
                                                                    <textarea
                                                                        value={draft.concepts}
                                                                        onChange={(e) =>
                                                                            setField('concepts', e.target.value)
                                                                        }
                                                                        rows={4}
                                                                    />
                                                                </label>
                                                                <label className="ic-field">
                                                                    Planned search query
                                                                    <textarea
                                                                        value={draft.query}
                                                                        onChange={(e) =>
                                                                            setField('query', e.target.value)
                                                                        }
                                                                        rows={2}
                                                                    />
                                                                </label>
                                                                <label className="ic-field">
                                                                    Language rule
                                                                    <select
                                                                        value={draft.language}
                                                                        onChange={(e) =>
                                                                            update({
                                                                                language: e.target
                                                                                    .value as Draft['language'],
                                                                                origins: {
                                                                                    ...draft.origins,
                                                                                    language: 'You',
                                                                                },
                                                                            })
                                                                        }
                                                                    >
                                                                        <option value="">Choose a language rule</option>
                                                                        <option value="Unrestricted">
                                                                            No language restriction
                                                                        </option>
                                                                        <option value="English only">
                                                                            English only
                                                                        </option>
                                                                    </select>
                                                                </label>
                                                                <span className="ic-search-state">
                                                                    <span aria-hidden="true">◷</span> Planned, not run
                                                                </span>
                                                            </>
                                                        )}
                                                        {section.id === 'question' && draft.origins.question && (
                                                            <p className="ic-origin-note">
                                                                Supplied by: {draft.origins.question}
                                                            </p>
                                                        )}
                                                        {section.id === 'criteria' && draft.origins.criteria && (
                                                            <p className="ic-origin-note">
                                                                Supplied by: {draft.origins.criteria}
                                                            </p>
                                                        )}
                                                        {section.id === 'search' && draft.origins.concepts && (
                                                            <p className="ic-origin-note">
                                                                Supplied by: {draft.origins.concepts}
                                                            </p>
                                                        )}
                                                    </div>
                                                </section>
                                            );
                                        })}

                                        <ChatNotes notes={draft.notes} />
                                    </>
                                )}
                            </div>
                        </div>
                        {draft.mode !== 'none' && (
                            <div className="ic-composer-wrap">
                                <div className="ic-composer">
                                    <textarea
                                        aria-label="Message for the assistant"
                                        rows={2}
                                        placeholder="Add context — decisions still go in the draft sections above…"
                                        value={composer}
                                        onChange={(event) => setComposer(event.target.value)}
                                        onKeyDown={(event) => {
                                            if (
                                                event.key === 'Enter' &&
                                                !event.shiftKey &&
                                                !event.nativeEvent.isComposing
                                            ) {
                                                event.preventDefault();
                                                send();
                                            }
                                        }}
                                    />
                                    <button
                                        className="ic-send"
                                        type="button"
                                        disabled={!composer.trim()}
                                        aria-label="Send message"
                                        onClick={send}
                                    >
                                        ↑
                                    </button>
                                </div>
                                <div className="ic-composer-hint">Scripted responses · No model connection</div>
                            </div>
                        )}
                    </>
                )}
            </main>

            <aside aria-label="Protocol outline" className={`ic-outline${showOutline ? ' ic-outline-open' : ''}`}>
                <div className="ic-outline-kicker">
                    <span aria-hidden="true">▤</span> PROTOCOL
                </div>
                <h2>Draft outline</h2>
                {draftBlockers.length > 0 && draft.mode !== 'none' && (
                    <div className="ic-outline-blockers">
                        <h3>
                            Next decision <span className="ic-blocker-count">{draftBlockers.length} remaining</span>
                        </h3>
                        <button
                            type="button"
                            className="ic-next-decision"
                            onClick={() => goToSection(draftBlockers[0].section)}
                        >
                            {draftBlockers[0].text}
                        </button>
                        {draftBlockers.length > 1 && (
                            <details className="ic-all-blockers">
                                <summary>Show all {draftBlockers.length} decisions</summary>
                                <ul>
                                    {draftBlockers.slice(1).map((blocker) => (
                                        <li key={blocker.text}>
                                            <button type="button" onClick={() => goToSection(blocker.section)}>
                                                {blocker.text}
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            </details>
                        )}
                    </div>
                )}
                <ol className="ic-steps">
                    {sections.map((section, index) => {
                        const state = sectionState(draft, section.id);
                        const current = view === 'preview' ? section.id === 'preview' : activeSection === section.id;
                        return (
                            <li key={section.id}>
                                <button
                                    type="button"
                                    aria-current={current ? 'step' : undefined}
                                    disabled={draft.mode === 'none' && section.id !== 'type'}
                                    onClick={() => goToSection(section.id)}
                                >
                                    <span className="ic-step-number" aria-hidden="true">
                                        {state.tone === 'accepted' && section.id !== 'preview' ? '✓' : index + 1}
                                    </span>
                                    <span>
                                        {section.label}
                                        <small>{state.label}</small>
                                    </span>
                                </button>
                            </li>
                        );
                    })}
                </ol>
                <div className="ic-outline-note">
                    <span aria-hidden="true">◇</span>
                    <div>
                        <strong>Human approval</strong>
                        <p>Review your choices in the preview. Approval in this prototype is simulated only.</p>
                    </div>
                </div>
                <button type="button" className="ic-primary ic-outline-action" onClick={openPreview}>
                    {view === 'preview' ? 'Preview open' : 'Preview protocol'}
                </button>
                <div className="ic-storage">
                    <i /> {savedLocally ? 'Drafts saved in this browser' : 'Drafts in this session'}
                </div>
            </aside>
        </div>
    );
}
