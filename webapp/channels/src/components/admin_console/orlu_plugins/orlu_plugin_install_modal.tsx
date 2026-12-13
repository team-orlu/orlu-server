// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {GenericModal} from '@orlu/components';
import type {OrluPlugin, OrluPluginManifest} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import OrluPluginInfo from './orlu_plugin_info';
import TeamCheckboxes, {TeamsLoadError} from './team_checkboxes';
import useAllTeams from './use_all_teams';

type Props = {
    onInstalled: (plugin: OrluPlugin) => void;

    // The server may have saved the plugin before the request failed, so the caller reloads its list.
    onInstallFailed: () => void;
    onExited: () => void;
};

// Manifest URL -> preview of what the plugin asks for -> teams -> install.
export default function OrluPluginInstallModal({onInstalled, onInstallFailed, onExited}: Props) {
    const {formatMessage} = useIntl();
    const {teams, failed: teamsFailed} = useAllTeams();
    const [url, setUrl] = useState('');
    const [preview, setPreview] = useState<{url: string; manifest: OrluPluginManifest}>();
    const [teamIds, setTeamIds] = useState<string[]>([]);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');

    const run = async (action: () => Promise<void>) => {
        setBusy(true);
        setError('');
        try {
            await action();
        } catch (e) {
            setError((e as {message?: string})?.message || formatMessage({id: 'admin.orlu_plugins.install.error', defaultMessage: 'Could not complete the request.'}));
        } finally {
            setBusy(false);
        }
    };

    const doPreview = () => run(async () => {
        setPreview(undefined);
        setPreview({url, manifest: await Client4.previewOrluPlugin(url)});
    });

    const install = () => run(async () => {
        let plugin;
        try {
            plugin = await Client4.installOrluPlugin(preview!.url, teamIds);
        } catch (e) {
            onInstallFailed();
            throw e;
        }
        onInstalled(plugin);
        onExited();
    });

    return (
        <GenericModal
            id='OrluPluginInstallModal'
            compassDesign={true}
            ariaLabel={formatMessage({id: 'admin.orlu_plugins.install.title', defaultMessage: 'Install plugin'})}
            modalHeaderText={formatMessage({id: 'admin.orlu_plugins.install.title', defaultMessage: 'Install plugin'})}
            onExited={onExited}
            handleCancel={onExited}
            handleConfirm={install}
            autoCloseOnConfirmButton={false}
            isConfirmDisabled={busy || !preview || teamIds.length === 0}
            confirmButtonText={formatMessage({id: 'admin.orlu_plugins.install.confirm', defaultMessage: 'Install'})}
        >
            <div className='form-group'>
                <label htmlFor='OrluPluginManifestUrl'>
                    <FormattedMessage
                        id='admin.orlu_plugins.install.manifest_url'
                        defaultMessage='Manifest URL'
                    />
                </label>
                <input
                    id='OrluPluginManifestUrl'
                    type='url'
                    className='form-control'
                    value={url}
                    disabled={busy}
                    onChange={(e) => {
                        setUrl(e.target.value);
                        setPreview(undefined);
                    }}
                />
                <button
                    type='button'
                    className='btn btn-tertiary'
                    disabled={busy || url.trim() === ''}
                    onClick={doPreview}
                >
                    <FormattedMessage
                        id='admin.orlu_plugins.install.preview'
                        defaultMessage='Preview'
                    />
                </button>
            </div>
            {preview && (
                <>
                    <OrluPluginInfo manifest={preview.manifest}/>
                    <fieldset>
                        <legend>
                            <FormattedMessage
                                id='admin.orlu_plugins.install.teams'
                                defaultMessage='Teams to add the plugin bot to'
                            />
                        </legend>
                        <TeamCheckboxes
                            teams={teams}
                            selected={teamIds}
                            onChange={setTeamIds}
                        />
                    </fieldset>
                </>
            )}
            {teamsFailed && <TeamsLoadError/>}
            {error && (
                <div
                    role='alert'
                    className='has-error'
                >{error}</div>
            )}
        </GenericModal>
    );
}
