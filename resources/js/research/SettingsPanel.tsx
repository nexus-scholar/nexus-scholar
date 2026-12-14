import { useCallback, useEffect, useState } from 'react';

import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Field, FieldGroup, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';

import type { KeyStatus, Settings } from './api';
import { getSettings, updateSettings } from './api';
import AIConnections from './AIConnections';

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
    const [defaultSeat, setDefaultSeat] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [saved, setSaved] = useState('');

    const apply = useCallback((view: Settings) => {
        setSettings(view);
        setEmail(view.contact_email);
        setDefaultSeat(view.general.default_seat);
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

            {settings && (
                <AIConnections
                    settings={settings}
                    onSettings={(view) => {
                        setSettings(view);
                        setSaved('');
                    }}
                    onError={setError}
                    onNotice={setSaved}
                />
            )}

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
