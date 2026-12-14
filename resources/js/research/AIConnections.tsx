import { useCallback, useEffect, useMemo, useState } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Spinner } from '@/components/ui/spinner';

import type {
    AIConnection,
    AIProviderGroup,
    AIProviderPreset,
    KeyStatus,
    ProviderTestResult,
    Settings,
} from './api';
import {
    activateAIConnection,
    deleteAIConnection,
    discoverAIModels,
    listAIProviders,
    saveAIConnection,
    testProviderConnection,
} from './api';

type Props = {
    settings: Settings;
    onSettings: (settings: Settings) => void;
    onError: (message: string) => void;
    onNotice: (message: string) => void;
};

type WizardForm = {
    id: string;
    preset: AIProviderPreset | null;
    name: string;
    kind: string;
    base_url: string;
    model: string;
    api_key: string;
    clear_api_key: boolean;
};

type Wizard = {
    step: 'provider' | 'configure';
    form: WizardForm;
    models: string[];
    modelsLoading: boolean;
    modelsError: string;
    manualModel: boolean;
    advanced: boolean;
    probe: ProviderTestResult | null;
    probeError: string;
};

const groups: { key: AIProviderGroup; label: string; description: string }[] = [
    { key: 'local', label: 'On this device', description: 'Runs locally; usually no key.' },
    { key: 'cloud', label: 'Cloud providers', description: 'Hosted APIs with an API key.' },
    { key: 'organization', label: 'Organization', description: 'Gateway or cloud-tenant endpoints.' },
    { key: 'custom', label: 'Custom', description: 'Any compatible endpoint.' },
];

const kindLabels: Record<string, string> = {
    openai_compatible: 'OpenAI-compatible',
    anthropic: 'Anthropic',
    gemini: 'Gemini',
};

function kindLabel(kind: string): string {
    return kindLabels[kind] ?? kind;
}

function KeyBadge({ status }: { status: KeyStatus }) {
    if (!status.configured) return <Badge variant="secondary">No key</Badge>;
    if (status.source === 'environment') return <Badge variant="outline">Key · environment</Badge>;
    return <Badge variant="outline">Key · saved</Badge>;
}

function newWizard(): Wizard {
    return {
        step: 'provider',
        form: { id: '', preset: null, name: '', kind: 'openai_compatible', base_url: '', model: '', api_key: '', clear_api_key: false },
        models: [],
        modelsLoading: false,
        modelsError: '',
        manualModel: false,
        advanced: false,
        probe: null,
        probeError: '',
    };
}

function connectionInput(form: WizardForm) {
    return {
        ...(form.id ? { id: form.id } : {}),
        name: form.name.trim(),
        kind: form.kind,
        base_url: form.base_url.trim(),
        model: form.model.trim(),
        ...(form.api_key.trim() ? { api_key: form.api_key.trim() } : {}),
        ...(form.clear_api_key ? { clear_api_key: true } : {}),
    };
}

