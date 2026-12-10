import { fmt, languageText, provenanceText, text } from './format';
import { chip } from './ui';

export default function ReadableProtocol({
    doc,
    languageOrigin,
    languageLabel,
}: {
    doc: Record<string, unknown>;
    languageOrigin?: string;
    languageLabel?: string;
}) {
    const obj = (v: unknown) => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
    const list = (v: unknown) => (Array.isArray(v) ? v : []);
    const metadata = obj(doc.metadata);
    const epistemology = obj(doc.epistemology);
    const strategy = obj(doc.search_strategy);
    const screening = obj(doc.screening_criteria);
    const verification = obj(doc.verification);
    const questions = list(doc.research_questions) as Record<string, unknown>[];
    const concepts = list(strategy.core_concepts) as Record<string, unknown>[];
    const inclusion = list(screening.inclusion) as Record<string, unknown>[];
    const exclusion = list(screening.exclusion) as Record<string, unknown>[];
    const languageScope = strategy.language_scope as { mode?: string; languages?: string[] } | undefined;
    const provenance = provenanceText(languageOrigin);
    const language = languageText(languageScope, languageLabel);
    const material: [string, unknown][] = (
        [
            ['Lead researcher', metadata.lead_researcher],
            ['Unit of analysis', epistemology.unit_of_analysis],
            ['Primary paradigm', epistemology.primary_paradigm],
            ['Trustworthiness framework', epistemology.trustworthiness_framework],
            ['Databases', strategy.target_databases],
            [
                'Date range',
                (() => {
                    const r = obj(strategy.date_range);
                    return r.start_year || r.end_year ? `${fmt(r.start_year)} – ${fmt(r.end_year)}` : undefined;
                })(),
            ],
            [
                'Candidate pool size',
                (() => {
                    const p = obj(strategy.target_candidate_pool_size);
                    return p.min || p.max ? `${fmt(p.min)} – ${fmt(p.max)} candidates` : undefined;
                })(),
            ],
            ['Open access preferred', strategy.open_access_preferred],
            ['Two-tier screening', screening.two_tier_screening],
            ['Retraction check', verification.retraction_check_required],
            ['Funding / conflict check', verification.coi_and_funding_audit_required],
            ['Reproducibility check', verification.reproducibility_das_cas_check],
            ['Minimum trust score', verification.minimum_trust_score_threshold],
            ['Golden seeds', strategy.golden_seeds],
            ['Project slug', doc.project_slug],
        ] as [string, unknown][]
    ).filter(([, v]) => v !== undefined && v !== null && v !== '' && !(Array.isArray(v) && v.length === 0));
    const criterionRow = (c: Record<string, unknown>, i: number) => (
        <li key={text(c.id ?? i)} className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 p-3 ring-1 ring-zinc-950/[0.04]">
            <span className="min-w-0 break-words font-medium">{text(c.criterion ?? '')}</span>
            <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-zinc-600">
                {Array.isArray(c.maps_to_rqs) && c.maps_to_rqs.length > 0 && (
                    <span>Maps to {(c.maps_to_rqs as unknown[]).map(String).join(', ')}</span>
                )}
                {c.reason_category != null && text(c.reason_category) !== '' && (
                    <span>Reason: {text(c.reason_category)}</span>
                )}
            </span>
        </li>
    );
    return (
        <div className="grid min-w-0 gap-8 text-[15px] leading-relaxed">
            <section className="grid min-w-0 gap-3">
                <h3 className="text-base font-semibold tracking-tight text-zinc-950">Language rule</h3>
                <p className="min-w-0 break-words">
                    <span className="font-semibold">{language}</span>
                    {provenance && (
                        <span className={`${chip} ml-2 bg-amber-400/20 text-amber-800 ring-amber-600/20`}>
                            {provenance}
                        </span>
                    )}
                </p>
            </section>
            <section className="grid min-w-0 gap-3">
                <h3 className="text-base font-semibold tracking-tight text-zinc-950">Research questions</h3>
                <ol className="grid min-w-0 gap-3">
                    {questions.map((q, i) => (
                        <li
                            key={text(q.id ?? i)}
                            className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 p-3 ring-1 ring-zinc-950/[0.04]"
                        >
                            <span className="min-w-0 break-words">
                                <strong>{text(q.id ?? `RQ${i + 1}`)}.</strong> {text(q.text ?? '')}
                            </span>
                            <span className="flex flex-wrap gap-x-4 text-sm text-zinc-600">
                                {q.target_facet != null && text(q.target_facet) !== '' && (
                                    <span>Facet: {text(q.target_facet)}</span>
                                )}
                                {q.required_evidence_type != null && text(q.required_evidence_type) !== '' && (
                                    <span>Evidence: {text(q.required_evidence_type)}</span>
                                )}
                                {q.synthesis_type != null && text(q.synthesis_type) !== '' && (
                                    <span>Synthesis: {text(q.synthesis_type)}</span>
                                )}
                            </span>
                        </li>
                    ))}
                </ol>
            </section>
            <section className="grid min-w-0 gap-3">
                <h3 className="text-base font-semibold tracking-tight text-zinc-950">Eligibility criteria</h3>
                <div className="grid min-w-0 gap-4 md:grid-cols-2">
                    <div className="grid content-start gap-2">
                        <h4 className="font-semibold text-green-900">Include</h4>
                        <ul className="grid gap-2">{inclusion.map(criterionRow)}</ul>
                    </div>
                    <div className="grid content-start gap-2">
                        <h4 className="font-semibold text-red-900">Exclude</h4>
                        <ul className="grid gap-2">{exclusion.map(criterionRow)}</ul>
                    </div>
                </div>
            </section>
            <section className="grid min-w-0 gap-3">
                <h3 className="text-base font-semibold tracking-tight text-zinc-950">Search plan</h3>
                <ul className="grid min-w-0 gap-2">
                    {concepts.map((c, i) => (
                        <li
                            key={i}
                            className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 p-3 ring-1 ring-zinc-950/[0.04]"
                        >
                            <span className="min-w-0">
                                <strong className="break-words">{text(c.concept ?? '')}</strong>
                                {c.boolean_operator != null && text(c.boolean_operator) !== '' && (
                                    <span className="text-zinc-600"> · {text(c.boolean_operator)}</span>
                                )}
                            </span>
                            {Array.isArray(c.synonyms) && c.synonyms.length > 0 && (
                                <span className="min-w-0 break-words text-sm text-zinc-600">
                                    Synonyms: {(c.synonyms as unknown[]).map(String).join(', ')}
                                </span>
                            )}
                        </li>
                    ))}
                </ul>
            </section>
            {material.length > 0 && (
                <section className="grid min-w-0 gap-3">
                    <h3 className="text-base font-semibold tracking-tight text-zinc-950">Other settings</h3>
                    <dl className="grid min-w-0 gap-x-6 gap-y-2 sm:grid-cols-2">
                        {material.map(([label, value]) => (
                            <div key={label} className="grid min-w-0 gap-0.5 border-b border-zinc-950/[0.05] pb-2">
                                <dt className="text-sm font-medium text-zinc-500">{label}</dt>
                                <dd className="min-w-0 break-words">{fmt(value)}</dd>
                            </div>
                        ))}
                    </dl>
                </section>
            )}
        </div>
    );
}
