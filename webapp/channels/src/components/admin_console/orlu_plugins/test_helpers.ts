// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {OrluPlugin, OrluPluginManifest} from '@orlu/types/orlu_plugins';

export const manifest: OrluPluginManifest = {
    id: 'com.example.github',
    name: 'GitHub',
    version: '1.2.0',
    description: 'Links GitHub to channels',
    homepage_url: 'https://example.com/github',
    root_url: 'https://plugin.example.com',
    permissions: ['post_messages', 'read_channel_events'],
    slash_commands: [{trigger: 'github', description: 'Run GitHub commands', hint: '[subcommand]', autocomplete: true}],
    events: ['post_created'],
    settings: [],
};

export function makePlugin(overrides: Partial<OrluPlugin> = {}): OrluPlugin {
    return {
        id: 'plugin1',
        manifest_id: manifest.id,
        manifest_url: 'https://plugin.example.com/manifest.json',
        manifest,
        status: 'enabled',
        bot_user_id: 'bot1',
        creator_id: 'admin1',
        create_at: 1,
        update_at: 1,
        failing_since: 0,
        team_ids: ['team1'],
        delivered_24h: 0,
        failed_24h: 0,
        ...overrides,
    };
}
