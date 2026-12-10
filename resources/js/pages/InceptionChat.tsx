import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import { ConversationDivider } from '../components/chatcn-conversation-divider';
import '../components/inception-chat.css';

const templates = [
    { id: 'Systematic', icon: '≡', description: 'Answer a focused question with a reproducible method.' },
    { id: 'Scoping', icon: '⊞', description: 'Map the literature, concepts and gaps in an area.' },
    { id: 'Rapid', icon: '↗', description: 'Answer a focused question within stated shortcuts.' },
] as const;

const steps = ['Review type', 'Research question', 'Eligibility', 'Search plan', 'Preview'] as const;
const sampleBrief =
    'I want to review how UAV multispectral weed segmentation holds up when spectral bands are missing or misaligned, or when the sensor changes.';
const sampleQuestion =
    'How do missing bands, band misregistration, and sensor changes affect UAV multispectral weed segmentation performance?';
const sampleCriteria =
    'Include empirical UAV studies that report a segmentation metric under a sensor change or spectral fault. Exclude studies without a measured segmentation outcome.';
const sampleQuery = '("weed segmentation" OR "weed mapping") AND (UAV OR drone) AND multispectral';

type Template = (typeof templates)[number]['id'];
type Note = { text: string; reply: string; step: number };
type Draft = {
    id: string;
    title: string;
    brief: string;
    example: boolean;
    assisted: boolean;
    step: number;
    completed: number;
    template: Template | '';
    question: string | null;
    criteria: string | null;
    synthetic: 'Include' | 'Exclude' | '';
    query: string | null;
    language: 'Unrestricted' | 'English only' | '';
    notes: Note[];
};
type Desk = { drafts: Draft[]; selected: string };

function makeDraft(id: string, example = false): Draft {
    return {
        id,
        title: example ? 'UAV weed segmentation' : 'Untitled review',
        brief: example ? sampleBrief : '',
        example,
        assisted: example,
        step: 0,
        completed: 0,
        template: '',
        question: null,
        criteria: null,
        synthetic: '',
        query: null,
        language: '',
        notes: [],
    };
}

const initialDesk: Desk = { drafts: [makeDraft('example', true)], selected: 'example' };
const storageKey = 'nexus-inception-chat-wireframe-v1';

function proposalQuestion(draft: Draft) {
    return (
        draft.question ??
        (draft.assisted
            ? draft.example
                ? sampleQuestion
                : `What does the available evidence show about this topic: ${draft.title}?`
            : '')
    );
}

function proposalCriteria(draft: Draft) {
    return draft.criteria ?? (draft.assisted && draft.example ? sampleCriteria : '');
}

function proposalQuery(draft: Draft) {
    return draft.query ?? (draft.assisted && draft.example ? sampleQuery : '');
}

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

function DraftSummary({ draft }: { draft: Draft }) {
    const values = [
        ['Review type', draft.template],
        ['Question', draft.question],
        ['Criteria', draft.criteria],
        ...(draft.synthetic ? [['Synthetic faults', draft.synthetic]] : []),
        ['Planned query', draft.query],
        ['Languages', draft.language === 'Unrestricted' ? 'No language restriction' : draft.language],
    ];
    return (
        <dl className="ic-summary">
            {values.map(([label, value]) => (
                <div key={label}>
                    <dt>{label}</dt>
                    <dd>{value}</dd>
                </div>
            ))}
        </dl>
    );
}

