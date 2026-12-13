import { useCallback, useEffect, useState } from 'react';

import type { KeyStatus, Settings } from './api';
import { getSettings, updateSettings } from './api';
import { button, chip, Field, input, panel, primary } from './ui';

type ProviderState = { base_url: string; model: string; api_key: string };

const emptyProvider = (): ProviderState => ({ base_url: '', model: '', api_key: '' });

const providers: { key: 'openai_compatible' | 'anthropic' | 'gemini'; label: string; hasBaseURL: boolean }[] = [
    { key: 'openai_compatible', label: 'OpenAI-compatible', hasBaseURL: true },
    { key: 'anthropic', label: 'Anthropic', hasBaseURL: false },
    { key: 'gemini', label: 'Gemini', hasBaseURL: false },
];

function KeyBadge({ status }: { status: KeyStatus }) {
    if (!status.configured) {
        return <span className={`${chip} bg-zinc-500/10 text-zinc-600 ring-zinc-500/20`}>Not set</span>;
    }
    if (status.source === 'environment') {
        return (
            <span className={`${chip} bg-indigo-500/10 text-indigo-700 ring-indigo-600/20`}>
                Configured · from environment
            </span>
        );
    }
    return (
        <span className={`${chip} bg-emerald-500/10 text-emerald-700 ring-emerald-600/20`}>Configured · stored</span>
    );
}

function PasswordField({
    label,
    value,
    onChange,
}: {
    label: string;
    value: string;
    onChange: (value: string) => void;
}) {
    return (
        <label className="grid min-w-0 gap-1.5 text-sm font-medium text-zinc-700">
            {label}
            <input
                className={input}
                type="password"
                autoComplete="off"
                placeholder="Leave blank to keep saved key"
                value={value}
                onChange={(e) => onChange(e.target.value)}
            />
        </label>
    );
}