export default function AIConnections({ settings, onSettings, onError, onNotice }: Props) {
    const [catalog, setCatalog] = useState<AIProviderPreset[]>([]);
    const [catalogError, setCatalogError] = useState('');
    const [wizard, setWizard] = useState<Wizard | null>(null);
    const [working, setWorking] = useState('');
    const [probes, setProbes] = useState<Record<string, ProviderTestResult>>({});

    useEffect(() => {
        let cancelled = false;
        listAIProviders()
            .then((result) => {
                if (!cancelled) setCatalog(result.items);
            })
            .catch((e: Error) => {
                if (!cancelled) setCatalogError(e.message);
            });
        return () => {
            cancelled = true;
        };
    }, []);

    const connections = settings.ai.connections;
    const active = connections.find((connection) => connection.id === settings.ai.active_id);
    const activeName = active?.name ?? connections[0]?.name ?? settings.ai.provider;

    const run = useCallback(
        async (label: string, work: () => Promise<void>) => {
            setWorking(label);
            onError('');
            try {
                await work();
            } catch (e) {
                onError((e as Error).message);
            } finally {
                setWorking('');
            }
        },
        [onError],
    );

    const loadModels = useCallback(
        async (form: WizardForm) => {
            setWizard((current) => (current ? { ...current, modelsLoading: true, modelsError: '' } : current));
            try {
                const result = await discoverAIModels({
                    ...(form.id ? { id: form.id } : {}),
                    kind: form.kind,
                    base_url: form.base_url.trim(),
                    ...(form.api_key.trim() ? { api_key: form.api_key.trim() } : {}),
                });
                setWizard((current) =>
                    current
                        ? {
                              ...current,
                              models: result.models,
                              modelsError: result.error ? `${result.error.code}: ${result.error.message}` : '',
                              modelsLoading: false,
                          }
                        : current,
                );
            } catch (e) {
                setWizard((current) =>
                    current ? { ...current, modelsLoading: false, modelsError: (e as Error).message } : current,
                );
            }
        },
        [],
    );

    function choosePreset(preset: AIProviderPreset) {
        const form: WizardForm = {
            id: '',
            preset,
            name: preset.label,
            kind: preset.kind,
            base_url: preset.base_url,
            model: preset.models[0] ?? '',
            api_key: '',
            clear_api_key: false,
        };
        setWizard({
            step: 'configure',
            form,
            models: preset.models,
            modelsLoading: false,
            modelsError: '',
            manualModel: preset.models.length === 0,
            advanced: preset.base_url === '',
            probe: null,
            probeError: '',
        });
        if (!preset.key_required) void loadModels(form);
    }

    function editConnection(connection: AIConnection) {
        const preset =
            catalog.find((item) => item.kind === connection.kind && item.base_url && item.base_url === connection.base_url) ??
            catalog.find((item) => item.id === 'custom') ??
            null;
        setWizard({
            step: 'configure',
            form: {
                id: connection.id,
                preset,
                name: connection.name,
                kind: connection.kind,
                base_url: connection.base_url,
                model: connection.model,
                api_key: '',
                clear_api_key: false,
            },
            models: preset?.models ?? [],
            modelsLoading: false,
            modelsError: '',
            manualModel: true,
            advanced: !preset || !preset.base_url,
            probe: null,
            probeError: '',
        });
    }

    async function saveWizard(testAfter: boolean) {
        if (!wizard) return;
        const form = wizard.form;
        if (!form.name.trim()) {
            setWizard({ ...wizard, probeError: 'Give the connection a name.' });
            return;
        }
        if (!form.model.trim()) {
            setWizard({ ...wizard, probeError: 'Choose or enter a model.' });
            return;
        }
        setWorking(testAfter ? 'test-wizard' : 'save-wizard');
        onError('');
        try {
            const saved = await saveAIConnection(connectionInput(form));
            onSettings(saved);
            if (!testAfter) {
                setWizard(null);
                onNotice('AI connection saved.');
                return;
            }
            let id = form.id;
            if (!id) {
                id = saved.ai.connections.find((connection) => connection.name === form.name.trim())?.id ?? saved.ai.active_id;
            }
            const probe = await testProviderConnection(id);
            setWizard((current) =>
                current ? { ...current, form: { ...current.form, id }, probe, probeError: '', clear_api_key: false } : current,
            );
            onNotice('AI connection saved.');
        } catch (e) {
            setWizard((current) => (current ? { ...current, probeError: (e as Error).message } : current));
        } finally {
            setWorking('');
        }
    }

    function removeConnection(connection: AIConnection) {
        if (!window.confirm(`Delete the AI connection “${connection.name}”?`)) return;
        void run('delete', async () => {
            onSettings(await deleteAIConnection(connection.id));
            onNotice('AI connection deleted.');
        });
    }

    function testConnection(connection: AIConnection) {
        void run(`test:${connection.id}`, async () => {
            const result = await testProviderConnection(connection.id);
            setProbes((current) => ({ ...current, [connection.id]: result }));
        });
    }

    const providerGroups = useMemo(
        () =>
            groups
                .map((group) => ({ ...group, items: catalog.filter((preset) => preset.group === group.key) }))
                .filter((group) => group.items.length > 0),
        [catalog],
    );

    return (
        <Card aria-labelledby="settings-ai-title">
            <CardHeader>
                <CardTitle id="settings-ai-title" role="heading" aria-level={3}>
                    AI connection
                </CardTitle>
                <CardDescription>
                    Connections stay on this device, never in workspace backups. Keys are shown only as a status, never
                    as values.
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center gap-2">
                    {settings.ai.available ? <Badge>Connected</Badge> : <Badge variant="secondary">Not connected</Badge>}
                    <span className="min-w-0 break-words text-sm">
                        {settings.ai.available
                            ? `${activeName} · ${settings.ai.model}`
                            : (settings.ai.reason || 'No model connection is configured.')}
                    </span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="ml-auto"
                        disabled={working !== '' || connections.length >= 10}
                        onClick={() => setWizard(newWizard())}
                    >
                        Add connection
                    </Button>
                </div>

                {connections.length > 0 && (
                    <div role="radiogroup" aria-label="Active AI connection" className="flex flex-col gap-2">
                        {connections.map((connection) => {
                            const probe = probes[connection.id];
                            return (
                                <div key={connection.id} className="flex flex-col gap-1 rounded-lg border border-border p-3">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <input
                                            type="radio"
                                            name="active-ai-connection"
                                            aria-label={`Use ${connection.name}`}
                                            className="size-4 accent-primary"
                                            checked={settings.ai.active_id === connection.id}
                                            disabled={working !== ''}
                                            onChange={() =>
                                                void run('activate', async () => {
                                                    onSettings(await activateAIConnection(connection.id));
                                                    onNotice('Active AI connection changed.');
                                                })
                                            }
                                        />
                                        <span className="min-w-0 flex-1 truncate text-sm font-medium">{connection.name}</span>
                                        <Badge variant="outline">{kindLabel(connection.kind)}</Badge>
                                        <KeyBadge status={connection.api_key} />
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            disabled={working !== ''}
                                            onClick={() => editConnection(connection)}
                                        >
                                            Edit
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            disabled={working !== ''}
                                            onClick={() => testConnection(connection)}
                                        >
                                            {working === `test:${connection.id}` && <Spinner className="size-3" />}
                                            Test
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            className="text-destructive"
                                            disabled={working !== ''}
                                            onClick={() => removeConnection(connection)}
                                        >
                                            Delete
                                        </Button>
                                    </div>
                                    <div className="truncate text-xs text-muted-foreground">
                                        {connection.model || 'No model'} · {connection.base_url || 'Default endpoint'}
                                    </div>
                                    {probe &&
                                        (probe.available ? (
                                            <p className="text-xs text-muted-foreground">
                                                Connected · {probe.latency_ms} ms
                                            </p>
                                        ) : (
                                            <p className="break-words text-xs text-destructive">
                                                {probe.error ? `${probe.error.code}: ${probe.error.message}` : 'The provider did not answer.'}
                                            </p>
                                        ))}
                                </div>
                            );
                        })}
                    </div>
                )}

                {catalogError && (
                    <Alert variant="destructive">
                        <AlertDescription className="break-words">{catalogError}</AlertDescription>
                    </Alert>
                )}

                {wizard && (
                    <div className="flex flex-col gap-4 rounded-lg border border-border p-3">
                        {wizard.step === 'provider' ? (
                            <>
                                <div className="flex items-center justify-between gap-2">
                                    <h4 className="text-sm font-medium">Choose a provider</h4>
                                    <Button type="button" variant="ghost" size="sm" onClick={() => setWizard(null)}>
                                        Cancel
                                    </Button>
                                </div>
                                {providerGroups.length === 0 && !catalogError && (
                                    <p className="text-sm text-muted-foreground">Loading providers…</p>
                                )}
                                {providerGroups.map((group) => (
                                    <FieldSet key={group.key}>
                                        <div className="flex flex-col gap-1">
                                            <h5 className="text-xs font-medium tracking-wide uppercase text-muted-foreground">
                                                {group.label}
                                            </h5>
                                            <p className="text-xs text-muted-foreground">{group.description}</p>
                                        </div>
                                        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                                            {group.items.map((preset) => (
                                                <Button
                                                    key={preset.id}
                                                    type="button"
                                                    variant="outline"
                                                    className="h-auto flex-col items-start gap-1 whitespace-normal p-3 text-left"
                                                    onClick={() => choosePreset(preset)}
                                                >
                                                    <span className="text-sm font-medium">{preset.label}</span>
                                                    <span className="text-xs font-normal text-muted-foreground">
                                                        {preset.key_required ? 'API key' : 'No key needed'}
                                                    </span>
                                                </Button>
                                            ))}
                                        </div>
                                    </FieldSet>
                                ))}
                            </>
                        ) : (
                            <>
                                <div className="flex flex-wrap items-center gap-2">
                                    <h4 className="text-sm font-medium">
                                        {wizard.form.id ? 'Edit connection' : `New connection · ${wizard.form.preset?.label ?? 'Custom'}`}
                                    </h4>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        className="ml-auto"
                                        onClick={() => setWizard(null)}
                                    >
                                        Cancel
                                    </Button>
                                </div>
                                <FieldGroup>
                                    <Field>
                                        <FieldLabel htmlFor="ai-connection-name">Connection name</FieldLabel>
                                        <Input
                                            id="ai-connection-name"
                                            value={wizard.form.name}
                                            onChange={(e) =>
                                                setWizard({ ...wizard, form: { ...wizard.form, name: e.target.value } })
                                            }
                                        />
                                    </Field>

                                    {(wizard.form.preset?.key_required || wizard.form.id || wizard.advanced) && (
                                        <Field>
                                            <FieldLabel htmlFor="ai-connection-key">
                                                {wizard.form.preset?.key_required ? 'API key' : 'API key (optional)'}
                                            </FieldLabel>
                                            <Input
                                                id="ai-connection-key"
                                                type="password"
                                                autoComplete="off"
                                                placeholder={
                                                    wizard.form.clear_api_key
                                                        ? 'Saved key will be cleared'
                                                        : wizard.form.id
                                                          ? 'Leave blank to keep the saved key'
                                                          : (wizard.form.preset?.key_hint ?? 'API key, if the endpoint needs one')
                                                }
                                                value={wizard.form.api_key}
                                                onChange={(e) =>
                                                    setWizard({
                                                        ...wizard,
                                                        form: { ...wizard.form, api_key: e.target.value, clear_api_key: false },
                                                    })
                                                }
                                            />
                                            {wizard.form.id && (
                                                <FieldDescription>
                                                    {wizard.form.clear_api_key ? (
                                                        <Button
                                                            type="button"
                                                            variant="link"
                                                            size="sm"
                                                            className="h-auto p-0"
                                                            onClick={() =>
                                                                setWizard({
                                                                    ...wizard,
                                                                    form: { ...wizard.form, clear_api_key: false },
                                                                })
                                                            }
                                                        >
                                                            Keep the saved key
                                                        </Button>
                                                    ) : (
                                                        <Button
                                                            type="button"
                                                            variant="link"
                                                            size="sm"
                                                            className="h-auto p-0"
                                                            onClick={() =>
                                                                setWizard({
                                                                    ...wizard,
                                                                    form: { ...wizard.form, api_key: '', clear_api_key: true },
                                                                })
                                                            }
                                                        >
                                                            Clear the saved key
                                                        </Button>
                                                    )}
                                                </FieldDescription>
                                            )}
                                        </Field>
                                    )}

                                    <Field>
                                        <div className="flex flex-wrap items-center gap-2">
                                            <FieldLabel htmlFor="ai-connection-model">Model</FieldLabel>
                                            <Button
                                                type="button"
                                                variant="outline"
                                                size="sm"
                                                className="ml-auto"
                                                disabled={wizard.modelsLoading}
                                                onClick={() => void loadModels(wizard.form)}
                                            >
                                                {wizard.modelsLoading && <Spinner className="size-3" />}
                                                Load models
                                            </Button>
                                        </div>
                                        {wizard.models.length > 0 && !wizard.manualModel ? (
                                            <div className="flex flex-wrap items-center gap-2">
                                                <Select
                                                    value={wizard.form.model}
                                                    items={wizard.models.map((model) => ({ value: model, label: model }))}
                                                    onValueChange={(value) =>
                                                        setWizard({
                                                            ...wizard,
                                                            form: { ...wizard.form, model: value ?? '' },
                                                        })
                                                    }
                                                >
                                                    <SelectTrigger id="ai-connection-model" className="w-full">
                                                        <SelectValue />
                                                    </SelectTrigger>
                                                    <SelectContent>
                                                        {wizard.models.map((model) => (
                                                            <SelectItem key={model} value={model}>
                                                                {model}
                                                            </SelectItem>
                                                        ))}
                                                    </SelectContent>
                                                </Select>
                                                <Button
                                                    type="button"
                                                    variant="ghost"
                                                    size="sm"
                                                    onClick={() => setWizard({ ...wizard, manualModel: true })}
                                                >
                                                    Enter manually
                                                </Button>
                                            </div>
                                        ) : (
                                            <div className="flex flex-wrap items-center gap-2">
                                                <Input
                                                    id="ai-connection-model"
                                                    className="min-w-0 flex-1"
                                                    placeholder="model name"
                                                    value={wizard.form.model}
                                                    onChange={(e) =>
                                                        setWizard({
                                                            ...wizard,
                                                            form: { ...wizard.form, model: e.target.value },
                                                        })
                                                    }
                                                />
                                                {wizard.models.length > 0 && (
                                                    <Button
                                                        type="button"
                                                        variant="ghost"
                                                        size="sm"
                                                        onClick={() => setWizard({ ...wizard, manualModel: false })}
                                                    >
                                                        Choose from list
                                                    </Button>
                                                )}
                                            </div>
                                        )}
                                        {wizard.modelsError && (
                                            <FieldDescription className="text-destructive">{wizard.modelsError}</FieldDescription>
                                        )}
                                    </Field>

                                    <div>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            onClick={() => setWizard({ ...wizard, advanced: !wizard.advanced })}
                                        >
                                            {wizard.advanced ? 'Hide advanced' : 'Advanced'}
                                        </Button>
                                    </div>
                                    {(wizard.advanced || wizard.form.base_url === '') && (
                                        <Field>
                                            <FieldLabel htmlFor="ai-connection-base-url">Base URL</FieldLabel>
                                            <Input
                                                id="ai-connection-base-url"
                                                placeholder="https://api.example.com/v1"
                                                value={wizard.form.base_url}
                                                onChange={(e) =>
                                                    setWizard({
                                                        ...wizard,
                                                        form: { ...wizard.form, base_url: e.target.value },
                                                    })
                                                }
                                            />
                                            <FieldDescription>
                                                http or https. Most providers need the versioned root (for example /v1).
                                            </FieldDescription>
                                        </Field>
                                    )}
                                </FieldGroup>

                                {wizard.probe &&
                                    (wizard.probe.available ? (
                                        <Alert role="status">
                                            <AlertTitle>Connection succeeded</AlertTitle>
                                            <AlertDescription>
                                                {kindLabel(wizard.probe.provider)} · {wizard.probe.model} ·{' '}
                                                {wizard.probe.latency_ms} ms
                                            </AlertDescription>
                                        </Alert>
                                    ) : (
                                        <Alert variant="destructive">
                                            <AlertTitle>Connection failed</AlertTitle>
                                            <AlertDescription className="break-words">
                                                {wizard.probe.error
                                                    ? `${wizard.probe.error.code}: ${wizard.probe.error.message}`
                                                    : 'The provider did not answer.'}
                                            </AlertDescription>
                                        </Alert>
                                    ))}
                                {wizard.probeError && (
                                    <Alert variant="destructive">
                                        <AlertDescription className="break-words">{wizard.probeError}</AlertDescription>
                                    </Alert>
                                )}

                                <div className="flex flex-wrap items-center gap-2">
                                    {!wizard.form.id && wizard.form.preset && (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            onClick={() =>
                                                setWizard({
                                                    ...wizard,
                                                    step: 'provider',
                                                    form: { ...wizard.form, preset: null },
                                                })
                                            }
                                        >
                                            Back
                                        </Button>
                                    )}
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className="ml-auto"
                                        disabled={working !== ''}
                                        onClick={() => void saveWizard(true)}
                                    >
                                        {working === 'test-wizard' && <Spinner className="size-3" />}
                                        Test connection
                                    </Button>
                                    <Button
                                        type="button"
                                        size="sm"
                                        disabled={working !== ''}
                                        onClick={() => void saveWizard(false)}
                                    >
                                        {working === 'save-wizard' && <Spinner className="size-3" />}
                                        Save connection
                                    </Button>
                                </div>
                            </>
                        )}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
