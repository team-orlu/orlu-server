// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type OrluPluginStatus = 'enabled' | 'disabled' | 'connect_failed' | 'unresponsive';

export type OrluPluginCommand = {
    trigger: string;
    description: string;
    hint: string;
    autocomplete: boolean;
};

export type OrluPluginSettingOption = {
    value: string;
    label: string;
};

export type OrluPluginSettingDef = {
    key: string;
    type: 'text' | 'bool' | 'select' | 'secret';
    label: string;
    help_text?: string;
    default?: string | boolean;
    options?: OrluPluginSettingOption[];
};

export type OrluPluginManifest = {
    id: string;
    name: string;
    version: string;
    description: string;
    icon_url?: string;
    homepage_url?: string;
    root_url: string;
    permissions: string[];
    slash_commands: OrluPluginCommand[];
    events: string[];
    settings?: OrluPluginSettingDef[];
};

export type OrluPlugin = {
    id: string;
    manifest_id: string;
    manifest_url: string;
    manifest: OrluPluginManifest;
    status: OrluPluginStatus;
    bot_user_id: string;
    creator_id: string;
    create_at: number;
    update_at: number;
    failing_since: number;

    // Only the list and detail responses carry these.
    team_ids?: string[];
    delivered_24h?: number;
    failed_24h?: number;
};

// One layer of stored settings. A bool arrives as "true"/"false", a secret as {configured: true} (never the value).
export type OrluPluginSettingsView = Record<string, string | boolean | {configured: boolean}>;

// needs_approval: nothing was changed; call refresh again with approve to apply `manifest`.
export type OrluPluginRefreshResponse = {
    needs_approval: boolean;
    manifest: OrluPluginManifest;
    plugin: OrluPlugin | null;
};

// An entry of the team plugin list (the team settings "plugins" tab).
export type OrluTeamPlugin = {
    id: string;
    name: string;
    icon_url: string;
    status: OrluPluginStatus;
    settings: OrluPluginSettingDef[];
};
