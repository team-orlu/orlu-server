// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useId, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import type {OrluPluginSettingDef, OrluPluginSettingsView} from '@orlu/types/orlu_plugins';

type Props = {
    defs: OrluPluginSettingDef[];
    values: OrluPluginSettingsView;

    // Team layer: a key with no value of its own falls back to the server default.
    inheritedHint?: boolean;
    onSave: (patch: Record<string, string | null>) => Promise<void>;

    // Fires with true while the form holds unsaved edits; false again after a save, a revert or unmount.
    onDirtyChange?: (dirty: boolean) => void;
};

function storedString(values: OrluPluginSettingsView, key: string): string | undefined {
    const v = values[key];
    if (typeof v === 'string') {
        return v;
    }
    return typeof v === 'boolean' ? String(v) : undefined;
}

function without(patch: Record<string, string | null>, key: string) {
    const rest = {...patch};
    delete rest[key];
    return rest;
}

function isConfigured(v: OrluPluginSettingsView[string] | undefined) {
    return typeof v === 'object' && v?.configured === true;
}

// Edits one layer of plugin settings. The patch holds only the keys the user changed:
// a string saves, null deletes. A configured secret is never shown and stays out of the patch unless changed.
export default function OrluPluginSettingsForm({defs, values, inheritedHint, onSave, onDirtyChange}: Props) {
    const {formatMessage} = useIntl();
    const idPrefix = useId();
    const [patch, setPatch] = useState<Record<string, string | null>>({});
    const [changingSecret, setChangingSecret] = useState<Record<string, boolean>>({});
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const dirty = Object.keys(patch).length > 0;

    useEffect(() => {
        onDirtyChange?.(dirty);
        return () => onDirtyChange?.(false);
    }, [dirty, onDirtyChange]);

    const edit = (def: OrluPluginSettingDef, next: string | null) => {
        setPatch((prev) => {
            const rest = without(prev, def.key);
            const original = storedString(values, def.key);

            // Back to what is stored (an empty box for an unset key) is no change.
            if (def.type !== 'secret' && (next ?? '') === (original ?? '')) {
                return rest;
            }
            return next === '' && def.type !== 'secret' ? {...rest, [def.key]: null} : {...rest, [def.key]: next};
        });
    };

    const save = async () => {
        setSaving(true);
        setError('');
        try {
            await onSave(patch);
            setPatch({});
            setChangingSecret({});
        } catch (e) {
            setError((e as {message?: string})?.message || formatMessage({id: 'admin.orlu_plugins.settings.save_error', defaultMessage: 'Could not save the settings.'}));
        } finally {
            setSaving(false);
        }
    };

    const field = (def: OrluPluginSettingDef) => {
        const id = `${idPrefix}-${def.key}`;
        const describedBy = def.help_text ? `${id}-help` : undefined;
        const edited = def.key in patch;
        const text = edited ? (patch[def.key] ?? '') : (storedString(values, def.key) ?? '');
        const unset = storedString(values, def.key) === undefined && !isConfigured(values[def.key]);
        const showInherited = inheritedHint && (edited ? patch[def.key] === null && def.type !== 'secret' : unset);

        let input: React.ReactNode;
        switch (def.type) {
        case 'bool': {
            const current = edited ? patch[def.key] : storedString(values, def.key);

            // The server accepts a bool default as a JSON bool or as "true"/"false".
            const defaultOn = def.default === true || def.default === 'true';

            // A team layer without its own value does not know the effective value: show it as inherited, not as the manifest default.
            const inherited = current == null && Boolean(inheritedHint);
            const checked = current == null ? !inherited && defaultOn : current === 'true';
            input = (
                <>
                    <input
                        id={id}
                        ref={(el) => {
                            if (el) {
                                el.indeterminate = inherited;
                            }
                        }}
                        type='checkbox'
                        checked={checked}
                        aria-describedby={describedBy}
                        onChange={(e) => edit(def, String(e.target.checked))}
                    />
                    {(edited ? patch[def.key] !== null : !unset) && (
                        <button
                            type='button'
                            className='btn btn-link'
                            onClick={() => edit(def, null)}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.reset'
                                defaultMessage='Use default'
                            />
                        </button>
                    )}
                </>
            );
            break;
        }
        case 'select':
            input = (
                <select
                    id={id}
                    className='form-control'
                    value={text}
                    aria-describedby={describedBy}
                    onChange={(e) => edit(def, e.target.value)}
                >
                    <option value=''/>
                    {def.options?.map((o) => (
                        <option
                            key={o.value}
                            value={o.value}
                        >{o.label}</option>
                    ))}
                </select>
            );
            break;
        case 'secret':
            if (isConfigured(values[def.key]) && edited && patch[def.key] === null) {
                input = (
                    <>
                        <span id={id}>
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.secret_removed'
                                defaultMessage='Will be removed when you save'
                            />
                        </span>
                        <button
                            type='button'
                            className='btn btn-link'
                            onClick={() => setPatch((prev) => without(prev, def.key))}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.keep_secret'
                                defaultMessage='Keep'
                            />
                        </button>
                    </>
                );
            } else if (isConfigured(values[def.key]) && !changingSecret[def.key]) {
                input = (
                    <>
                        <span id={id}>
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.configured'
                                defaultMessage='Configured'
                            />
                        </span>
                        <button
                            type='button'
                            className='btn btn-link'
                            onClick={() => setChangingSecret((prev) => ({...prev, [def.key]: true}))}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.change_secret'
                                defaultMessage='Change'
                            />
                        </button>
                        <button
                            type='button'
                            className='btn btn-link'
                            onClick={() => edit(def, null)}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.settings.remove_secret'
                                defaultMessage='Remove'
                            />
                        </button>
                    </>
                );
            } else {
                input = (
                    <input
                        id={id}
                        type='password'
                        className='form-control'
                        autoComplete='new-password'
                        value={edited ? (patch[def.key] ?? '') : ''}
                        aria-describedby={describedBy}
                        onChange={(e) => (e.target.value === '' ? setPatch((prev) => without(prev, def.key)) : edit(def, e.target.value))}
                    />
                );
            }
            break;
        default:
            input = (
                <input
                    id={id}
                    type='text'
                    className='form-control'
                    value={text}
                    aria-describedby={describedBy}
                    onChange={(e) => edit(def, e.target.value)}
                />
            );
        }

        return (
            <div
                key={def.key}
                className='form-group'
            >
                <label htmlFor={id}>{def.label}</label>
                {input}
                {def.help_text && (
                    <div
                        id={`${id}-help`}
                        className='help-text'
                    >{def.help_text}</div>
                )}
                {showInherited && (
                    <div className='help-text'>
                        <FormattedMessage
                            id='admin.orlu_plugins.settings.inherited'
                            defaultMessage='Using the server default'
                        />
                    </div>
                )}
            </div>
        );
    };

    return (
        <div className='OrluPluginSettingsForm'>
            {defs.map(field)}
            {error && (
                <div
                    role='alert'
                    className='has-error'
                >{error}</div>
            )}
            <button
                type='button'
                className='btn btn-primary'
                disabled={saving || !dirty}
                onClick={save}
            >
                <FormattedMessage
                    id='admin.orlu_plugins.settings.save'
                    defaultMessage='Save'
                />
            </button>
        </div>
    );
}
