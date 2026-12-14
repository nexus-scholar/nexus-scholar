import { useCallback, useEffect, useState } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Field, FieldGroup, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';

import type { KeyStatus, ProviderTestResult, Settings } from './api';
import { getSettings, testProviderConnection, updateSettings } from './api';

type ProviderState = { base_url: string; model: string; api_key: string };

const emptyProvider = (): ProviderState => ({ base_url: '', model: '', api_key: '' });

const providers: { key: 'openai_compatible' | 'anthropic' | 'gemini'; label: string; hasBaseURL: boolean }[] = [
    { key: 'openai_compatible', label: 'OpenAI-compatible', hasBaseURL: true },
    { key: 'anthropic', label: 'Anthropic', hasBaseURL: false },
    { key: 'gemini', label: 'Gemini', hasBaseURL: false },
];

function providerLabel(key: string): string {
    return providers.find((provider) => provider.key === key)?.label ?? key;
}

function KeyBadge({ status }: { status: KeyStatus }) {
    if (!status.configured) {
        return <Badge variant="secondary">Not set</Badge>;
    }
    if (status.source === 'environment') {
        return <Badge variant="outline">Configured · from environment</Badge>;
    }
    return <Badge>Configured · stored</Badge>;
}

function PasswordField({
    id,
    label,
    value,
    onChange,
}: {
    id: string;
    label: string;
    value: string;
    onChange: (value: string) => void;
}) {
    return (
        <Field>
            <FieldLabel htmlFor={id}>{label}</FieldLabel>
            <Input
                id={id}
                type="password"
                autoComplete="off"
                placeholder="Leave blank to keep saved key"
                value={value}
                onChange={(e) => onChange(e.target.value)}
            />
        </Field>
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
    const [testing, setTesting] = useState(false);
    const [probe, setProbe] = useState<ProviderTestResult | null>(null);
    const [probeError, setProbeError] = useState('');

    const apply = useCallback((view: Settings) => {
        setSettings(view);
        setEmail(view.contact_email);
        setDefaultSeat(view.general.default_seat);
        setProbe(null);
        setProbeError('');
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
        setProbe(null);
        setProbeError('');
    }

    async function testConnection() {
        setTesting(true);
        setProbe(null);
        setProbeError('');
        try {
            setProbe(await testProviderConnection());
        } catch (e) {
            setProbeError((e as Error).message);
        } finally {
            setTesting(false);
        }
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
            <Card>
                <CardContent className="text-sm text-muted-foreground">Loading settings…</CardContent>
            </Card>
        );
    }

    return (
        <div className="flex min-w-0 flex-col gap-4">
            <Card>
                <CardHeader>
                    <CardTitle className="text-3xl" role="heading" aria-level={2}>
                        Settings
                    </CardTitle>
                    <CardDescription>
                        Installation settings for this device. They apply to every workspace and are stored separately from
                        workspace backups.
                    </CardDescription>
                </CardHeader>
                {(error || saved) && (
                    <CardContent className="flex flex-col gap-2">
                        {error && (
                            <Alert variant="destructive">
                                <AlertDescription className="break-words">{error}</AlertDescription>
                            </Alert>
                        )}
                        {saved && (
                            <Alert role="status">
                                <AlertDescription>{saved}</AlertDescription>
                            </Alert>
                        )}
                    </CardContent>
                )}
            </Card>

            <Card aria-labelledby="settings-ai-title">
                <CardHeader>
                    <CardTitle id="settings-ai-title" role="heading" aria-level={3}>AI connection</CardTitle>
                    <CardDescription>
                        AI features need a configured provider. Configure one under LLM providers; the test uses saved
                        settings.
                    </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col gap-3">
                    <div className="flex flex-wrap items-center gap-2">
                        {settings?.ai.available ? <Badge>Connected</Badge> : <Badge variant="secondary">Not connected</Badge>}
                        <span className="min-w-0 break-words text-sm">
                            {settings?.ai.available
                                ? `${providerLabel(settings.ai.provider)} · ${settings.ai.model}`
                                : (settings?.ai.reason ?? 'Checking the saved provider…')}
                        </span>
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="ml-auto"
                            disabled={testing || busy}
                            onClick={() => void testConnection()}
                        >
                            {testing && <Spinner className="size-3" />}
                            Test connection
                        </Button>
                    </div>
                    {probe &&
                        (probe.available ? (
                            <Alert role="status">
                                <AlertTitle>Connection succeeded</AlertTitle>
                                <AlertDescription>
                                    {providerLabel(probe.provider)} · {probe.model} · {probe.latency_ms} ms
                                </AlertDescription>
                            </Alert>
                        ) : (
                            <Alert variant="destructive">
                                <AlertTitle>Connection failed</AlertTitle>
                                <AlertDescription className="break-words">
                                    {probe.error
                                        ? `${probe.error.code}: ${probe.error.message}`
                                        : 'The provider did not answer.'}
                                </AlertDescription>
                            </Alert>
                        ))}
                    {probeError && (
                        <Alert variant="destructive">
                            <AlertDescription className="break-words">{probeError}</AlertDescription>
                        </Alert>
                    )}
                </CardContent>
            </Card>

            <Card aria-labelledby="settings-contact-title">
                <CardHeader>
                    <CardTitle id="settings-contact-title" role="heading" aria-level={3}>Contact email</CardTitle>
                    <CardDescription>
                        Sent to Crossref (polite pool) and PubMed when live discovery runs. Not set yet - discovery is not
                        built; stored for later.
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <div className="grid items-end gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
                        <Field>
                            <FieldLabel htmlFor="contact-email">Contact email</FieldLabel>
                            <Input
                                id="contact-email"
                                value={email}
                                onChange={(e) => {
                                    setEmail(e.target.value);
                                    setSaved('');
                                }}
                            />
                        </Field>
                        {email.trim() ? <Badge>Set</Badge> : <Badge variant="secondary">Not set</Badge>}
                    </div>
                </CardContent>
            </Card>

            <Card aria-labelledby="settings-discovery-title">
                <CardHeader>
                    <CardTitle id="settings-discovery-title" role="heading" aria-level={3}>Discovery API keys</CardTitle>
                </CardHeader>
                <CardContent>
                    <FieldGroup>
                        <FieldSet>
                            <FieldLegend variant="label" className="flex flex-wrap items-center gap-2">
                                OpenAlex (required later)
                                {settings && <KeyBadge status={settings.discovery.openalex_api_key} />}
                            </FieldLegend>
                            <PasswordField
                                id="openalex-key"
                                label="OpenAlex API key"
                                value={openAlexKey}
                                onChange={(v) => {
                                    setOpenAlexKey(v);
                                    setSaved('');
                                }}
                            />
                            {settings?.discovery.openalex_api_key.source === 'stored' && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="w-fit"
                                    disabled={busy}
                                    onClick={() => void clearKey('discovery.openalex_api_key')}
                                >
                                    Clear saved OpenAlex key
                                </Button>
                            )}
                        </FieldSet>
                        <FieldSet>
                            <FieldLegend variant="label" className="flex flex-wrap items-center gap-2">
                                Semantic Scholar (optional)
                                {settings && <KeyBadge status={settings.discovery.semantic_scholar_api_key} />}
                            </FieldLegend>
                            <PasswordField
                                id="semantic-scholar-key"
                                label="Semantic Scholar API key"
                                value={semanticScholarKey}
                                onChange={(v) => {
                                    setSemanticScholarKey(v);
                                    setSaved('');
                                }}
                            />
                            {settings?.discovery.semantic_scholar_api_key.source === 'stored' && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="w-fit"
                                    disabled={busy}
                                    onClick={() => void clearKey('discovery.semantic_scholar_api_key')}
                                >
                                    Clear saved Semantic Scholar key
                                </Button>
                            )}
                        </FieldSet>
                    </FieldGroup>
                </CardContent>
            </Card>

            <Card aria-labelledby="settings-llm-title">
                <CardHeader>
                    <CardTitle id="settings-llm-title" role="heading" aria-level={3}>LLM providers</CardTitle>
                    <CardDescription>
                        AI features need a configured provider: a model and an API key, plus a base URL where the provider
                        requires one. Keys stay on this device, never in workspace backups, and are never shown again after
                        saving.
                    </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col gap-4">
                    <FieldGroup>
                        {providers.map((provider) => {
                            const state = providerState[provider.key];
                            const status = settings?.llm[provider.key]?.api_key;
                            return (
                                <FieldSet key={provider.key} className="gap-2 rounded-lg border border-border p-3">
                                    <FieldLegend variant="label" className="flex flex-wrap items-center gap-2">
                                        {provider.label}
                                        {status && <KeyBadge status={status} />}
                                    </FieldLegend>
                                    {provider.hasBaseURL && (
                                        <Field>
                                            <FieldLabel htmlFor={`llm-${provider.key}-base-url`}>Base URL</FieldLabel>
                                            <Input
                                                id={`llm-${provider.key}-base-url`}
                                                value={state.base_url}
                                                onChange={(e) => setProvider(provider.key, 'base_url', e.target.value)}
                                            />
                                        </Field>
                                    )}
                                    <Field>
                                        <FieldLabel htmlFor={`llm-${provider.key}-model`}>Model</FieldLabel>
                                        <Input
                                            id={`llm-${provider.key}-model`}
                                            value={state.model}
                                            onChange={(e) => setProvider(provider.key, 'model', e.target.value)}
                                        />
                                    </Field>
                                    <PasswordField
                                        id={`llm-${provider.key}-key`}
                                        label={`${provider.label} API key`}
                                        value={state.api_key}
                                        onChange={(v) => setProvider(provider.key, 'api_key', v)}
                                    />
                                    {status?.source === 'stored' && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            className="w-fit"
                                            disabled={busy}
                                            onClick={() => void clearKey(`llm.${provider.key}.api_key`)}
                                        >
                                            Clear saved key
                                        </Button>
                                    )}
                                </FieldSet>
                            );
                        })}
                    </FieldGroup>
                    <Alert>
                        <AlertTitle>OpenCode / ChatGPT subscription - no API key</AlertTitle>
                        <AlertDescription>
                            Use Copy prompt / Import suggestions in Inception instead; no key field is needed here.
                        </AlertDescription>
                    </Alert>
                </CardContent>
            </Card>

            <Card aria-labelledby="settings-general-title">
                <CardHeader>
                    <CardTitle id="settings-general-title" role="heading" aria-level={3}>General</CardTitle>
                    <CardDescription>
                        Default for new screening batches. It pre-fills the Screening seat label; you can still change it
                        there.
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <Field className="max-w-sm">
                        <FieldLabel htmlFor="default-seat">Default screener seat</FieldLabel>
                        <Input
                            id="default-seat"
                            value={defaultSeat}
                            onChange={(e) => {
                                setDefaultSeat(e.target.value);
                                setSaved('');
                            }}
                        />
                    </Field>
                </CardContent>
            </Card>

            <div>
                <Button size="lg" disabled={busy || !settings} onClick={() => void save()}>
                    Save settings
                </Button>
            </div>
        </div>
    );
}
