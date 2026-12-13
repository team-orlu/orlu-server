// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import type {OrluPlugin, OrluPluginManifest, OrluPluginSettingsView} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import ConfirmModal from 'components/confirm_modal';
import AdminHeader from 'components/widgets/admin_console/admin_header';

import {getHistory} from 'utils/browser_history';

import OrluPluginInfo from './orlu_plugin_info';
import OrluPluginSettingsForm from './orlu_plugin_settings_form';
import {PLUGIN_PATH, permissionMessages, statusMessages} from './strings';
import TeamCheckboxes, {TeamsLoadError} from './team_checkboxes';
import useAllTeams from './use_all_teams';

type Props = {
    match: {params: {plugin_id: string}};
};

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x));

export default function OrluPluginDetail({match}: Props) {
    const pluginId = match.params.plugin_id;
    const {formatMessage} = useIntl();
    const {teams, failed: teamsFailed} = useAllTeams();
    const [plugin, setPlugin] = useState<OrluPlugin>();
    const [teamIds, setTeamIds] = useState<string[]>([]);
    const [proposal, setProposal] = useState<OrluPluginManifest>();
    const [serverValues, setServerValues] = useState<OrluPluginSettingsView>({});
    const [settingsTeam, setSettingsTeam] = useState('');

    // undefined while the chosen team's values load (or failed to load): the form stays hidden then.
    const [teamValues, setTeamValues] = useState<OrluPluginSettingsView>();
    const latestTeam = useRef('');
    const [showDelete, setShowDelete] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');

    const fail = useCallback((e: unknown) => {
        setError((e as {message?: string})?.message || formatMessage({id: 'admin.orlu_plugins.detail.error', defaultMessage: 'Could not complete the request.'}));
    }, [formatMessage]);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const [p, values] = await Promise.all([Client4.getOrluPlugin(pluginId), Client4.getOrluPluginSettings(pluginId)]);
                if (!cancelled) {
                    setPlugin(p);
                    setTeamIds(p.team_ids ?? []);
                    setServerValues(values);
                }
            } catch (e) {
                if (!cancelled) {
                    fail(e);
                }
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [pluginId, fail]);

    const run = async (action: () => Promise<void>) => {
        setBusy(true);
        setError('');
        try {
            await action();
        } catch (e) {
            fail(e);
        } finally {
            setBusy(false);
        }
    };

    // Enable, disable, reconnect and refresh return the plugin without the team ids and counts.
    const merge = (updated: OrluPlugin) => setPlugin((prev) => ({...prev, ...updated}));

    const changeStatus = (call: (id: string) => Promise<OrluPlugin>) => run(async () => merge(await call(pluginId)));

    const refresh = (approve: boolean) => run(async () => {
        const result = await Client4.refreshOrluPlugin(pluginId, approve);
        if (result.needs_approval) {
            setProposal(result.manifest);
        } else {
            setProposal(undefined);
            if (result.plugin) {
                merge(result.plugin);
            }
        }
    });

    const saveTeams = () => run(async () => {
        await Client4.setOrluPluginTeams(pluginId, teamIds);
        setPlugin((prev) => prev && {...prev, team_ids: teamIds});
        if (!teamIds.includes(settingsTeam)) {
            latestTeam.current = '';
            setSettingsTeam('');
            setTeamValues(undefined);
        }
    });

    const remove = () => run(async () => {
        await Client4.deleteOrluPlugin(pluginId);
        getHistory().push(PLUGIN_PATH);
    });

    const chooseSettingsTeam = (teamId: string) => run(async () => {
        latestTeam.current = teamId;
        setSettingsTeam(teamId);
        setTeamValues(undefined);
        if (!teamId) {
            return;
        }
        const values = await Client4.getOrluPluginSettings(pluginId, teamId);

        // Ignore the answer when another team was picked meanwhile.
        if (latestTeam.current === teamId) {
            setTeamValues(values);
        }
    });

    if (!plugin) {
        return (
            <div className='wrapper--fixed'>
                {error && (
                    <div
                        role='alert'
                        className='has-error'
                    >{error}</div>
                )}
            </div>
        );
    }

    const {manifest, status} = plugin;
    const defs = manifest.settings ?? [];
    const permissionLabel = (p: string) => (p in permissionMessages ? formatMessage(permissionMessages[p as keyof typeof permissionMessages]) : p);
    const addedPermissions = proposal ? proposal.permissions.filter((p) => !manifest.permissions.includes(p)) : [];
    const addedEvents = proposal ? proposal.events.filter((e) => !manifest.events.includes(e)) : [];
    const botTeams = teams.filter((t) => plugin.team_ids?.includes(t.id));

    return (
        <div className='wrapper--fixed'>
            <AdminHeader withBackButton={true}>
                <div>
                    <Link
                        to={PLUGIN_PATH}
                        className='fa fa-angle-left back'
                        aria-label={formatMessage({id: 'admin.orlu_plugins.detail.back', defaultMessage: 'Back to plugins'})}
                    />
                    <span>{manifest.name}</span>
                </div>
            </AdminHeader>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    {error && (
                        <div
                            role='alert'
                            className='has-error'
                        >{error}</div>
                    )}
                    {teamsFailed && <TeamsLoadError/>}

                    <section>
                        <p>
                            <FormattedMessage
                                id='admin.orlu_plugins.detail.status'
                                defaultMessage='Status: {status}'
                                values={{status: <strong>{formatMessage(statusMessages[status])}</strong>}}
                            />
                        </p>
                        {status === 'connect_failed' && (
                            <p>
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.connect_failed'
                                    defaultMessage='The plugin is installed, but orlu could not reach it. Reconnect once the plugin server is running.'
                                />
                            </p>
                        )}
                        {status === 'unresponsive' && (
                            <p>
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.unresponsive'
                                    defaultMessage='The plugin has not answered for 24 hours. Check the plugin server, or reconnect.'
                                />
                            </p>
                        )}
                        <p>
                            <FormattedMessage
                                id='admin.orlu_plugins.detail.counts'
                                defaultMessage='Delivered: {delivered}, failed: {failed} (last 24 hours)'
                                values={{delivered: plugin.delivered_24h ?? 0, failed: plugin.failed_24h ?? 0}}
                            />
                        </p>
                        <div className='btn-group'>
                            {status === 'disabled' && (
                                <button
                                    type='button'
                                    className='btn btn-primary'
                                    disabled={busy}
                                    onClick={() => changeStatus(Client4.enableOrluPlugin)}
                                >
                                    <FormattedMessage
                                        id='admin.orlu_plugins.detail.enable'
                                        defaultMessage='Enable'
                                    />
                                </button>
                            )}
                            {(status === 'connect_failed' || status === 'unresponsive') && (
                                <button
                                    type='button'
                                    className='btn btn-primary'
                                    disabled={busy}
                                    onClick={() => changeStatus(Client4.reconnectOrluPlugin)}
                                >
                                    <FormattedMessage
                                        id='admin.orlu_plugins.detail.reconnect'
                                        defaultMessage='Reconnect'
                                    />
                                </button>
                            )}
                            {(status === 'enabled' || status === 'unresponsive') && (
                                <button
                                    type='button'
                                    className='btn btn-tertiary'
                                    disabled={busy}
                                    onClick={() => changeStatus(Client4.disableOrluPlugin)}
                                >
                                    <FormattedMessage
                                        id='admin.orlu_plugins.detail.disable'
                                        defaultMessage='Disable'
                                    />
                                </button>
                            )}
                            <button
                                type='button'
                                className='btn btn-tertiary'
                                disabled={busy}
                                onClick={() => refresh(false)}
                            >
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.refresh'
                                    defaultMessage='Refresh manifest'
                                />
                            </button>
                            <button
                                type='button'
                                className='btn btn-danger'
                                disabled={busy}
                                onClick={() => setShowDelete(true)}
                            >
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.delete'
                                    defaultMessage='Delete'
                                />
                            </button>
                        </div>
                    </section>

                    {proposal && (
                        <div
                            role='alert'
                            className='alert alert-warning'
                        >
                            <p>
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.approval_needed'
                                    defaultMessage='The new manifest asks for more access. Nothing changes until you approve.'
                                />
                            </p>
                            <ul>
                                {addedPermissions.map((p) => (
                                    <li key={p}>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.detail.new_permission'
                                            defaultMessage='New permission: {permission}'
                                            values={{permission: permissionLabel(p)}}
                                        />
                                    </li>
                                ))}
                                {addedEvents.map((e) => (
                                    <li key={e}>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.detail.new_event'
                                            defaultMessage='New event: {event}'
                                            values={{event: <code>{e}</code>}}
                                        />
                                    </li>
                                ))}
                                {proposal.root_url !== manifest.root_url && (
                                    <li>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.detail.new_root_url'
                                            defaultMessage='New plugin server: {url} (was {oldUrl})'
                                            values={{url: <code>{proposal.root_url}</code>, oldUrl: <code>{manifest.root_url}</code>}}
                                        />
                                    </li>
                                )}
                            </ul>
                            <button
                                type='button'
                                className='btn btn-primary'
                                disabled={busy}
                                onClick={() => refresh(true)}
                            >
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.approve'
                                    defaultMessage='Approve and apply'
                                />
                            </button>
                            <button
                                type='button'
                                className='btn btn-tertiary'
                                onClick={() => setProposal(undefined)}
                            >
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.cancel_refresh'
                                    defaultMessage='Cancel'
                                />
                            </button>
                        </div>
                    )}

                    <OrluPluginInfo manifest={manifest}/>

                    <section>
                        <h4>
                            <FormattedMessage
                                id='admin.orlu_plugins.detail.teams'
                                defaultMessage='Teams'
                            />
                        </h4>
                        <TeamCheckboxes
                            teams={teams}
                            selected={teamIds}
                            onChange={setTeamIds}
                        />
                        <button
                            type='button'
                            className='btn btn-primary'
                            disabled={busy || teamIds.length === 0 || sameSet(teamIds, plugin.team_ids ?? [])}
                            onClick={saveTeams}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.detail.save_teams'
                                defaultMessage='Save teams'
                            />
                        </button>
                    </section>

                    {defs.length > 0 && (
                        <section>
                            <h4>
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.settings'
                                    defaultMessage='Settings'
                                />
                            </h4>
                            <h5>
                                <FormattedMessage
                                    id='admin.orlu_plugins.detail.server_defaults'
                                    defaultMessage='Server defaults'
                                />
                            </h5>
                            <div
                                role='group'
                                aria-label={formatMessage({id: 'admin.orlu_plugins.detail.server_defaults', defaultMessage: 'Server defaults'})}
                            >
                                <OrluPluginSettingsForm
                                    defs={defs}
                                    values={serverValues}
                                    onSave={async (patch) => {
                                        setServerValues(await Client4.updateOrluPluginSettings(pluginId, patch, undefined));
                                    }}
                                />
                            </div>
                            <h5>
                                <label htmlFor='OrluPluginSettingsTeam'>
                                    <FormattedMessage
                                        id='admin.orlu_plugins.detail.team_settings'
                                        defaultMessage='Team settings'
                                    />
                                </label>
                            </h5>
                            <select
                                id='OrluPluginSettingsTeam'
                                className='form-control'
                                value={settingsTeam}
                                onChange={(e) => chooseSettingsTeam(e.target.value)}
                            >
                                <option value=''/>
                                {botTeams.map((t) => (
                                    <option
                                        key={t.id}
                                        value={t.id}
                                    >{t.display_name}</option>
                                ))}
                            </select>
                            {settingsTeam && teamValues && (
                                <div
                                    role='group'
                                    aria-label={formatMessage({id: 'admin.orlu_plugins.detail.team_settings', defaultMessage: 'Team settings'})}
                                >
                                    <OrluPluginSettingsForm
                                        key={settingsTeam}
                                        defs={defs}
                                        values={teamValues}
                                        inheritedHint={true}
                                        onSave={async (patch) => {
                                            const saved = await Client4.updateOrluPluginSettings(pluginId, patch, settingsTeam);
                                            if (latestTeam.current === settingsTeam) {
                                                setTeamValues(saved);
                                            }
                                        }}
                                    />
                                </div>
                            )}
                        </section>
                    )}
                </div>
            </div>
            <ConfirmModal
                show={showDelete}
                title={formatMessage({id: 'admin.orlu_plugins.detail.delete_title', defaultMessage: 'Delete {name}?'}, {name: manifest.name})}
                message={formatMessage({id: 'admin.orlu_plugins.detail.delete_message', defaultMessage: 'The plugin bot is deactivated and the plugin is removed. Messages the bot already sent stay. This cannot be undone.'})}
                confirmButtonText={formatMessage({id: 'admin.orlu_plugins.detail.delete_confirm', defaultMessage: 'Delete plugin'})}
                confirmButtonVariant='destructive'
                onConfirm={() => {
                    setShowDelete(false);
                    remove();
                }}
                onCancel={() => setShowDelete(false)}
            />
        </div>
    );
}
