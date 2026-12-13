// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Client4} from '@orlu/redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import OrluPluginInstallModal from './orlu_plugin_install_modal';
import {manifest, makePlugin} from './test_helpers';

describe('OrluPluginInstallModal', () => {
    const url = 'https://plugin.example.com/manifest.json';

    beforeEach(() => {
        jest.spyOn(Client4, 'previewOrluPlugin').mockResolvedValue(manifest);
        jest.spyOn(Client4, 'getTeams').mockResolvedValue([
            {id: 'team1', display_name: 'Platform'},
            {id: 'team2', display_name: 'Design'},
        ] as never);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('previews the manifest, requires a team, then installs with the chosen teams', async () => {
        const install = jest.spyOn(Client4, 'installOrluPlugin').mockResolvedValue(makePlugin());
        const onInstalled = jest.fn();
        renderWithContext(
            <OrluPluginInstallModal
                onInstalled={onInstalled}
                onInstallFailed={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        await userEvent.type(screen.getByLabelText('Manifest URL'), url);
        await userEvent.click(screen.getByRole('button', {name: 'Preview'}));

        expect(await screen.findByText('GitHub')).toBeInTheDocument();
        expect(screen.getByText('Post messages')).toBeInTheDocument();
        expect(screen.getByText('/github')).toBeInTheDocument();
        expect(screen.getByText('post_created')).toBeInTheDocument();
        expect(Client4.previewOrluPlugin).toHaveBeenCalledWith(url);

        const installButton = screen.getByRole('button', {name: 'Install'});
        expect(installButton).toBeDisabled();

        await userEvent.click(await screen.findByLabelText('Platform'));
        expect(installButton).toBeEnabled();
        await userEvent.click(installButton);

        await waitFor(() => expect(install).toHaveBeenCalledWith(url, ['team1']));
        await waitFor(() => expect(onInstalled).toHaveBeenCalledWith(expect.objectContaining({id: 'plugin1'})));
    });

    test('shows the server error when the preview fails', async () => {
        jest.spyOn(Client4, 'previewOrluPlugin').mockRejectedValue({message: 'manifest could not be fetched'});
        renderWithContext(
            <OrluPluginInstallModal
                onInstalled={jest.fn()}
                onInstallFailed={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        await userEvent.type(screen.getByLabelText('Manifest URL'), url);
        await userEvent.click(screen.getByRole('button', {name: 'Preview'}));

        expect(await screen.findByRole('alert')).toHaveTextContent('manifest could not be fetched');
        expect(screen.getByRole('button', {name: 'Install'})).toBeDisabled();
    });

    test('a manifest without permissions, commands or events previews without crashing', async () => {
        jest.spyOn(Client4, 'previewOrluPlugin').mockResolvedValue({...manifest, permissions: [], slash_commands: [], events: []});
        renderWithContext(
            <OrluPluginInstallModal
                onInstalled={jest.fn()}
                onInstallFailed={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        await userEvent.type(screen.getByLabelText('Manifest URL'), url);
        await userEvent.click(screen.getByRole('button', {name: 'Preview'}));

        expect(await screen.findByText('GitHub')).toBeInTheDocument();
        expect(screen.getAllByText('None')).toHaveLength(3);
    });

    test('tells the admin when the teams could not be loaded', async () => {
        jest.spyOn(Client4, 'getTeams').mockRejectedValue(new Error('down'));
        renderWithContext(
            <OrluPluginInstallModal
                onInstalled={jest.fn()}
                onInstallFailed={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        expect(await screen.findByRole('alert')).toHaveTextContent('Could not load the teams.');
    });
});
