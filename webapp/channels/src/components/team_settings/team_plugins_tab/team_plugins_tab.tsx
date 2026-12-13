// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useId, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import type {OrluPluginSettingsView, OrluTeamPlugin} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import OrluPluginSettingsForm from 'components/admin_console/orlu_plugins/orlu_plugin_settings_form';
import {statusMessages} from 'components/admin_console/orlu_plugins/strings';

type Props = {
    teamId: string;
    areThereUnsavedChanges: boolean;
    showTabSwitchError: boolean;
    setAreThereUnsavedChanges: (unsaved: boolean) => void;
    setShowTabSwitchError: (error: boolean) => void;
};

const SHOW_TAB_SWITCH_ERROR_TIMEOUT = 3000;

// Team admins edit only the team layer of each plugin's settings; an unset key falls back to the server default.
export default function TeamPluginsTab({teamId, areThereUnsavedChanges, showTabSwitchError, setAreThereUnsavedChanges, setShowTabSwitchError}: Props) {
    const {formatMessage} = useIntl();
    const selectId = useId();
    const [plugins, setPlugins] = useState<OrluTeamPlugin[]>();
    const [selectedId, setSelectedId] = useState('');
    const [values, setValues] = useState<OrluPluginSettingsView>();
    const [error, setError] = useState('');
    const latest = useRef('');

    const fail = (e: unknown) => {
        setError((e as {message?: string})?.message || formatMessage({id: 'team_settings.plugins.error', defaultMessage: 'Could not complete the request.', description: 'Fallback error shown in the team settings plugins tab when a request fails without a server message.'}));
    };

    useEffect(() => {
        let cancelled = false;
        Client4.getTeamOrluPlugins(teamId).then((list) => {
            if (!cancelled) {
                setPlugins(list);
            }
        }, (e) => {
            if (!cancelled) {
                fail(e);
            }
        });
        return () => {
            cancelled = true;
        };

        // fail only reads formatMessage; the list reloads when the team changes.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [teamId]);

    const choose = async (id: string) => {
        // Like the modal does for tab switches: stay put and warn until the edits are saved.
        if (areThereUnsavedChanges) {
            setShowTabSwitchError(true);
            setTimeout(() => setShowTabSwitchError(false), SHOW_TAB_SWITCH_ERROR_TIMEOUT);
            return;
        }
        latest.current = id;
        setSelectedId(id);
        setValues(undefined);
        setError('');
        if (!id) {
            return;
        }
        try {
            const loaded = await Client4.getOrluPluginSettings(id, teamId);
            if (latest.current === id) {
                setValues(loaded);
            }
        } catch (e) {
            if (latest.current === id) {
                fail(e);
            }
        }
    };

    const selected = plugins?.find((p) => p.id === selectedId);

    return (
        <div className='TeamPluginsTab'>
            <h3>
                <FormattedMessage
                    id='team_settings.plugins.title'
                    defaultMessage='Plugins'
                    description='Heading of the plugins tab in the team settings dialog.'
                />
            </h3>
            {error && (
                <div
                    role='alert'
                    className='has-error'
                >{error}</div>
            )}
            {plugins?.length === 0 && (
                <p>
                    <FormattedMessage
                        id='team_settings.plugins.empty'
                        defaultMessage='No plugins have been added to this team.'
                        description='Shown in the team settings plugins tab when no plugin bot has been added to the team.'
                    />
                </p>
            )}
            {plugins && plugins.length > 0 && (
                <div className='form-group'>
                    <label htmlFor={selectId}>
                        <FormattedMessage
                            id='team_settings.plugins.select'
                            defaultMessage='Plugin'
                            description='Label of the dropdown that picks which plugin to edit the team settings of.'
                        />
                    </label>
                    <select
                        id={selectId}
                        className='form-control'
                        value={selectedId}
                        onChange={(e) => choose(e.target.value)}
                    >
                        <option value=''>
                            {formatMessage({id: 'team_settings.plugins.choose', defaultMessage: 'Choose a plugin', description: 'Blank first option of the plugin dropdown in the team settings plugins tab.'})}
                        </option>
                        {plugins.map((p) => (
                            <option
                                key={p.id}
                                value={p.id}
                            >
                                {p.status === 'enabled' ? p.name : `${p.name} (${formatMessage(statusMessages[p.status])})`}
                            </option>
                        ))}
                    </select>
                </div>
            )}
            {selected && selected.status !== 'enabled' && (
                <p>
                    <FormattedMessage
                        id='team_settings.plugins.status'
                        defaultMessage='Status: {status}'
                        description='Shown for a plugin that is not enabled; {status} is its status such as Disabled.'
                        values={{status: formatMessage(statusMessages[selected.status])}}
                    />
                </p>
            )}
            {showTabSwitchError && (
                <div
                    role='alert'
                    className='has-error'
                >
                    <FormattedMessage
                        id='team_settings.plugins.unsaved'
                        defaultMessage='Save your changes before switching.'
                        description='Warning in the team settings plugins tab when another plugin or tab is chosen while edits are unsaved.'
                    />
                </div>
            )}
            {selected && values && selected.settings.length === 0 && (
                <p>
                    <FormattedMessage
                        id='team_settings.plugins.no_settings'
                        defaultMessage='This plugin has no team settings.'
                        description='Shown in the team settings plugins tab when the chosen plugin defines no settings.'
                    />
                </p>
            )}
            {selected && values && selected.settings.length > 0 && (
                <OrluPluginSettingsForm
                    key={`${teamId}-${selected.id}`}
                    defs={selected.settings}
                    values={values}
                    inheritedHint={true}
                    onDirtyChange={setAreThereUnsavedChanges}
                    onSave={async (patch) => {
                        const saved = await Client4.updateOrluPluginSettings(selected.id, patch, teamId);

                        // Another plugin may have been chosen while this save was pending.
                        if (latest.current === selected.id) {
                            setValues(saved);
                        }
                    }}
                />
            )}
        </div>
    );
}
