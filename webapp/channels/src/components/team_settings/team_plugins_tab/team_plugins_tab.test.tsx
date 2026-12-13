// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {OrluTeamPlugin} from '@orlu/types/orlu_plugins';

import {Client4} from '@orlu/redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import TeamPluginsTab from './team_plugins_tab';

const github: OrluTeamPlugin = {
    id: 'plugin1',
    name: 'GitHub',
    icon_url: '',
    status: 'enabled',
    settings: [{key: 'org', type: 'text', label: 'Organization'}],
};
const jira: OrluTeamPlugin = {
    id: 'plugin2',
    name: 'Jira',
    icon_url: '',
    status: 'disabled',
    settings: [{key: 'project', type: 'text', label: 'Project'}],
};

function mockServer(plugins: OrluTeamPlugin[], values = {}) {
    jest.spyOn(Client4, 'getTeamOrluPlugins').mockResolvedValue(plugins);
    jest.spyOn(Client4, 'getOrluPluginSettings').mockResolvedValue(values);
}

describe('TeamPluginsTab', () => {
    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('lists the plugins of the team and loads the team layer of the chosen one', async () => {
        mockServer([github, jira], {org: 'orlu'});
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        const select = await screen.findByLabelText('Plugin');
        expect(Client4.getTeamOrluPlugins).toHaveBeenCalledWith('team1');
        expect(screen.getByRole('option', {name: 'GitHub'})).toBeInTheDocument();
        expect(screen.getByRole('option', {name: 'Jira (Disabled)'})).toBeInTheDocument();
        expect(screen.queryByLabelText('Organization')).not.toBeInTheDocument();

        await userEvent.selectOptions(select, 'plugin1');
        expect(await screen.findByDisplayValue('orlu')).toBeInTheDocument();
        expect(Client4.getOrluPluginSettings).toHaveBeenCalledWith('plugin1', 'team1');
    });

    test('saves only the changed keys to the team layer', async () => {
        mockServer([github]);
        const update = jest.spyOn(Client4, 'updateOrluPluginSettings').mockResolvedValue({org: 'acme'});
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        await userEvent.selectOptions(await screen.findByLabelText('Plugin'), 'plugin1');
        await userEvent.type(await screen.findByLabelText('Organization'), 'acme');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(update).toHaveBeenCalledWith('plugin1', {org: 'acme'}, 'team1'));
    });

    test('an unset team value reads as the server default, and clearing a value sends null', async () => {
        mockServer([github], {org: 'orlu'});
        const update = jest.spyOn(Client4, 'updateOrluPluginSettings').mockResolvedValue({});
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        await userEvent.selectOptions(await screen.findByLabelText('Plugin'), 'plugin1');
        await userEvent.clear(await screen.findByLabelText('Organization'));
        expect(screen.getByText('Using the server default')).toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(update).toHaveBeenCalledWith('plugin1', {org: null}, 'team1'));
    });

    test('a plugin that is not enabled shows its status but can still be edited', async () => {
        mockServer([jira]);
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        await userEvent.selectOptions(await screen.findByLabelText('Plugin'), 'plugin2');
        expect(await screen.findByLabelText('Project')).toBeEnabled();
        expect(screen.getByText('Status: Disabled')).toBeInTheDocument();
    });

    test('shows an empty state when the team has no plugins', async () => {
        mockServer([]);
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        expect(await screen.findByText('No plugins have been added to this team.')).toBeInTheDocument();
        expect(screen.queryByLabelText('Plugin')).not.toBeInTheDocument();
    });

    test('shows the server error when the list cannot be loaded', async () => {
        jest.spyOn(Client4, 'getTeamOrluPlugins').mockRejectedValue(new Error('boom'));
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        expect(await screen.findByRole('alert')).toHaveTextContent('boom');
    });

    test('shows the server error when the settings cannot be loaded', async () => {
        jest.spyOn(Client4, 'getTeamOrluPlugins').mockResolvedValue([github]);
        jest.spyOn(Client4, 'getOrluPluginSettings').mockRejectedValue(new Error('no access'));
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        await userEvent.selectOptions(await screen.findByLabelText('Plugin'), 'plugin1');
        expect(await screen.findByRole('alert')).toHaveTextContent('no access');
        expect(screen.queryByLabelText('Organization')).not.toBeInTheDocument();
    });

    test('shows the server error when saving fails', async () => {
        mockServer([github]);
        jest.spyOn(Client4, 'updateOrluPluginSettings').mockRejectedValue(new Error('save denied'));
        renderWithContext(<TeamPluginsTab teamId='team1'/>);

        await userEvent.selectOptions(await screen.findByLabelText('Plugin'), 'plugin1');
        await userEvent.type(await screen.findByLabelText('Organization'), 'acme');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(await screen.findByRole('alert')).toHaveTextContent('save denied');
    });
});
