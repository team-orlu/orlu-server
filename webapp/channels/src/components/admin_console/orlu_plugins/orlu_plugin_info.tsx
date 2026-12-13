// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import type {OrluPluginManifest} from '@orlu/types/orlu_plugins';

import ExternalLink from 'components/external_link';

import {permissionMessages} from './strings';

const slashCommand = (trigger: string) => `/${trigger}`;

// Name, description, permissions, slash commands and events of a manifest (install preview and detail screen).
export default function OrluPluginInfo({manifest}: {manifest: OrluPluginManifest}) {
    const {formatMessage} = useIntl();
    return (
        <div className='OrluPluginInfo'>
            <h4>
                {manifest.icon_url && (
                    <img
                        src={manifest.icon_url}
                        alt=''
                        width={24}
                        height={24}
                    />
                )}
                <span>{manifest.name}</span>
                <small className='ms-2'>{manifest.version}</small>
            </h4>
            <p>{manifest.description}</p>
            {manifest.homepage_url && (
                <p>
                    <ExternalLink href={manifest.homepage_url}>{manifest.homepage_url}</ExternalLink>
                </p>
            )}
            <p>
                <FormattedMessage
                    id='admin.orlu_plugins.info.root_url'
                    defaultMessage='Plugin server: {url}'
                    values={{url: <code>{manifest.root_url}</code>}}
                />
            </p>
            <strong>
                <FormattedMessage
                    id='admin.orlu_plugins.info.permissions'
                    defaultMessage='Permissions'
                />
            </strong>
            <ul>
                {manifest.permissions.length === 0 && (
                    <li>
                        <FormattedMessage
                            id='admin.orlu_plugins.info.none'
                            defaultMessage='None'
                        />
                    </li>
                )}
                {manifest.permissions.map((p) => (
                    <li key={p}>{p in permissionMessages ? formatMessage(permissionMessages[p as keyof typeof permissionMessages]) : p}</li>
                ))}
            </ul>
            <strong>
                <FormattedMessage
                    id='admin.orlu_plugins.info.commands'
                    defaultMessage='Slash commands'
                />
            </strong>
            <ul>
                {manifest.slash_commands.length === 0 && (
                    <li>
                        <FormattedMessage
                            id='admin.orlu_plugins.info.none'
                            defaultMessage='None'
                        />
                    </li>
                )}
                {manifest.slash_commands.map((c) => (
                    <li key={c.trigger}>
                        <code>{slashCommand(c.trigger)}</code>
                        <span className='ms-2'>{c.description}</span>
                    </li>
                ))}
            </ul>
            <strong>
                <FormattedMessage
                    id='admin.orlu_plugins.info.events'
                    defaultMessage='Events'
                />
            </strong>
            <ul>
                {manifest.events.length === 0 && (
                    <li>
                        <FormattedMessage
                            id='admin.orlu_plugins.info.none'
                            defaultMessage='None'
                        />
                    </li>
                )}
                {manifest.events.map((e) => (
                    <li key={e}><code>{e}</code></li>
                ))}
            </ul>
        </div>
    );
}