export default function SettingsPanel() {
    const [settings, setSettings] = useState<Settings | null>(null);
    const [email, setEmail] = useState('');
    const [openAlexKey, setOpenAlexKey] = useState('');
    const [semanticScholarKey, setSemanticScholarKey] = useState('');
    const [providerState, setProviderState] = useState<Record<string, ProviderState>>({
        openai_compatible: emptyProvider(),
        anthropic: emptyProvider(),
        gemini: emptyProvider(),
    });
    const [defaultSeat, setDefaultSeat] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [saved, setSaved] = useState('');

    const apply = useCallback((view: Settings) => {
        setSettings(view);
        setEmail(view.contact_email);
        setDefaultSeat(view.general.default_seat);
        setProviderState((current) => {
            const next: Record<string, ProviderState> = { ...current };
            for (const p of providers) {
                const stored = view.llm[p.key];
                next[p.key] = {
                    base_url: stored?.base_url ?? '',
                    model: stored?.model ?? '',
                    api_key: '',
                };
            }
            return next;
        });
        setOpenAlexKey('');
        setSemanticScholarKey('');
    }, []);

    const load = useCallback(async () => {
        setBusy(true);
        setError('');
        try {
            apply(await getSettings());
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    }, [apply]);

    useEffect(() => {
        void load();
    }, [load]);

    function setProvider(key: string, field: keyof ProviderState, value: string) {
        setProviderState((current) => ({ ...current, [key]: { ...current[key], [field]: value } }));
        setSaved('');
    }

    async function save() {
        setBusy(true);
        setError('');
        setSaved('');
        try {
            await updateSettings({
                contact_email: email.trim(),
                discovery: {
                    ...(openAlexKey.trim() ? { openalex_api_key: openAlexKey.trim() } : {}),
                    ...(semanticScholarKey.trim() ? { semantic_scholar_api_key: semanticScholarKey.trim() } : {}),
                },
                llm: {
                    openai_compatible: {
                        base_url: providerState.openai_compatible.base_url.trim(),
                        model: providerState.openai_compatible.model.trim(),
                        ...(providerState.openai_compatible.api_key.trim()
                            ? { api_key: providerState.openai_compatible.api_key.trim() }
                            : {}),
                    },
                    anthropic: {
                        model: providerState.anthropic.model.trim(),
                        ...(providerState.anthropic.api_key.trim()
                            ? { api_key: providerState.anthropic.api_key.trim() }
                            : {}),
                    },
                    gemini: {
                        model: providerState.gemini.model.trim(),
                        ...(providerState.gemini.api_key.trim()
                            ? { api_key: providerState.gemini.api_key.trim() }
                            : {}),
                    },
                },
                general: { default_seat: defaultSeat.trim() },
            });
            apply(await getSettings());
            setSaved('Saved on this device. Keys are shown only as configured status, never as values.');
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    async function clearKey(storageKey: string) {
        setBusy(true);
        setError('');
        setSaved('');
        try {
            await updateSettings({ clear_keys: [storageKey] });
            apply(await getSettings());
            setSaved('Saved key cleared.');
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    if (!settings && !error) {
        return (
            <section className={panel}>
                <p className="text-sm text-zinc-600">Loading settings…</p>
            </section>
        );
    }

    return (
        <div className="grid min-w-0 gap-4">
            <section className={panel}>
                <h2 className="font-serif text-4xl">Settings</h2>
                <p className="mt-2 text-sm text-zinc-600">
                    Installation settings for this device. They apply to every workspace and are stored separately from
                    workspace backups.
                </p>
                {error && (
                    <p role="alert" className="mt-4 min-w-0 rounded-lg bg-red-50 p-3 text-sm break-words text-red-900">
                        {error}
                    </p>
                )}
                {saved && (
                    <p role="status" className="mt-4 text-sm text-emerald-700">
                        {saved}
                    </p>
                )}
            </section>

            <section className={panel} aria-labelledby="settings-contact-title">
                <h3 id="settings-contact-title" className="font-serif text-2xl">
                    Contact email
                </h3>
                <p className="mt-1 text-sm text-zinc-600">
                    Sent to Crossref (polite pool) and PubMed when live discovery runs. Not set yet — discovery is not
                    built; stored for later.
                </p>
                <div className="mt-3 grid min-w-0 items-end gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
                    <Field
                        label="Contact email"
                        value={email}
                        onChange={(v) => {
                            setEmail(v);
                            setSaved('');
                        }}
                    />
                    {email.trim() ? (
                        <span className={`${chip} bg-emerald-500/10 text-emerald-700 ring-emerald-600/20`}>Set</span>
                    ) : (
                        <span className={`${chip} bg-zinc-500/10 text-zinc-600 ring-zinc-500/20`}>Not set</span>
                    )}
                </div>
            </section>

            <section className={panel} aria-labelledby="settings-discovery-title">
                <h3 id="settings-discovery-title" className="font-serif text-2xl">
                    Discovery API keys
                </h3>
                <div className="mt-3 grid min-w-0 gap-4">
                    <div className="grid min-w-0 gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                            <p className="text-sm font-medium text-zinc-950">OpenAlex (required later)</p>
                            {settings && <KeyBadge status={settings.discovery.openalex_api_key} />}
                        </div>
                        <PasswordField
                            label="OpenAlex API key"
                            value={openAlexKey}
                            onChange={(v) => {
                                setOpenAlexKey(v);
                                setSaved('');
                            }}
                        />
                        {settings?.discovery.openalex_api_key.source === 'stored' && (
                            <div>
                                <button
                                    type="button"
                                    className={button}
                                    disabled={busy}
                                    onClick={() => void clearKey('discovery.openalex_api_key')}
                                >
                                    Clear saved OpenAlex key
                                </button>
                            </div>
                        )}
                    </div>
                    <div className="grid min-w-0 gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                            <p className="text-sm font-medium text-zinc-950">Semantic Scholar (optional)</p>
                            {settings && <KeyBadge status={settings.discovery.semantic_scholar_api_key} />}
                        </div>
                        <PasswordField
                            label="Semantic Scholar API key"
                            value={semanticScholarKey}
                            onChange={(v) => {
                                setSemanticScholarKey(v);
                                setSaved('');
                            }}
                        />
                        {settings?.discovery.semantic_scholar_api_key.source === 'stored' && (
                            <div>
                                <button
                                    type="button"
                                    className={button}
                                    disabled={busy}
                                    onClick={() => void clearKey('discovery.semantic_scholar_api_key')}
                                >
                                    Clear saved Semantic Scholar key
                                </button>
                            </div>
                        )}
                    </div>
                </div>
            </section>

            <section className={panel} aria-labelledby="settings-llm-title">
                <h3 id="settings-llm-title" className="font-serif text-2xl">
                    LLM providers
                </h3>
                <p className="mt-1 text-sm text-zinc-600">
                    Keys are stored only on this device, never in workspace backups, and are never shown again after
                    saving. Nexus does not call providers yet.
                </p>
                <div className="mt-4 grid min-w-0 gap-4">
                    {providers.map((provider) => {
                        const state = providerState[provider.key];
                        const status = settings?.llm[provider.key]?.api_key;
                        return (
                            <div key={provider.key} className="grid min-w-0 gap-2 rounded-lg bg-zinc-50 p-3">
                                <div className="flex flex-wrap items-center gap-2">
                                    <p className="text-sm font-medium text-zinc-950">{provider.label}</p>
                                    {status && <KeyBadge status={status} />}
                                </div>
                                {provider.hasBaseURL && (
                                    <Field
                                        label="Base URL"
                                        value={state.base_url}
                                        onChange={(v) => setProvider(provider.key, 'base_url', v)}
                                    />
                                )}
                                <Field
                                    label="Model"
                                    value={state.model}
                                    onChange={(v) => setProvider(provider.key, 'model', v)}
                                />
                                <PasswordField
                                    label={`${provider.label} API key`}
                                    value={state.api_key}
                                    onChange={(v) => setProvider(provider.key, 'api_key', v)}
                                />
                                {status?.source === 'stored' && (
                                    <div>
                                        <button
                                            type="button"
                                            className={button}
                                            disabled={busy}
                                            onClick={() => void clearKey(`llm.${provider.key}.api_key`)}
                                        >
                                            Clear saved key
                                        </button>
                                    </div>
                                )}
                            </div>
                        );
                    })}
                    <div className="rounded-lg bg-[#e8f0f7] p-4">
                        <p className="text-sm font-medium text-zinc-950">
                            OpenCode / ChatGPT subscription — no API key
                        </p>
                        <p className="mt-1 text-sm text-zinc-600">
                            Use Copy prompt / Import suggestions in Inception instead; no key field is needed here.
                        </p>
                    </div>
                </div>
            </section>

            <section className={panel} aria-labelledby="settings-general-title">
                <h3 id="settings-general-title" className="font-serif text-2xl">
                    General
                </h3>
                <p className="mt-1 text-sm text-zinc-600">
                    Default for new screening batches. It pre-fills the Screening seat label; you can still change it
                    there.
                </p>
                <div className="mt-3 grid max-w-sm gap-2">
                    <Field
                        label="Default screener seat"
                        value={defaultSeat}
                        onChange={(v) => {
                            setDefaultSeat(v);
                            setSaved('');
                        }}
                    />
                </div>
            </section>

            <div>
                <button type="button" className={primary} disabled={busy || !settings} onClick={() => void save()}>
                    Save settings
                </button>
            </div>
        </div>
    );
}
