// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Client4} from '@orlu/redux/client';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import OrluPluginList from './orlu_plugin_list';
import {makePlugin, manifest} from './test_helpers';

describe('OrluPluginList', () => {
    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('shows each of the four statuses with its own label and the 24h counts', async () => {
        const named = (name: string) => ({...manifest, name});
        jest.spyOn(Client4, 'getOrluPlugins').mockResolvedValue([
            makePlugin({id: 'p1', status: 'enabled', manifest: named('Alpha'), delivered_24h: 12, failed_24h: 3}),
            makePlugin({id: 'p2', status: 'disabled', manifest: named('Beta')}),
            makePlugin({id: 'p3', status: 'connect_failed', manifest: named('Gamma')}),
            makePlugin({id: 'p4', status: 'unresponsive', manifest: named('Delta')}),
        ]);

        renderWithContext(<OrluPluginList/>);

        const row = async (name: string) => (await screen.findByText(name)).closest('tr') as HTMLElement;
        expect(within(await row('Alpha')).getByText('Enabled')).toBeInTheDocument();
        expect(within(await row('Alpha')).getByText('12')).toBeInTheDocument();
        expect(within(await row('Alpha')).getByText('3')).toBeInTheDocument();
        expect(within(await row('Beta')).getByText('Disabled')).toBeInTheDocument();
        expect(within(await row('Gamma')).getByText('Installed, not connected')).toBeInTheDocument();
        expect(within(await row('Delta')).getByText('Not responding')).toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Alpha'})).toHaveAttribute('href', '/admin_console/integrations/orlu_plugins/p1');
    });

    test('shows an empty state', async () => {
        jest.spyOn(Client4, 'getOrluPlugins').mockResolvedValue([]);
        renderWithContext(<OrluPluginList/>);
        expect(await screen.findByText('No plugins are installed.')).toBeInTheDocument();
    });

    test('an install whose callback failed counts as installed and shows the not-connected state', async () => {
        const list = jest.spyOn(Client4, 'getOrluPlugins').mockResolvedValue([]);
        jest.spyOn(Client4, 'previewOrluPlugin').mockResolvedValue(manifest);
        jest.spyOn(Client4, 'getTeams').mockResolvedValue([{id: 'team1', display_name: 'Platform'}] as never);
        jest.spyOn(Client4, 'installOrluPlugin').mockResolvedValue(makePlugin({status: 'connect_failed'}));
        renderWithContext(<OrluPluginList/>);
        await screen.findByText('No plugins are installed.');

        await userEvent.click(screen.getByRole('button', {name: 'Install plugin'}));
        await userEvent.type(await screen.findByLabelText('Manifest URL'), 'https://plugin.example.com/manifest.json');
        await userEvent.click(screen.getByRole('button', {name: 'Preview'}));
        await userEvent.click(await screen.findByLabelText('Platform'));
        await userEvent.click(screen.getByRole('button', {name: 'Install'}));

        expect(await screen.findByRole('status')).toHaveTextContent('GitHub is installed but not connected');
        await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
    });

    test('a failed install still reloads the list, since the record may have been saved', async () => {
        const list = jest.spyOn(Client4, 'getOrluPlugins').mockResolvedValue([]);
        jest.spyOn(Client4, 'previewOrluPlugin').mockResolvedValue(manifest);
        jest.spyOn(Client4, 'getTeams').mockResolvedValue([{id: 'team1', display_name: 'Platform'}] as never);
        jest.spyOn(Client4, 'installOrluPlugin').mockRejectedValue({message: 'Plugin request timed out.'});
        renderWithContext(<OrluPluginList/>);
        await screen.findByText('No plugins are installed.');

        await userEvent.click(screen.getByRole('button', {name: 'Install plugin'}));
        await userEvent.type(await screen.findByLabelText('Manifest URL'), 'https://plugin.example.com/manifest.json');
        await userEvent.click(screen.getByRole('button', {name: 'Preview'}));
        await userEvent.click(await screen.findByLabelText('Platform'));
        list.mockResolvedValue([makePlugin({status: 'connect_failed'})]);
        await userEvent.click(screen.getByRole('button', {name: 'Install'}));

        expect(await screen.findByText('Plugin request timed out.')).toBeInTheDocument();
        await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
        expect(await screen.findByRole('link', {name: 'GitHub', hidden: true})).toBeInTheDocument(); // behind the still-open modal
    });
});
