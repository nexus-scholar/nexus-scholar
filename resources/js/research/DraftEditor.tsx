import type { ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import {
    Select,
    SelectContent,
    SelectGroup,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';

import type { Snapshot } from './api';
import { goToSection } from './ui';

const sections = [
    ['review-details', 'Basics'],
    ['research-questions', 'Questions'],
    ['inclusion-criteria', 'Eligibility'],
    ['search-plan', 'Search plan'],
] as const;

export function DraftOutline() {
    return (
        <nav
            aria-label="Draft sections"
            className="min-w-0 rounded-xl border border-border bg-card p-3 xl:sticky xl:top-32 xl:col-start-2 xl:row-start-1"
        >
            <p className="mb-2 px-2 font-serif text-xl">Draft outline</p>
            <div className="flex flex-wrap gap-1 xl:flex-col">
                {sections.map(([target, label]) => (
                    <Button
                        key={target}
                        type="button"
                        variant="ghost"
                        className="justify-start"
                        onClick={() => goToSection(target)}
                    >
                        {label}
                    </Button>
                ))}
            </div>
        </nav>
    );
}

function TextField({
    id,
    label,
    value,
    onChange,
    multiline = false,
}: {
    id: string;
    label: string;
    value: string;
    onChange: (value: string) => void;
    multiline?: boolean;
}) {
    return (
        <Field>
            <FieldLabel htmlFor={id}>{label}</FieldLabel>
            {multiline ? (
                <Textarea id={id} rows={3} value={value} onChange={(e) => onChange(e.target.value)} />
            ) : (
                <Input id={id} value={value} onChange={(e) => onChange(e.target.value)} />
            )}
        </Field>
    );
}

function SelectField({
    id,
    label,
    value,
    items,
    onChange,
}: {
    id: string;
    label: string;
    value: string;
    items: { value: string; label: string }[];
    onChange: (value: string) => void;
}) {
    const labels = Object.fromEntries(items.map((item) => [item.value, item.label]));
    return (
        <Field>
            <FieldLabel htmlFor={id}>{label}</FieldLabel>
            <Select value={value} items={labels} onValueChange={(next) => onChange(next ?? '')}>
                <SelectTrigger id={id} className="w-full">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent>
                    <SelectGroup>
                        {items.map((item) => (
                            <SelectItem key={item.value} value={item.value}>
                                {item.label}
                            </SelectItem>
                        ))}
                    </SelectGroup>
                </SelectContent>
            </Select>
        </Field>
    );
}

function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
    return (
        <Card id={id} tabIndex={-1} className="scroll-mt-40 gap-4 sm:scroll-mt-32">
            <CardHeader>
                <CardTitle role="heading" aria-level={2}>
                    {title}
                </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">{children}</CardContent>
        </Card>
    );
}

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
        <fieldset disabled={disabled} className="flex min-w-0 flex-col gap-4 disabled:opacity-75">
            <legend className="sr-only">Draft editor</legend>

            <Section id="review-details" title="Basics">
                {(
                    [
                        ['title', 'Title'],
                        ['lead_researcher', 'Lead researcher'],
                        ['unit_of_analysis', 'Unit of analysis'],
                        ['epistemological_rationale', 'Epistemological rationale'],
                        ['project_slug', 'Project slug'],
                    ] as const
                ).map(([key, label]) => (
                    <TextField
                        key={key}
                        id={`draft-${key}`}
                        label={label}
                        value={text(key)}
                        multiline={key === 'epistemological_rationale'}
                        onChange={(v) => onChange(key, v)}
                    />
                ))}
            </Section>

            <Section id="research-questions" title="Research questions">
                {questions.map((q, i) => (
                    <FieldSet key={q.row_id} className="gap-3 rounded-xl border border-border p-4">
                        <FieldLegend>Question {i + 1}</FieldLegend>
                        <TextField
                            id={`question-${q.row_id}-text`}
                            label="Question"
                            value={q.text}
                            onChange={(v) => updateQuestion(i, { text: v })}
                        />
                        <TextField
                            id={`question-${q.row_id}-facet`}
                            label="Target facet"
                            value={q.target_facet ?? ''}
                            onChange={(v) => updateQuestion(i, { target_facet: v })}
                        />
                        <TextField
                            id={`question-${q.row_id}-evidence`}
                            label="Required evidence type"
                            value={q.required_evidence_type ?? ''}
                            onChange={(v) => updateQuestion(i, { required_evidence_type: v })}
                        />
                        <TextField
                            id={`question-${q.row_id}-synthesis`}
                            label="Synthesis type (optional)"
                            value={q.synthesis_type ?? ''}
                            onChange={(v) => updateQuestion(i, { synthesis_type: v || null })}
                        />
                        <div className="flex flex-wrap gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                disabled={i === 0}
                                onClick={() => {
                                    const next = [...questions];
                                    [next[i - 1], next[i]] = [next[i], next[i - 1]];
                                    onChange('research_questions', next);
                                }}
                            >
                                Move up
                            </Button>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                disabled={i === questions.length - 1}
                                onClick={() => {
                                    const next = [...questions];
                                    [next[i], next[i + 1]] = [next[i + 1], next[i]];
                                    onChange('research_questions', next);
                                }}
                            >
                                Move down
                            </Button>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => {
                                    if (!window.confirm('Remove this question and its links from all criteria?'))
                                        return;
                                    onRemoveQuestion(i);
                                }}
                            >
                                Remove
                            </Button>
                        </div>
                        <small className="break-all">Stable ID: {q.row_id}</small>
                    </FieldSet>
                ))}
                <Button
                    type="button"
                    variant="outline"
                    className="justify-self-start"
                    onClick={() =>
                        onChange('research_questions', [...questions, { row_id: crypto.randomUUID(), text: '' }])
                    }
                >
                    Add question
                </Button>
            </Section>

            {(['inclusion_criteria', 'exclusion_criteria'] as const).map((key) => (
                <Section
                    key={key}
                    id={key.replaceAll('_', '-')}
                    title={key === 'inclusion_criteria' ? 'Inclusion criteria' : 'Exclusion criteria'}
                >
                    {(intent[key] ?? []).map((c, i) => (
                        <FieldSet className="gap-3 rounded-xl border border-border p-4" key={i}>
                            <FieldLegend>Criterion {i + 1}</FieldLegend>
                            <TextField
                                id={`criterion-${key}-${i}-criterion`}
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
                                <TextField
                                    id={`criterion-${key}-${i}-reason`}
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
                                <Field key={q.row_id} orientation="horizontal" className="items-start">
                                    <Checkbox
                                        id={`criterion-${key}-${i}-rq-${q.row_id}`}
                                        checked={(c?.maps_to_rqs ?? []).includes(q.row_id)}
                                        onCheckedChange={(checked) =>
                                            onChange(
                                                key,
                                                (intent[key] ?? []).map((item, j) =>
                                                    j === i
                                                        ? {
                                                              ...item,
                                                              maps_to_rqs: checked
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
                                    <FieldLabel
                                        htmlFor={`criterion-${key}-${i}-rq-${q.row_id}`}
                                        className="min-w-0 flex-1 font-normal"
                                    >
                                        {n + 1}. {q.text || '(untitled)'}
                                    </FieldLabel>
                                </Field>
                            ))}
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="justify-self-start"
                                onClick={() =>
                                    onChange(
                                        key,
                                        (intent[key] ?? []).filter((_, n) => n !== i),
                                    )
                                }
                            >
                                Remove criterion
                            </Button>
                        </FieldSet>
                    ))}
                    <Button
                        type="button"
                        variant="outline"
                        className="justify-self-start"
                        onClick={() => onChange(key, [...(intent[key] ?? []), { criterion: '', maps_to_rqs: [] }])}
                    >
                        Add criterion
                    </Button>
                </Section>
            ))}

            <Section id="search-plan" title="Search plan">
                {(intent.core_concepts ?? []).map((c, i) => (
                    <FieldSet key={i} className="gap-3 rounded-xl border border-border p-4">
                        <FieldLegend>Concept {i + 1}</FieldLegend>
                        <TextField
                            id={`concept-${i}-concept`}
                            label="Concept"
                            value={c?.concept ?? ''}
                            onChange={(v) =>
                                onChange(
                                    'core_concepts',
                                    (intent.core_concepts ?? []).map((x, n) => (n === i ? { ...x, concept: v } : x)),
                                )
                            }
                        />
                        <TextField
                            id={`concept-${i}-synonyms`}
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
                        <SelectField
                            id={`concept-${i}-operator`}
                            label="Synonym operator"
                            value={c?.boolean_operator ?? 'template'}
                            items={[
                                { value: 'template', label: 'Template default' },
                                { value: 'OR', label: 'OR' },
                                { value: 'AND', label: 'AND' },
                            ]}
                            onChange={(v) =>
                                onChange(
                                    'core_concepts',
                                    (intent.core_concepts ?? []).map((x, n) =>
                                        n === i ? { ...x, boolean_operator: v === 'template' ? null : v } : x,
                                    ),
                                )
                            }
                        />
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="justify-self-start"
                            onClick={() =>
                                onChange(
                                    'core_concepts',
                                    (intent.core_concepts ?? []).filter((_, n) => n !== i),
                                )
                            }
                        >
                            Remove concept
                        </Button>
                    </FieldSet>
                ))}
                <Button
                    type="button"
                    variant="outline"
                    className="justify-self-start"
                    onClick={() =>
                        onChange('core_concepts', [...(intent.core_concepts ?? []), { concept: '', synonyms: [] }])
                    }
                >
                    Add concept
                </Button>
                <TextField
                    id="draft-target-databases"
                    label="Target databases (one per line)"
                    multiline
                    value={((intent.target_databases as string[] | undefined) ?? []).join('\n')}
                    onChange={(v) => onChange('target_databases', v.split('\n'))}
                />
                {(['start_year', 'end_year'] as const).map((k) => (
                    <Field key={k}>
                        <FieldLabel htmlFor={`draft-${k}`}>{k === 'start_year' ? 'Start year' : 'End year'}</FieldLabel>
                        <Input
                            id={`draft-${k}`}
                            type="number"
                            value={typeof intent[k] === 'number' ? String(intent[k]) : ''}
                            onChange={(e) => onChange(k, e.target.value ? Number(e.target.value) : undefined)}
                        />
                    </Field>
                ))}
                <SelectField
                    id="draft-language-scope"
                    label="Language scope"
                    value={intent.language_scope?.mode ?? 'default'}
                    items={[
                        { value: 'default', label: 'Inherit template default' },
                        { value: 'unrestricted', label: 'No language restriction' },
                        { value: 'restricted', label: 'Restricted languages' },
                    ]}
                    onChange={(v) =>
                        onChange(
                            'language_scope',
                            v === 'default'
                                ? undefined
                                : v === 'unrestricted'
                                  ? { mode: 'unrestricted' }
                                  : { mode: 'restricted', languages: ['en'] },
                        )
                    }
                />
                {intent.language_scope?.mode === 'restricted' && (
                    <TextField
                        id="draft-language-codes"
                        label="Language codes (one per line)"
                        multiline
                        value={(intent.language_scope.languages ?? []).join('\n')}
                        onChange={(v) => onChange('language_scope', { mode: 'restricted', languages: v.split('\n') })}
                    />
                )}
            </Section>
        </fieldset>
    );
}
