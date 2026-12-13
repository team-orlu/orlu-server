// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {OrluPluginSettingDef} from '@orlu/types/orlu_plugins';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import OrluPluginSettingsForm from './orlu_plugin_settings_form';

const defs: OrluPluginSettingDef[] = [
    {key: 'channel', type: 'text', label: 'Default channel'},
    {key: 'notify', type: 'bool', label: 'Notify on merge'},
    {key: 'mode', type: 'select', label: 'Mode', options: [{value: 'a', label: 'Mode A'}, {value: 'b', label: 'Mode B'}]},
    {key: 'token', type: 'secret', label: 'API token'},
];

function setup(values = {}, extra: {inheritedHint?: boolean} = {}) {
    const onSave = jest.fn().mockResolvedValue(undefined);
    renderWithContext(
        <OrluPluginSettingsForm
            defs={defs}
            values={values}
            onSave={onSave}
            {...extra}
        />,
    );
    return onSave;
}

describe('OrluPluginSettingsForm', () => {
    test('renders each type with its own input', () => {
        setup();
        expect(screen.getByLabelText('Default channel')).toHaveAttribute('type', 'text');
        expect(screen.getByLabelText('Notify on merge')).toHaveAttribute('type', 'checkbox');
        expect(screen.getByLabelText('Mode').tagName).toBe('SELECT');
        expect(screen.getByRole('option', {name: 'Mode B'})).toBeInTheDocument();
        expect(screen.getByLabelText('API token')).toHaveAttribute('type', 'password');
    });

    test('a configured secret shows "Configured" and Change, and stays out of the patch unless changed', async () => {
        const onSave = setup({channel: 'dev', token: {configured: true}});

        expect(screen.getByText('Configured')).toBeInTheDocument();
        expect(screen.queryByLabelText('API token')).not.toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();

        await userEvent.type(screen.getByLabelText('Default channel'), 'x');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(onSave).toHaveBeenCalledWith({channel: 'devx'}));
    });

    test('Change on a configured secret opens a password input and sends the new value', async () => {
        const onSave = setup({token: {configured: true}});

        await userEvent.click(screen.getByRole('button', {name: 'Change'}));
        await userEvent.type(screen.getByLabelText('API token'), 's3cret');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(onSave).toHaveBeenCalledWith({token: 's3cret'}));
    });

    test('clearing a text field sends null; bool and select send their value', async () => {
        const onSave = setup({channel: 'dev', notify: 'false', mode: 'a'});

        await userEvent.clear(screen.getByLabelText('Default channel'));
        await userEvent.click(screen.getByLabelText('Notify on merge'));
        await userEvent.selectOptions(screen.getByLabelText('Mode'), 'b');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(onSave).toHaveBeenCalledWith({channel: null, notify: 'true', mode: 'b'}));
    });

    test('a bool stored as "true" is shown checked', () => {
        setup({notify: 'true'});
        expect(screen.getByLabelText('Notify on merge')).toBeChecked();
    });

    test('inheritedHint marks unset fields as using the server default', () => {
        setup({channel: 'dev'}, {inheritedHint: true});
        expect(screen.getAllByText('Using the server default')).toHaveLength(3);
    });

    test('shows an error and keeps edits when saving fails', async () => {
        const onSave = jest.fn().mockRejectedValue(new Error('boom'));
        renderWithContext(
            <OrluPluginSettingsForm
                defs={defs}
                values={{}}
                onSave={onSave}
            />,
        );

        await userEvent.type(screen.getByLabelText('Default channel'), 'dev');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(await screen.findByRole('alert')).toHaveTextContent('boom');
        expect(screen.getByLabelText('Default channel')).toHaveValue('dev');
    });

    test('Remove on a configured secret puts null in the patch only on save, and can be undone', async () => {
        const onSave = setup({token: {configured: true}});

        await userEvent.click(screen.getByRole('button', {name: 'Remove'}));
        expect(screen.getByText('Will be removed when you save')).toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Keep'}));
        expect(screen.getByText('Configured')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();

        await userEvent.click(screen.getByRole('button', {name: 'Remove'}));
        expect(onSave).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(onSave).toHaveBeenCalledWith({token: null}));
    });

    test.each([['true', true], [true, true], ['false', false], [false, false]])('manifest bool default %p shows checked=%p on the server layer', (def, checked) => {
        renderWithContext(
            <OrluPluginSettingsForm
                defs={[{key: 'notify', type: 'bool', label: 'Notify on merge', default: def}]}
                values={{}}
                onSave={jest.fn()}
            />,
        );
        const box = screen.getByLabelText('Notify on merge') as HTMLInputElement;
        expect(box.checked).toBe(checked);
        expect(box.indeterminate).toBe(false);
    });

    test('an unset bool in a team layer is shown as inherited, not as the manifest default', async () => {
        const onSave = jest.fn().mockResolvedValue(undefined);
        renderWithContext(
            <OrluPluginSettingsForm
                defs={[{key: 'notify', type: 'bool', label: 'Notify on merge', default: true}]}
                values={{}}
                inheritedHint={true}
                onSave={onSave}
            />,
        );
        const box = screen.getByLabelText('Notify on merge') as HTMLInputElement;
        expect(box.checked).toBe(false);
        expect(box.indeterminate).toBe(true);
        expect(screen.getByText('Using the server default')).toBeInTheDocument();

        await userEvent.click(box);
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(onSave).toHaveBeenCalledWith({notify: 'true'}));
    });

    test('reports unsaved edits through onDirtyChange and clears them on revert, save and unmount', async () => {
        const onDirtyChange = jest.fn();
        const onSave = jest.fn().mockResolvedValue(undefined);
        const {unmount} = renderWithContext(
            <OrluPluginSettingsForm
                defs={defs}
                values={{}}
                onSave={onSave}
                onDirtyChange={onDirtyChange}
            />,
        );

        const field = screen.getByLabelText('Default channel');
        await userEvent.type(field, 'a');
        expect(onDirtyChange).toHaveBeenLastCalledWith(true);
        await userEvent.clear(field);
        expect(onDirtyChange).toHaveBeenLastCalledWith(false);

        await userEvent.type(field, 'b');
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(onDirtyChange).toHaveBeenLastCalledWith(false));

        await userEvent.type(field, 'c');
        expect(onDirtyChange).toHaveBeenLastCalledWith(true);
        unmount();
        expect(onDirtyChange).toHaveBeenLastCalledWith(false);
    });
});
