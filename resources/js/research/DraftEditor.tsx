import type { Snapshot } from './api';
import { button, Field, goToSection, input } from './ui';

const sections = [
    ['review-details', 'Basics'],
    ['research-questions', 'Questions'],
    ['inclusion-criteria', 'Eligibility'],
    ['search-plan', 'Search plan'],
] as const;

export default function DraftEditor({
    snapshot,
    disabled,
    onChange,
    onRemoveQuestion,
}: {
    snapshot: Snapshot;
    disabled: boolean;
    onChange: (field: string, value: unknown) => void;
    onRemoveQuestion: (index: number) => void;
}) {
    const intent = snapshot.intent;
    const questions = intent.research_questions ?? [];
    const text = (key: string) => (typeof intent[key] === 'string' ? (intent[key] as string) : '');
    const updateQuestion = (index: number, changes: Record<string, unknown>) =>
        onChange(
            'research_questions',
            questions.map((q, i) => (i === index ? { ...q, ...changes } : q)),
        );

    return (
        <>
            <nav
                aria-label="Draft sections"
                className="sticky top-[106px] z-10 -mx-1 -mt-2 flex gap-1 overflow-x-auto bg-[#f6f7fa]/95 p-1 backdrop-blur-md sm:top-[65px]"
            >
                {sections.map(([target, label]) => (
                    <button
                        key={target}
                        type="button"
                        className="min-h-10 shrink-0 rounded-lg px-2.5 text-sm font-medium text-zinc-600 hover:bg-indigo-50 hover:text-indigo-800"
                        onClick={() => goToSection(target)}
                    >
                        {label}
                    </button>
                ))}
            </nav>
            <fieldset disabled={disabled} className="grid min-w-0 gap-4 disabled:opacity-75">
                <legend className="sr-only">Draft editor</legend>

                <section
                    id="review-details"
                    tabIndex={-1}
                    className="min-w-0 rounded-xl bg-white p-4 scroll-mt-40 sm:p-7 sm:scroll-mt-32 grid gap-4"
                >
                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">Basics</h2>
                    {(
                        [
                            ['title', 'Title'],
                            ['lead_researcher', 'Lead researcher'],
                            ['unit_of_analysis', 'Unit of analysis'],
                            ['epistemological_rationale', 'Epistemological rationale'],
                            ['project_slug', 'Project slug'],
                        ] as const
                    ).map(([key, label]) => (
                        <Field
                            key={key}
                            label={label}
                            value={text(key)}
                            multiline={key === 'epistemological_rationale'}
                            onChange={(v) => onChange(key, v)}
                        />
                    ))}
                </section>

                <section
                    id="research-questions"
                    tabIndex={-1}
                    className="min-w-0 rounded-xl bg-white p-4 scroll-mt-40 sm:p-7 sm:scroll-mt-32 grid gap-4"
                >
                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">Research questions</h2>
                    {questions.map((q, i) => (
                        <fieldset
                            key={q.row_id}
                            className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]"
                        >
                            <legend className="font-medium text-zinc-700">Question {i + 1}</legend>
                            <Field label="Question" value={q.text} onChange={(v) => updateQuestion(i, { text: v })} />
                            <Field
                                label="Target facet"
                                value={q.target_facet ?? ''}
                                onChange={(v) => updateQuestion(i, { target_facet: v })}
                            />
                            <Field
                                label="Required evidence type"
                                value={q.required_evidence_type ?? ''}
                                onChange={(v) => updateQuestion(i, { required_evidence_type: v })}
                            />
                            <Field
                                label="Synthesis type (optional)"
                                value={q.synthesis_type ?? ''}
                                onChange={(v) => updateQuestion(i, { synthesis_type: v || null })}
                            />
                            <div className="flex flex-wrap gap-2">
                                <button
                                    className={button}
                                    disabled={i === 0}
                                    onClick={() => {
                                        const next = [...questions];
                                        [next[i - 1], next[i]] = [next[i], next[i - 1]];
                                        onChange('research_questions', next);
                                    }}
                                >
                                    Move up
                                </button>
                                <button
                                    className={button}
                                    disabled={i === questions.length - 1}
                                    onClick={() => {
                                        const next = [...questions];
                                        [next[i], next[i + 1]] = [next[i + 1], next[i]];
                                        onChange('research_questions', next);
                                    }}
                                >
                                    Move down
                                </button>
                                <button
                                    className={button}
                                    onClick={() => {
                                        if (!window.confirm('Remove this question and its links from all criteria?'))
                                            return;
                                        onRemoveQuestion(i);
                                    }}
                                >
                                    Remove
                                </button>
                            </div>
                            <small className="break-all">Stable ID: {q.row_id}</small>
                        </fieldset>
                    ))}
                    <button
                        className={`${button} justify-self-start`}
                        onClick={() =>
                            onChange('research_questions', [...questions, { row_id: crypto.randomUUID(), text: '' }])
                        }
                    >
                        Add question
                    </button>
                </section>

                {(['inclusion_criteria', 'exclusion_criteria'] as const).map((key) => (
                    <section
                        id={key.replaceAll('_', '-')}
                        tabIndex={-1}
                        className="min-w-0 rounded-xl bg-white p-4 scroll-mt-40 sm:p-7 sm:scroll-mt-32 grid gap-4"
                        key={key}
                    >
                        <h2 className="text-base font-semibold tracking-tight text-zinc-950">
                            {key === 'inclusion_criteria' ? 'Inclusion criteria' : 'Exclusion criteria'}
                        </h2>
                        {(intent[key] ?? []).map((c, i) => (
                            <fieldset
                                className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]"
                                key={i}
                            >
                                <legend className="font-medium text-zinc-700">Criterion {i + 1}</legend>
                                <Field
                                    label="Criterion"
                                    value={c?.criterion ?? ''}
                                    onChange={(v) =>
                                        onChange(
                                            key,
                                            (intent[key] ?? []).map((item, n) =>
                                                n === i ? { ...item, criterion: v } : item,
                                            ),
                                        )
                                    }
                                />
                                {key === 'exclusion_criteria' && (
                                    <Field
                                        label="Reason category"
                                        value={c?.reason_category ?? ''}
                                        onChange={(v) =>
                                            onChange(
                                                key,
                                                (intent[key] ?? []).map((item, n) =>
                                                    n === i ? { ...item, reason_category: v || null } : item,
                                                ),
                                            )
                                        }
                                    />
                                )}
                                <span className="text-sm font-medium">Links to questions</span>
                                {questions.map((q, n) => (
                                    <label key={q.row_id} className="flex min-w-0 gap-2 text-sm">
                                        <input
                                            type="checkbox"
                                            className="mt-0.5 size-4 shrink-0 accent-zinc-900"
                                            checked={(c?.maps_to_rqs ?? []).includes(q.row_id)}
                                            onChange={(e) =>
                                                onChange(
                                                    key,
                                                    (intent[key] ?? []).map((item, j) =>
                                                        j === i
                                                            ? {
                                                                  ...item,
                                                                  maps_to_rqs: e.target.checked
                                                                      ? [...(item?.maps_to_rqs ?? []), q.row_id]
                                                                      : (item?.maps_to_rqs ?? []).filter(
                                                                            (x) => x !== q.row_id,
                                                                        ),
                                                              }
                                                            : item,
                                                    ),
                                                )
                                            }
                                        />
                                        <span className="min-w-0 break-words">
                                            {n + 1}. {q.text || '(untitled)'}
                                        </span>
                                    </label>
                                ))}
                                <button
                                    className={`${button} justify-self-start`}
                                    onClick={() =>
                                        onChange(
                                            key,
                                            (intent[key] ?? []).filter((_, n) => n !== i),
                                        )
                                    }
                                >
                                    Remove criterion
                                </button>
                            </fieldset>
                        ))}
                        <button
                            className={`${button} justify-self-start`}
                            onClick={() => onChange(key, [...(intent[key] ?? []), { criterion: '', maps_to_rqs: [] }])}
                        >
                            Add criterion
                        </button>
                    </section>
                ))}

                <section
                    id="search-plan"
                    tabIndex={-1}
                    className="min-w-0 rounded-xl bg-white p-4 scroll-mt-40 sm:p-7 sm:scroll-mt-32 grid gap-4"
                >
                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">Search plan</h2>
                    {(intent.core_concepts ?? []).map((c, i) => (
                        <fieldset
                            key={i}
                            className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]"
                        >
                            <legend className="font-medium text-zinc-700">Concept {i + 1}</legend>
                            <Field
                                label="Concept"
                                value={c?.concept ?? ''}
                                onChange={(v) =>
                                    onChange(
                                        'core_concepts',
                                        (intent.core_concepts ?? []).map((x, n) =>
                                            n === i ? { ...x, concept: v } : x,
                                        ),
                                    )
                                }
                            />
                            <Field
                                label="Synonyms (one per line)"
                                multiline
                                value={(c?.synonyms ?? []).join('\n')}
                                onChange={(v) =>
                                    onChange(
                                        'core_concepts',
                                        (intent.core_concepts ?? []).map((x, n) =>
                                            n === i ? { ...x, synonyms: v.split('\n') } : x,
                                        ),
                                    )
                                }
                            />
                            <label className="grid gap-1 text-sm">
                                Synonym operator
                                <select
                                    className={input}
                                    value={c?.boolean_operator ?? ''}
                                    onChange={(e) =>
                                        onChange(
                                            'core_concepts',
                                            (intent.core_concepts ?? []).map((x, n) =>
                                                n === i ? { ...x, boolean_operator: e.target.value || null } : x,
                                            ),
                                        )
                                    }
                                >
                                    <option value="">Template default</option>
                                    <option>OR</option>
                                    <option>AND</option>
                                </select>
                            </label>
                            <button
                                className={`${button} justify-self-start`}
                                onClick={() =>
                                    onChange(
                                        'core_concepts',
                                        (intent.core_concepts ?? []).filter((_, n) => n !== i),
                                    )
                                }
                            >
                                Remove concept
                            </button>
                        </fieldset>
                    ))}
                    <button
                        className={`${button} justify-self-start`}
                        onClick={() =>
                            onChange('core_concepts', [...(intent.core_concepts ?? []), { concept: '', synonyms: [] }])
                        }
                    >
                        Add concept
                    </button>
                    <Field
                        label="Target databases (one per line)"
                        multiline
                        value={((intent.target_databases as string[] | undefined) ?? []).join('\n')}
                        onChange={(v) => onChange('target_databases', v.split('\n'))}
                    />
                    {(['start_year', 'end_year'] as const).map((k) => (
                        <label key={k} className="grid gap-1 text-sm">
                            {k === 'start_year' ? 'Start year' : 'End year'}
                            <input
                                className={input}
                                type="number"
                                value={typeof intent[k] === 'number' ? String(intent[k]) : ''}
                                onChange={(e) => onChange(k, e.target.value ? Number(e.target.value) : undefined)}
                            />
                        </label>
                    ))}
                    <label className="grid gap-1 text-sm">
                        Language scope
                        <select
                            className={input}
                            value={intent.language_scope?.mode ?? 'default'}
                            onChange={(e) =>
                                onChange(
                                    'language_scope',
                                    e.target.value === 'default'
                                        ? undefined
                                        : e.target.value === 'unrestricted'
                                          ? { mode: 'unrestricted' }
                                          : { mode: 'restricted', languages: ['en'] },
                                )
                            }
                        >
                            <option value="default">Inherit template default</option>
                            <option value="unrestricted">No language restriction</option>
                            <option value="restricted">Restricted languages</option>
                        </select>
                    </label>
                    {intent.language_scope?.mode === 'restricted' && (
                        <Field
                            label="Language codes (one per line)"
                            multiline
                            value={(intent.language_scope.languages ?? []).join('\n')}
                            onChange={(v) =>
                                onChange('language_scope', { mode: 'restricted', languages: v.split('\n') })
                            }
                        />
                    )}
                </section>
            </fieldset>
        </>
    );
}