export default function InceptionChat() {
    const [desk, setDesk] = useState(initialDesk);
    const [loaded, setLoaded] = useState(false);
    const [savedLocally, setSavedLocally] = useState(false);
    const [composer, setComposer] = useState('');
    const [error, setError] = useState('');
    const [showOutline, setShowOutline] = useState(false);
    const conversation = useRef<HTMLDivElement>(null);
    const heading = useRef<HTMLHeadingElement>(null);
    const focusStep = useRef(false);
    const draft = desk.drafts.find(({ id }) => id === desk.selected) ?? desk.drafts[0];
    const confirmed = draft.step === 5;

    useEffect(() => {
        try {
            const raw = localStorage.getItem(storageKey);
            if (raw) {
                const saved = JSON.parse(raw) as Desk;
                if (saved.drafts?.some(({ id }) => id === saved.selected)) setDesk(saved);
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
        const scroll = conversation.current;
        if (scroll) scroll.scrollTop = draft.step === 0 && !draft.notes.length ? 0 : scroll.scrollHeight;
        if (focusStep.current) {
            heading.current?.focus({ preventScroll: true });
            focusStep.current = false;
        }
    }, [draft.id, draft.step, draft.notes.length, draft.brief]);

    function update(changes: Partial<Draft>) {
        setDesk((current) => ({
            ...current,
            drafts: current.drafts.map((item) => (item.id === draft.id ? { ...item, ...changes } : item)),
        }));
    }

    function openDraft(id: string) {
        setDesk((current) => ({ ...current, selected: id }));
        setComposer('');
        setError('');
    }

    function newDraft() {
        const item = makeDraft(crypto.randomUUID());
        setDesk((current) => ({ selected: item.id, drafts: [...current.drafts, item] }));
        setComposer('');
        setError('');
    }

    function startBrief(brief: string, assisted: boolean) {
        const title = brief.trim().split(/\s+/).slice(0, 8).join(' ');
        update({ brief, assisted, title: assisted ? title : 'Manual review' });
        setComposer('');
        setError('');
    }

    function send() {
        const text = composer.trim();
        if (!text) return;
        if (!draft.brief) {
            startBrief(text, true);
            return;
        }
        const reply =
            draft.step === 4
                ? 'You can reopen any section from the outline before confirming.'
                : `Your message stays in this conversation. Use the ${steps[draft.step]?.toLowerCase()} card to put a decision in the draft.`;
        update({ notes: [...draft.notes, { text, reply, step: draft.step }] });
        setComposer('');
    }

    function advance() {
        if (draft.step === 0 && !draft.template) {
            setError('Choose a review type to continue.');
            return;
        }
        if (draft.step === 1 && !proposalQuestion(draft).trim()) {
            setError('Enter a research question.');
            return;
        }
        if (draft.step === 2 && (!proposalCriteria(draft).trim() || (draft.example && !draft.synthetic))) {
            setError('Enter your criteria and answer any scope question to continue.');
            return;
        }
        if (draft.step === 3 && (!proposalQuery(draft).trim() || !draft.language)) {
            setError('Enter a planned query and choose a language rule.');
            return;
        }
        focusStep.current = true;
        update({
            step: draft.step + 1,
            completed: Math.max(draft.completed, draft.step + 1),
            ...(draft.step === 1 ? { question: proposalQuestion(draft).trim() } : {}),
            ...(draft.step === 2 ? { criteria: proposalCriteria(draft).trim() } : {}),
            ...(draft.step === 3 ? { query: proposalQuery(draft).trim() } : {}),
        });
        setError('');
    }

    function editStep(step: number) {
        setError('');
        setShowOutline(false);
        if (step === draft.step) return;
        focusStep.current = true;
        update({ step, completed: Math.min(draft.completed, step) });
    }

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
                    {desk.drafts.map((item) => (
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
                                    {item.step === 5 ? 'Demo confirmed' : item.example ? 'Example draft' : 'Inception'}
                                </small>
                            </span>
                        </button>
                    ))}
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
                    <span className="ic-demo">
                        <i /> Scripted demo
                    </span>
                </header>
                <div className="ic-conversation" ref={conversation}>
                    <div className="ic-transcript">
                        <div className="ic-intro">
                            <div className="ic-eyebrow">REVIEW DESIGN</div>
                            <h1>Build your protocol</h1>
                            <p>Start with a brief, then shape the review one decision at a time.</p>
                        </div>
                        {!draft.brief ? (
                            <section className="ic-starter">
                                <h2>How would you like to start?</h2>
                                <p>Paste your own brief below, or step through the sample to see how decisions work.</p>
                                <div className="ic-actions">
                                    <button
                                        type="button"
                                        className="ic-primary"
                                        onClick={() => {
                                            update({ ...makeDraft(draft.id, true) });
                                            setComposer('');
                                        }}
                                    >
                                        Use example brief <span aria-hidden="true">↗</span>
                                    </button>
                                    <button
                                        type="button"
                                        className="ic-secondary"
                                        onClick={() => startBrief('I’ll enter my own protocol decisions.', false)}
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
                                <ol className="ic-decision-history" aria-label="Reviewed decisions">
                                    {steps.slice(0, Math.min(draft.completed, 4)).map((step, index) => (
                                        <li key={step}>
                                            <ChatNotes notes={draft.notes.filter((note) => note.step === index)} />
                                            <button type="button" disabled={confirmed} onClick={() => editStep(index)}>
                                                <span aria-hidden="true">✓ </span>
                                                {step} reviewed
                                            </button>
                                        </li>
                                    ))}
                                </ol>
                                <div className="ic-assistant-turn">
                                    <span className="ic-assistant-icon" aria-hidden="true">
                                        ✦
                                    </span>
                                    <div className="ic-assistant-body">
                                        <div className="ic-speaker">
                                            {draft.assisted ? 'Inception assistant' : 'Inception guide'}
                                        </div>
                                        <p className="ic-prompt">
                                            {
                                                [
                                                    draft.example
                                                        ? 'A systematic review fits your goal of comparing performance across studies. Choose the type that matches what you want to learn.'
                                                        : 'Choose the type that matches what you want your review to answer.',
                                                    draft.assisted
                                                        ? 'Here’s a starting question. Keep it or edit the wording before adding it to your draft.'
                                                        : 'What question should the review answer?',
                                                    draft.example
                                                        ? 'One decision changes your scope: should studies with simulated sensor faults count alongside real sensor failures?'
                                                        : 'Describe which studies qualify and which should be excluded.',
                                                    'Record the planned query and language rule. Approving this step records your plan.',
                                                    'Check the decisions that will appear in your protocol. You can still edit any section.',
                                                    'Your demo protocol is ready to read back.',
                                                ][draft.step]
                                            }
                                        </p>
                                        <section className="ic-card" aria-labelledby="ic-card-title" key={draft.step}>
                                            <div className="ic-card-inner">
                                                <div className="ic-card-meta">
                                                    {confirmed ? 'DEMO RECEIPT' : `STEP 0${draft.step + 1} / 05`}
                                                </div>
                                                <h2 id="ic-card-title" tabIndex={-1} ref={heading}>
                                                    {confirmed
                                                        ? 'Protocol confirmed in this demo'
                                                        : [
                                                              'Choose a review type',
                                                              'Shape your research question',
                                                              'Set the eligibility rules',
                                                              'Plan the search',
                                                              'Review your protocol',
                                                          ][draft.step]}
                                                </h2>
                                                {draft.step === 0 && (
                                                    <div
                                                        className="ic-template-grid"
                                                        role="group"
                                                        aria-label="Review type"
                                                    >
                                                        {templates.map((item) => (
                                                            <button
                                                                type="button"
                                                                key={item.id}
                                                                aria-pressed={draft.template === item.id}
                                                                className="ic-template"
                                                                onClick={() => {
                                                                    update({ template: item.id });
                                                                    setError('');
                                                                }}
                                                            >
                                                                <span className="ic-template-icon" aria-hidden="true">
                                                                    {item.icon}
                                                                </span>
                                                                <strong>{item.id}</strong>
                                                                <span>{item.description}</span>
                                                                {draft.example && item.id === 'Systematic' && (
                                                                    <small>Suggested for your brief</small>
                                                                )}
                                                            </button>
                                                        ))}
                                                    </div>
                                                )}
                                                {draft.step === 0 && draft.template === 'Rapid' && (
                                                    <p className="ic-inline-note">
                                                        Specify and justify any rapid-review shortcuts in the
                                                        eligibility step.
                                                    </p>
                                                )}
                                                {draft.step === 1 && (
                                                    <label className="ic-field">
                                                        Research question
                                                        <textarea
                                                            value={proposalQuestion(draft)}
                                                            onChange={(event) =>
                                                                update({ question: event.target.value })
                                                            }
                                                            rows={3}
                                                        />
                                                    </label>
                                                )}
                                                {draft.step === 2 && (
                                                    <>
                                                        <label className="ic-field">
                                                            Inclusion and exclusion criteria
                                                            <textarea
                                                                value={proposalCriteria(draft)}
                                                                onChange={(event) =>
                                                                    update({ criteria: event.target.value })
                                                                }
                                                                rows={3}
                                                            />
                                                        </label>
                                                        {draft.example && (
                                                            <fieldset className="ic-choices">
                                                                <legend>Include studies with simulated faults?</legend>
                                                                {(['Include', 'Exclude'] as const).map((choice) => (
                                                                    <label key={choice}>
                                                                        <input
                                                                            type="radio"
                                                                            name="synthetic"
                                                                            checked={draft.synthetic === choice}
                                                                            onChange={() =>
                                                                                update({ synthetic: choice })
                                                                            }
                                                                        />
                                                                        {choice}
                                                                    </label>
                                                                ))}
                                                            </fieldset>
                                                        )}
                                                    </>
                                                )}
                                                {draft.step === 3 && (
                                                    <>
                                                        <label className="ic-field">
                                                            Planned search query
                                                            <textarea
                                                                value={proposalQuery(draft)}
                                                                onChange={(event) =>
                                                                    update({ query: event.target.value })
                                                                }
                                                                rows={3}
                                                            />
                                                        </label>
                                                        <label className="ic-field">
                                                            Language rule
                                                            <select
                                                                value={draft.language}
                                                                onChange={(event) =>
                                                                    update({
                                                                        language: event.target
                                                                            .value as Draft['language'],
                                                                    })
                                                                }
                                                            >
                                                                <option value="">Choose a language rule</option>
                                                                <option value="Unrestricted">
                                                                    No language restriction
                                                                </option>
                                                                <option value="English only">English only</option>
                                                            </select>
                                                        </label>
                                                    </>
                                                )}
                                                {draft.step >= 3 && (
                                                    <div className="ic-search-state">
                                                        <span aria-hidden="true">◷</span> Planned, not run
                                                    </div>
                                                )}
                                                {draft.step >= 4 && <DraftSummary draft={draft} />}
                                                {error && (
                                                    <p role="alert" className="ic-error">
                                                        {error}
                                                    </p>
                                                )}
                                            </div>
                                            {!confirmed && (
                                                <div className="ic-card-footer">
                                                    <span>
                                                        {draft.step === 4
                                                            ? 'Confirmation is simulated'
                                                            : 'Your choice goes into the draft'}
                                                    </span>
                                                    <button type="button" className="ic-primary" onClick={advance}>
                                                        {
                                                            [
                                                                'Use this review type',
                                                                'Save question',
                                                                'Save eligibility',
                                                                'Save search plan',
                                                                'Confirm demo protocol',
                                                            ][draft.step]
                                                        }{' '}
                                                        <span aria-hidden="true">→</span>
                                                    </button>
                                                </div>
                                            )}
                                        </section>
                                    </div>
                                </div>
                                <ChatNotes
                                    notes={draft.notes.filter((note) => note.step === (confirmed ? 4 : draft.step))}
                                />
                            </>
                        )}
                    </div>
                </div>
                {!confirmed && (draft.assisted || !draft.brief) && (
                    <div className="ic-composer-wrap">
                        <div className="ic-composer">
                            <textarea
                                aria-label={draft.brief ? 'Message for the assistant' : 'Research brief'}
                                rows={2}
                                placeholder={
                                    draft.brief ? 'Add context or ask about this step…' : 'Paste your research brief…'
                                }
                                value={composer}
                                onChange={(event) => setComposer(event.target.value)}
                                onKeyDown={(event) => {
                                    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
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
            </main>

            <aside aria-label="Protocol outline" className={`ic-outline${showOutline ? ' ic-outline-open' : ''}`}>
                <div className="ic-outline-kicker">
                    <span aria-hidden="true">▤</span> PROTOCOL
                </div>
                <h2>Draft outline</h2>
                <div className="ic-progress-label">
                    <span>{Math.min(draft.completed, 4)} of 4 sections ready</span>
                    <span>{Math.min(draft.completed, 4) * 25}%</span>
                </div>
                <progress max={4} value={Math.min(draft.completed, 4)} aria-label="Sections ready" />
                <ol className="ic-steps">
                    {steps.map((step, index) => {
                        const done = draft.completed > index;
                        const current = draft.brief && draft.step === index;
                        return (
                            <li key={step}>
                                <button
                                    type="button"
                                    aria-current={current ? 'step' : undefined}
                                    disabled={!draft.brief || confirmed || index > draft.completed}
                                    onClick={() => editStep(index)}
                                >
                                    <span className="ic-step-number">{done && !current ? '✓' : index + 1}</span>
                                    <span>
                                        {step}
                                        <small>{current ? 'In progress' : done ? 'Reviewed' : 'Pending'}</small>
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
                        <p>Review your choices and confirm the protocol yourself.</p>
                    </div>
                </div>
                <div className="ic-storage">
                    <i /> {savedLocally ? 'Drafts saved in this browser' : 'Drafts in this session'}
                </div>
            </aside>
        </div>
    );
}
