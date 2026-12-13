// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {OrluPluginSettingsView} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import OrluPluginDetail from './orlu_plugin_detail';
import {makePlugin, manifest} from './test_helpers';

const match = {params: {plugin_id: 'plugin1'}};

function mockServer(plugin = makePlugin()) {
    jest.spyOn(Client4, 'getOrluPlugin').mockResolvedValue(plugin);
    jest.spyOn(Client4, 'getTeams').mockResolvedValue([
        {id: 'team1', display_name: 'Platform'},
        {id: 'team2', display_name: 'Design'},
    ] as never);
    jest.spyOn(Client4, 'getOrluPluginSettings').mockResolvedValue({});
}

describe('OrluPluginDetail', () => {
    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('shows the plugin info, status and 24h counts', async () => {
        mockServer(makePlugin({delivered_24h: 7, failed_24h: 2}));
        renderWithContext(<OrluPluginDetail match={match}/>);

        expect(await screen.findByText('Links GitHub to channels')).toBeInTheDocument();
        expect(screen.getByText('Enabled')).toBeInTheDocument();
        expect(screen.getByText('Delivered: 7, failed: 2 (last 24 hours)')).toBeInTheDocument();
        expect(screen.getByText('/github')).toBeInTheDocument();
    });

    test.each([
        ['enabled', ['Disable'], ['Enable', 'Reconnect']],
        ['disabled', ['Enable'], ['Disable', 'Reconnect']],
        ['connect_failed', ['Reconnect'], ['Enable', 'Disable']],
        ['unresponsive', ['Reconnect', 'Disable'], ['Enable']],
    ] as const)('status %s offers the right actions', async (status, shown, hidden) => {
        mockServer(makePlugin({status}));
        renderWithContext(<OrluPluginDetail match={match}/>);

        await screen.findByText('Links GitHub to channels');
        for (const name of shown) {
            expect(screen.getByRole('button', {name})).toBeInTheDocument();
        }
        for (const name of hidden) {
            expect(screen.queryByRole('button', {name})).not.toBeInTheDocument();
        }
        expect(screen.getByRole('button', {name: 'Refresh manifest'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Delete'})).toBeInTheDocument();
    });

    test('connect_failed explains the plugin is installed but not connected', async () => {
        mockServer(makePlugin({status: 'connect_failed'}));
        renderWithContext(<OrluPluginDetail match={match}/>);

        expect(await screen.findByText(/Reconnect once the plugin server is running/)).toBeInTheDocument();
    });

    test('reconnect calls the API and shows the new status', async () => {
        mockServer(makePlugin({status: 'connect_failed'}));
        jest.spyOn(Client4, 'reconnectOrluPlugin').mockResolvedValue(makePlugin({status: 'enabled'}));
        renderWithContext(<OrluPluginDetail match={match}/>);

        await userEvent.click(await screen.findByRole('button', {name: 'Reconnect'}));

        await waitFor(() => expect(Client4.reconnectOrluPlugin).toHaveBeenCalledWith('plugin1'));
        expect(await screen.findByText('Enabled')).toBeInTheDocument();
    });

    test('a refresh that needs approval shows what grew and applies it only after approval', async () => {
        mockServer();
        const refresh = jest.spyOn(Client4, 'refreshOrluPlugin').
            mockResolvedValueOnce({
                needs_approval: true,
                manifest: {
                    ...manifest,
                    root_url: 'https://new.example.com',
                    permissions: ['post_messages', 'read_channel_events', 'read_membership_events'],
                    events: ['post_created', 'user_joined_channel'],
                },
                plugin: null,
            }).
            mockResolvedValueOnce({needs_approval: false, manifest, plugin: makePlugin()});
        renderWithContext(<OrluPluginDetail match={match}/>);

        await userEvent.click(await screen.findByRole('button', {name: 'Refresh manifest'}));

        expect(refresh).toHaveBeenCalledWith('plugin1', false);
        const alert = await screen.findByRole('alert');
        expect(alert).toHaveTextContent('Read membership events (joins, leaves)');
        expect(alert).toHaveTextContent('user_joined_channel');
        expect(alert).toHaveTextContent('https://new.example.com');

        await userEvent.click(screen.getByRole('button', {name: 'Approve and apply'}));

        await waitFor(() => expect(refresh).toHaveBeenLastCalledWith('plugin1', true));
        await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    });

    test('delete asks for confirmation first', async () => {
        mockServer();
        const del = jest.spyOn(Client4, 'deleteOrluPlugin').mockResolvedValue({status: 'OK'});
        renderWithContext(<OrluPluginDetail match={match}/>);

        await userEvent.click(await screen.findByRole('button', {name: 'Delete'}));
        expect(del).not.toHaveBeenCalled();

        await userEvent.click(await screen.findByRole('button', {name: 'Delete plugin'}));
        await waitFor(() => expect(del).toHaveBeenCalledWith('plugin1'));
    });

    test('saving teams needs at least one team', async () => {
        mockServer();
        const setTeams = jest.spyOn(Client4, 'setOrluPluginTeams').mockResolvedValue({status: 'OK'});
        renderWithContext(<OrluPluginDetail match={match}/>);

        const platform = await screen.findByLabelText('Platform');
        expect(platform).toBeChecked();
        await userEvent.click(platform);
        expect(screen.getByRole('button', {name: 'Save teams'})).toBeDisabled();

        await userEvent.click(screen.getByLabelText('Design'));
        await userEvent.click(screen.getByRole('button', {name: 'Save teams'}));
        await waitFor(() => expect(setTeams).toHaveBeenCalledWith('plugin1', ['team2']));
    });

    test('edits the server default settings and a team layer with the inherited hint', async () => {
        const withSettings = makePlugin({
            manifest: {...manifest, settings: [{key: 'channel', type: 'text', label: 'Default channel'}]},
        });
        mockServer(withSettings);
        jest.spyOn(Client4, 'getOrluPluginSettings').mockImplementation((_id, teamId) => Promise.resolve<OrluPluginSettingsView>(teamId ? {} : {channel: 'ops'}));
        const update = jest.spyOn(Client4, 'updateOrluPluginSettings').mockResolvedValue({channel: 'dev'});
        renderWithContext(<OrluPluginDetail match={match}/>);

        const serverField = await screen.findByLabelText('Default channel');
        expect(serverField).toHaveValue('ops');
        await userEvent.clear(serverField);
        await userEvent.type(serverField, 'dev');
        await userEvent.click(within(screen.getByRole('group', {name: 'Server defaults'})).getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(update).toHaveBeenCalledWith('plugin1', {channel: 'dev'}, undefined));

        await userEvent.selectOptions(screen.getByLabelText('Team settings'), 'team1');
        await waitFor(() => expect(Client4.getOrluPluginSettings).toHaveBeenCalledWith('plugin1', 'team1'));
        expect(await screen.findByText('Using the server default')).toBeInTheDocument();
    });

    test('a manifest with empty permissions, commands and events renders', async () => {
        mockServer(makePlugin({manifest: {...manifest, permissions: [], slash_commands: [], events: []}}));
        renderWithContext(<OrluPluginDetail match={match}/>);

        expect(await screen.findByText('Links GitHub to channels')).toBeInTheDocument();
        expect(screen.getAllByText('None')).toHaveLength(3);
    });

    test('tells the admin when the teams could not be loaded', async () => {
        mockServer();
        jest.spyOn(Client4, 'getTeams').mockRejectedValue(new Error('down'));
        renderWithContext(<OrluPluginDetail match={match}/>);

        expect(await screen.findByText('Could not load the teams.')).toBeInTheDocument();
    });

    test('a team whose settings fail to load shows the error and no form, then recovers on the next pick', async () => {
        mockServer(makePlugin({
            team_ids: ['team1', 'team2'],
            manifest: {...manifest, settings: [{key: 'channel', type: 'text', label: 'Default channel'}]},
        }));
        jest.spyOn(Client4, 'getOrluPluginSettings').mockImplementation((_id, teamId) => {
            if (teamId === 'team2') {
                return Promise.reject(new Error('settings unavailable'));
            }
            return Promise.resolve<OrluPluginSettingsView>(teamId ? {channel: 'team-one'} : {});
        });
        renderWithContext(<OrluPluginDetail match={match}/>);

        const picker = await screen.findByLabelText('Team settings');
        await userEvent.selectOptions(picker, 'team1');
        const teamForm = await screen.findByRole('group', {name: 'Team settings'});
        expect(within(teamForm).getByLabelText('Default channel')).toHaveValue('team-one');

        await userEvent.selectOptions(picker, 'team2');
        expect(await screen.findByRole('alert')).toHaveTextContent('settings unavailable');
        expect(screen.queryByRole('group', {name: 'Team settings'})).not.toBeInTheDocument();
        expect(screen.queryByDisplayValue('team-one')).not.toBeInTheDocument();
    });

    test('a team save that resolves after another team was picked does not overwrite that team', async () => {
        mockServer(makePlugin({
            team_ids: ['team1', 'team2'],
            manifest: {...manifest, settings: [{key: 'channel', type: 'text', label: 'Default channel'}]},
        }));
        jest.spyOn(Client4, 'getOrluPluginSettings').mockImplementation((_id, teamId) => Promise.resolve<OrluPluginSettingsView>(teamId === 'team2' ? {channel: 'two'} : {}));
        let finish!: (v: OrluPluginSettingsView) => void;
        jest.spyOn(Client4, 'updateOrluPluginSettings').mockReturnValue(new Promise((r) => {
            finish = r;
        }));
        renderWithContext(<OrluPluginDetail match={match}/>);

        const picker = await screen.findByLabelText('Team settings');
        await userEvent.selectOptions(picker, 'team1');
        const teamForm = await screen.findByRole('group', {name: 'Team settings'});
        await userEvent.type(within(teamForm).getByLabelText('Default channel'), 'one');
        await userEvent.click(within(teamForm).getByRole('button', {name: 'Save'}));
        await userEvent.selectOptions(picker, 'team2');
        expect(await screen.findByDisplayValue('two')).toBeInTheDocument();
        await act(async () => {
            finish({channel: 'one'});
        });

        expect(screen.getByDisplayValue('two')).toBeInTheDocument();
    });
});
