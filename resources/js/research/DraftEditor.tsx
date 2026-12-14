import { createContext, Fragment, useContext, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { ArrowDown, ArrowUp, Check, ChevronDown, Copy, Plus, Trash2 } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';

import { Button, buttonVariants } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { Textarea } from '@/components/ui/textarea';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';

import type { Snapshot } from './api';

const outlineSections = [
    ['review-details', 'Basics'],
    ['research-questions', 'Questions'],
    ['inclusion-criteria', 'Inclusion criteria'],
    ['exclusion-criteria', 'Exclusion criteria'],
    ['search-plan', 'Search plan'],
] as const;

// The editor used to be one disabled fieldset. Sections are now collapsible,
// and a fieldset would disable their toggle buttons too, so controls read the
// disabled state from context instead.
const EditorDisabled = createContext(false);

export function DraftOutline({
    openSection,
    onOpenSection,
}: {
    openSection: string;
    onOpenSection: (id: string) => void;
}) {
    return (
        <nav
            aria-label="Draft sections"
            className="min-w-0 rounded-xl border border-border bg-card p-3 xl:sticky xl:top-32 xl:col-start-2 xl:row-start-1"
        >
            <p className="mb-2 px-2 font-serif text-xl">Draft outline</p>
            <div className="flex flex-wrap gap-1 xl:flex-col">
                {outlineSections.map(([target, label]) => (
                    <Button
                        key={target}
                        type="button"
                        variant="ghost"
                        aria-current={openSection === target ? 'location' : undefined}
                        className={`justify-start ${openSection === target ? 'bg-muted text-foreground' : ''}`}
                        onClick={() => onOpenSection(target)}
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
    textareaClassName,
}: {
    id: string;
    label: string;
    value: string;
    onChange: (value: string) => void;
    multiline?: boolean;
    textareaClassName?: string;
}) {
    const disabled = useContext(EditorDisabled);
    return (
        <Field>
            <FieldLabel htmlFor={id}>{label}</FieldLabel>
            {multiline ? (
                <Textarea
                    id={id}
                    rows={3}
                    className={textareaClassName}
                    disabled={disabled}
                    value={value}
                    onChange={(e) => onChange(e.target.value)}
                />
            ) : (
                <Input id={id} disabled={disabled} value={value} onChange={(e) => onChange(e.target.value)} />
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
    const disabled = useContext(EditorDisabled);
    const labels = Object.fromEntries(items.map((item) => [item.value, item.label]));
    return (
        <Field>
            <FieldLabel htmlFor={id}>{label}</FieldLabel>
            <Select value={value} items={labels} onValueChange={(next) => onChange(next ?? '')}>
                <SelectTrigger id={id} className="w-full" disabled={disabled}>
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

function IconAction({
    label,
    icon: Icon,
    disabled = false,
    onClick,
    variant = 'ghost',
    size = 'icon-sm',
}: {
    label: string;
    icon: LucideIcon;
    disabled?: boolean;
    onClick: () => void;
    variant?: 'ghost' | 'outline';
    size?: 'icon' | 'icon-sm';
}) {
    const locked = useContext(EditorDisabled);
    return (
        <Tooltip>
            <TooltipTrigger
                type="button"
                aria-label={label}
                disabled={disabled || locked}
                onClick={onClick}
                className={buttonVariants({ variant, size })}
            >
                <Icon aria-hidden="true" />
            </TooltipTrigger>
            <TooltipContent>{label}</TooltipContent>
        </Tooltip>
    );
}

function StableId({ id }: { id: string }) {
    const disabled = useContext(EditorDisabled);
    const [copied, setCopied] = useState(false);
    return (
        <details className="text-xs text-muted-foreground">
            <summary className="w-fit cursor-pointer rounded-sm select-none hover:text-foreground">Stable ID</summary>
            <div className="mt-1 flex min-w-0 items-center gap-2">
                <code className="min-w-0 rounded bg-muted px-2 py-1 break-all">{id}</code>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    aria-label={copied ? 'Stable ID copied' : 'Copy stable ID'}
                    disabled={disabled}
                    onClick={() => {
                        void navigator.clipboard
                            .writeText(id)
                            .then(() => {
                                setCopied(true);
                                window.setTimeout(() => setCopied(false), 1500);
                            })
                            .catch(() => undefined);
                    }}
                >
                    {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
                </Button>
            </div>
        </details>
    );
}

function RowActions({ children }: { children: ReactNode }) {
    return (
        <div className="flex items-center gap-1 transition-opacity sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100">
            {children}
        </div>
    );
}

function Section({
    id,
    title,
    count,
    open,
    onToggle,
    children,
}: {
    id: string;
    title: string;
    count?: number;
    open: boolean;
    onToggle: () => void;
    children: ReactNode;
}) {
    const contentId = `${id}-content`;
    return (
        <Card id={id} tabIndex={-1} className="scroll-mt-40 gap-2 sm:scroll-mt-32">
            <CardHeader className="p-0">
                <CardTitle role="heading" aria-level={2} className="leading-snug">
                    <button
                        type="button"
                        aria-expanded={open}
                        aria-controls={contentId}
                        onClick={onToggle}
                        className="flex w-full items-center gap-2 rounded-t-xl px-(--card-spacing) py-3 text-left text-base font-semibold tracking-tight hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
                    >
                        <span>{title}</span>
                        {count !== undefined && (
                            <span className="text-sm font-normal text-muted-foreground">({count})</span>
                        )}
                        <ChevronDown
                            aria-hidden="true"
                            className={`ml-auto size-4 shrink-0 text-muted-foreground transition-transform ${
                                open ? 'rotate-180' : ''
                            }`}
                        />
                    </button>
                </CardTitle>
            </CardHeader>
            <CardContent id={contentId} className={open ? 'flex flex-col gap-4' : 'hidden'}>
                {children}
            </CardContent>
        </Card>
    );
}

export default function DraftEditor({
    snapshot,
    disabled,
    openSection,
    onOpenSection,
    onChange,
    onRemoveQuestion,
}: {
    snapshot: Snapshot;
    disabled: boolean;
    openSection: string;
    onOpenSection: (id: string) => void;
    onChange: (field: string, value: unknown) => void;
    onRemoveQuestion: (index: number) => void;
}) {
    const intent = snapshot.intent;
    const questions = intent.research_questions ?? [];
    const text = (key: string) => (typeof intent[key] === 'string' ? (intent[key] as string) : '');
    const [focusTarget, setFocusTarget] = useState<string | null>(null);

    // Rows are added by the parent updating the snapshot, so focus the new
    // row's first input after that render instead of during the click.
    useEffect(() => {
        if (!focusTarget) return;
        document.getElementById(focusTarget)?.focus();
        setFocusTarget(null);
    }, [focusTarget, snapshot]);

    const updateQuestion = (index: number, changes: Record<string, unknown>) =>
        onChange(
            'research_questions',
            questions.map((q, i) => (i === index ? { ...q, ...changes } : q)),
        );

    const section = (id: string) => ({
        open: openSection === id,
        onToggle: () => onOpenSection(id),
    });

    return (
        <EditorDisabled.Provider value={disabled}>
            <TooltipProvider>
                <fieldset aria-disabled={disabled} className="flex min-w-0 flex-col gap-4">
                    <legend className="sr-only">Draft editor</legend>

                    <Section id="review-details" title="Basics" {...section('review-details')}>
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

                    <Section
                        id="research-questions"
                        title="Research questions"
                        count={questions.length}
                        {...section('research-questions')}
                    >
                        {questions.map((q, i) => (
                            <Fragment key={q.row_id}>
                                {i > 0 && <Separator />}
                                <div className="group grid gap-3">
                                    <div className="flex min-h-7 items-center justify-between gap-2">
                                        <h3 className="text-sm font-semibold">Question {i + 1}</h3>
                                        <RowActions>
                                            <IconAction
                                                label="Move question up"
                                                icon={ArrowUp}
                                                disabled={i === 0}
                                                onClick={() => {
                                                    const next = [...questions];
                                                    [next[i - 1], next[i]] = [next[i], next[i - 1]];
                                                    onChange('research_questions', next);
                                                }}
                                            />
                                            <IconAction
                                                label="Move question down"
                                                icon={ArrowDown}
                                                disabled={i === questions.length - 1}
                                                onClick={() => {
                                                    const next = [...questions];
                                                    [next[i], next[i + 1]] = [next[i + 1], next[i]];
                                                    onChange('research_questions', next);
                                                }}
                                            />
                                            <IconAction
                                                label="Remove question"
                                                icon={Trash2}
                                                onClick={() => {
                                                    if (
                                                        !window.confirm(
                                                            'Remove this question and its links from all criteria?',
                                                        )
                                                    )
                                                        return;
                                                    onRemoveQuestion(i);
                                                }}
                                            />
                                        </RowActions>
                                    </div>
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
                                    <StableId id={q.row_id} />
                                </div>
                            </Fragment>
                        ))}
                        <div className="flex items-center gap-2">
                            <IconAction
                                label="Add question"
                                icon={Plus}
                                variant="outline"
                                size="icon"
                                onClick={() => {
                                    const rowId = crypto.randomUUID();
                                    setFocusTarget(`question-${rowId}-text`);
                                    onChange('research_questions', [...questions, { row_id: rowId, text: '' }]);
                                }}
                            />
                        </div>
                    </Section>

                    {(['inclusion_criteria', 'exclusion_criteria'] as const).map((key) => {
                        const id = key.replaceAll('_', '-');
                        const criteria = intent[key] ?? [];
                        return (
                            <Section
                                key={key}
                                id={id}
                                title={key === 'inclusion_criteria' ? 'Inclusion criteria' : 'Exclusion criteria'}
                                count={criteria.length}
                                {...section(id)}
                            >
                                {criteria.map((c, i) => (
                                    <Fragment key={i}>
                                        {i > 0 && <Separator />}
                                        <div className="group grid gap-3">
                                            <div className="flex min-h-7 items-center justify-between gap-2">
                                                <h3 className="text-sm font-semibold">Criterion {i + 1}</h3>
                                                <RowActions>
                                                    <IconAction
                                                        label="Remove criterion"
                                                        icon={Trash2}
                                                        onClick={() =>
                                                            onChange(
                                                                key,
                                                                (intent[key] ?? []).filter((_, n) => n !== i),
                                                            )
                                                        }
                                                    />
                                                </RowActions>
                                            </div>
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
                                                                n === i
                                                                    ? { ...item, reason_category: v || null }
                                                                    : item,
                                                            ),
                                                        )
                                                    }
                                                />
                                            )}
                                            <span className="text-sm font-medium">Links to questions</span>
                                            {questions.map((q, n) => {
                                                const labelId = `criterion-${key}-${i}-rq-${q.row_id}-label`;
                                                const linked = (c?.maps_to_rqs ?? []).includes(q.row_id);
                                                const toggle = (checked: boolean) =>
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
                                                    );
                                                return (
                                                    <Field
                                                        key={q.row_id}
                                                        orientation="horizontal"
                                                        className="items-start"
                                                    >
                                                        <Checkbox
                                                            aria-labelledby={labelId}
                                                            disabled={disabled}
                                                            checked={linked}
                                                            onCheckedChange={toggle}
                                                        />
                                                        <span
                                                            id={labelId}
                                                            className="min-w-0 flex-1 cursor-pointer text-sm select-none"
                                                            onClick={() => toggle(!linked)}
                                                        >
                                                            {n + 1}. {q.text || '(untitled)'}
                                                        </span>
                                                    </Field>
                                                );
                                            })}
                                        </div>
                                    </Fragment>
                                ))}
                                <div className="flex items-center gap-2">
                                    <IconAction
                                        label="Add criterion"
                                        icon={Plus}
                                        variant="outline"
                                        size="icon"
                                        onClick={() => {
                                            const nextIndex = (intent[key] ?? []).length;
                                            setFocusTarget(`criterion-${key}-${nextIndex}-criterion`);
                                            onChange(key, [...(intent[key] ?? []), { criterion: '', maps_to_rqs: [] }]);
                                        }}
                                    />
                                </div>
                            </Section>
                        );
                    })}

                    <Section
                        id="search-plan"
                        title="Search plan"
                        count={(intent.core_concepts ?? []).length}
                        {...section('search-plan')}
                    >
                        {(intent.core_concepts ?? []).map((c, i) => (
                            <Fragment key={i}>
                                {i > 0 && <Separator />}
                                <div className="group grid gap-3">
                                    <div className="flex min-h-7 items-center justify-between gap-2">
                                        <h3 className="text-sm font-semibold">Concept {i + 1}</h3>
                                        <RowActions>
                                            <IconAction
                                                label="Remove concept"
                                                icon={Trash2}
                                                onClick={() =>
                                                    onChange(
                                                        'core_concepts',
                                                        (intent.core_concepts ?? []).filter((_, n) => n !== i),
                                                    )
                                                }
                                            />
                                        </RowActions>
                                    </div>
                                    <TextField
                                        id={`concept-${i}-concept`}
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
                                    <TextField
                                        id={`concept-${i}-synonyms`}
                                        label="Synonyms (one per line)"
                                        multiline
                                        textareaClassName="max-h-40 overflow-auto"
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
                                                    n === i
                                                        ? { ...x, boolean_operator: v === 'template' ? null : v }
                                                        : x,
                                                ),
                                            )
                                        }
                                    />
                                </div>
                            </Fragment>
                        ))}
                        <div className="flex items-center gap-2">
                            <IconAction
                                label="Add concept"
                                icon={Plus}
                                variant="outline"
                                size="icon"
                                onClick={() => {
                                    const nextIndex = (intent.core_concepts ?? []).length;
                                    setFocusTarget(`concept-${nextIndex}-concept`);
                                    onChange('core_concepts', [
                                        ...(intent.core_concepts ?? []),
                                        { concept: '', synonyms: [] },
                                    ]);
                                }}
                            />
                        </div>
                        <TextField
                            id="draft-target-databases"
                            label="Target databases (one per line)"
                            multiline
                            textareaClassName="max-h-40 overflow-auto"
                            value={((intent.target_databases as string[] | undefined) ?? []).join('\n')}
                            onChange={(v) => onChange('target_databases', v.split('\n'))}
                        />
                        {(['start_year', 'end_year'] as const).map((k) => (
                            <Field key={k}>
                                <FieldLabel htmlFor={`draft-${k}`}>
                                    {k === 'start_year' ? 'Start year' : 'End year'}
                                </FieldLabel>
                                <Input
                                    id={`draft-${k}`}
                                    type="number"
                                    disabled={disabled}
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
                                textareaClassName="max-h-40 overflow-auto"
                                value={(intent.language_scope.languages ?? []).join('\n')}
                                onChange={(v) =>
                                    onChange('language_scope', {
                                        mode: 'restricted',
                                        languages: v.split('\n'),
                                    })
                                }
                            />
                        )}
                    </Section>
                </fieldset>
            </TooltipProvider>
        </EditorDisabled.Provider>
    );
}
