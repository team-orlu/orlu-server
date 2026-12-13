// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import type {OrluPlugin} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import AdminHeader from 'components/widgets/admin_console/admin_header';

import OrluPluginInstallModal from './orlu_plugin_install_modal';
import {PLUGIN_PATH, statusMessages} from './strings';

export default function OrluPluginList() {
    const {formatMessage} = useIntl();
    const [plugins, setPlugins] = useState<OrluPlugin[]>();
    const [error, setError] = useState('');
    const [showInstall, setShowInstall] = useState(false);
    const [notConnected, setNotConnected] = useState<OrluPlugin>();

    const load = useCallback(async () => {
        try {
            setPlugins(await Client4.getOrluPlugins());
            setError('');
        } catch (e) {
            setError((e as {message?: string})?.message || formatMessage({id: 'admin.orlu_plugins.list.error', defaultMessage: 'Could not load the plugins.'}));
        }
    }, [formatMessage]);

    useEffect(() => {
        load();
    }, [load]);

    // An install whose callback failed still comes back installed, with status connect_failed.
    const onInstalled = (plugin: OrluPlugin) => {
        setNotConnected(plugin.status === 'connect_failed' ? plugin : undefined);
        load();
    };

    return (
        <div className='wrapper--fixed'>
            <AdminHeader>
                <FormattedMessage
                    id='admin.orlu_plugins.list.title'
                    defaultMessage='Plugins'
                />
            </AdminHeader>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    <p>
                        <button
                            type='button'
                            className='btn btn-primary'
                            onClick={() => setShowInstall(true)}
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.list.install'
                                defaultMessage='Install plugin'
                            />
                        </button>
                    </p>
                    {notConnected && (
                        <div
                            role='status'
                            className='alert alert-warning'
                        >
                            <FormattedMessage
                                id='admin.orlu_plugins.list.not_connected'
                                defaultMessage='{name} is installed but not connected. Start the plugin server, then open the plugin and choose Reconnect.'
                                values={{name: notConnected.manifest.name}}
                            />
                        </div>
                    )}
                    {error && (
                        <div
                            role='alert'
                            className='has-error'
                        >{error}</div>
                    )}
                    {plugins?.length === 0 && (
                        <p>
                            <FormattedMessage
                                id='admin.orlu_plugins.list.empty'
                                defaultMessage='No plugins are installed.'
                            />
                        </p>
                    )}
                    {plugins && plugins.length > 0 && (
                        <table className='table'>
                            <thead>
                                <tr>
                                    <th>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.list.name'
                                            defaultMessage='Plugin'
                                        />
                                    </th>
                                    <th>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.list.version'
                                            defaultMessage='Version'
                                        />
                                    </th>
                                    <th>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.list.status'
                                            defaultMessage='Status'
                                        />
                                    </th>
                                    <th>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.list.delivered'
                                            defaultMessage='Delivered (24 hours)'
                                        />
                                    </th>
                                    <th>
                                        <FormattedMessage
                                            id='admin.orlu_plugins.list.failed'
                                            defaultMessage='Failed (24 hours)'
                                        />
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {plugins.map((p) => (
                                    <tr key={p.id}>
                                        <td>
                                            {p.manifest.icon_url && (
                                                <img
                                                    src={p.manifest.icon_url}
                                                    alt=''
                                                    width={20}
                                                    height={20}
                                                    className='me-2'
                                                />
                                            )}
                                            <Link to={`${PLUGIN_PATH}/${p.id}`}>{p.manifest.name}</Link>
                                        </td>
                                        <td>{p.manifest.version}</td>
                                        <td>{formatMessage(statusMessages[p.status])}</td>
                                        <td>{p.delivered_24h ?? 0}</td>
                                        <td>{p.failed_24h ?? 0}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    )}
                </div>
            </div>
            {showInstall && (
                <OrluPluginInstallModal
                    onInstalled={onInstalled}
                    onInstallFailed={load}
                    onExited={() => setShowInstall(false)}
                />
            )}
        </div>
    );
}
