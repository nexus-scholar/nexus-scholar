// text renders an unknown JSON value without falling back to "[object Object]".
export function text(value: unknown): string {
    switch (typeof value) {
        case 'string':
            return value;
        case 'number':
        case 'boolean':
            return JSON.stringify(value);
        case 'object':
            return value === null ? '' : (JSON.stringify(value) ?? '');
        default:
            return '';
    }
}

export function fmt(value: unknown): string {
    if (value === null || value === undefined || value === '') return '—';
    if (typeof value === 'boolean') return value ? 'Yes' : 'No';
    if (Array.isArray(value)) return value.length ? value.map(text).join(', ') : 'None';
    if (typeof value === 'object') return JSON.stringify(value);
    return text(value);
}

export function languageName(code: string): string {
    const names: Record<string, string> = {
        en: 'English',
        fr: 'French',
        ar: 'Arabic',
        de: 'German',
        es: 'Spanish',
        it: 'Italian',
        pt: 'Portuguese',
        nl: 'Dutch',
        zh: 'Chinese',
        ja: 'Japanese',
    };
    return names[code.split('-')[0].toLowerCase()] ?? code;
}

export function languageText(
    scope: { mode?: string; languages?: string[] } | undefined,
    label: string | undefined,
): string {
    const baseLabel = label?.replace(/\s*·\s*Template default\s*$/, '');
    if (baseLabel) return baseLabel;
    if (scope?.mode === 'unrestricted') return 'No language restriction';
    if (scope?.languages?.length === 1) return `${languageName(scope.languages[0])} only`;
    if (scope?.languages?.length) return scope.languages.map(languageName).join(', ');
    return 'Not specified';
}

export function provenanceText(origin: string | undefined): string | null {
    if (origin === 'researcher') return 'Chosen by you';
    if (origin === 'template') return 'Template default';
    return origin || null;
}

export function decodeProtocol(bytes: string | undefined): Record<string, unknown> | null {
    if (!bytes) return null;
    try {
        const binary = atob(bytes.replace(/\s/g, ''));
        const data = Uint8Array.from(binary, (c) => c.charCodeAt(0));
        const parsed = JSON.parse(new TextDecoder().decode(data)) as unknown;
        return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
            ? (parsed as Record<string, unknown>)
            : null;
    } catch {
        return null;
    }
}
