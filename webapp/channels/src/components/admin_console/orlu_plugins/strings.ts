// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';

import type {OrluPluginStatus} from '@orlu/types/orlu_plugins';

export const statusMessages = defineMessages<OrluPluginStatus>({
    enabled: {id: 'admin.orlu_plugins.status.enabled', defaultMessage: 'Enabled'},
    disabled: {id: 'admin.orlu_plugins.status.disabled', defaultMessage: 'Disabled'},
    connect_failed: {id: 'admin.orlu_plugins.status.connect_failed', defaultMessage: 'Installed, not connected'},
    unresponsive: {id: 'admin.orlu_plugins.status.unresponsive', defaultMessage: 'Not responding'},
});

export const permissionMessages = defineMessages({
    post_messages: {id: 'admin.orlu_plugins.permission.post_messages', defaultMessage: 'Post messages'},
    read_channel_events: {id: 'admin.orlu_plugins.permission.read_channel_events', defaultMessage: 'Read channel events (messages, reactions)'},
    read_membership_events: {id: 'admin.orlu_plugins.permission.read_membership_events', defaultMessage: 'Read membership events (joins, leaves)'},
});

export const PLUGIN_PATH = '/admin_console/integrations/orlu_plugins';
