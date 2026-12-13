export const input =
    'w-full min-w-0 rounded-lg bg-zinc-50 px-3.5 py-2.5 text-[15px] leading-6 text-zinc-950 ring-1 ring-inset ring-zinc-950/15 placeholder:text-zinc-500 focus:bg-white focus:ring-2 focus:ring-indigo-600 disabled:opacity-60';
export const button =
    'inline-flex min-h-10 items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-sm font-medium text-zinc-700 hover:bg-zinc-100 hover:text-zinc-950 disabled:opacity-50';
export const primary =
    'inline-flex min-h-10 items-center justify-center gap-2 rounded-lg bg-[#234969] px-4 py-2 text-sm font-semibold text-white hover:bg-[#152b40] disabled:opacity-50';
export const panel = 'min-w-0 rounded-xl border border-[#dce4e9] bg-white p-4 sm:p-7';
export const chip = 'inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium ring-1 ring-inset';

export function Field({
    label,
    value,
    onChange,
    multiline = false,
}: {
    label: string;
    value: string;
    onChange: (value: string) => void;
    multiline?: boolean;
}) {
    return (
        <label className="grid min-w-0 gap-1.5 text-sm font-medium text-zinc-700">
            {label}
            {multiline ? (
                <textarea className={input} rows={3} value={value} onChange={(e) => onChange(e.target.value)} />
            ) : (
                <input className={input} value={value} onChange={(e) => onChange(e.target.value)} />
            )}
        </label>
    );
}

export function goToSection(target: string) {
    const el = document.getElementById(target);
    if (!el) return;
    el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    el.focus({ preventScroll: true });
}

export function fieldTarget(errorField: string): string {
    if (errorField.includes('research_questions')) return 'research-questions';
    if (errorField.includes('inclusion_criteria')) return 'inclusion-criteria';
    if (errorField.includes('exclusion_criteria')) return 'exclusion-criteria';
    if (
        errorField.includes('core_concepts') ||
        errorField.includes('search_strategy') ||
        errorField.includes('language') ||
        errorField.includes('year') ||
        errorField.includes('databases')
    )
        return 'search-plan';
    if (
        ['title', 'project_slug', 'lead_researcher', 'unit_of_analysis', 'epistemological_rationale'].some((x) =>
            errorField.includes(x),
        )
    )
        return 'review-details';
    return 'review-details';
}
