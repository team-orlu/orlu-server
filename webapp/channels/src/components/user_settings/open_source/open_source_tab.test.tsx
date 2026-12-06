// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen, fireEvent} from '@testing-library/react';
import React from 'react';

import {renderWithContext} from 'tests/react_testing_utils';

import notices from './notices.json';
import OpenSourceTab from './open_source_tab';

describe('OpenSourceTab', () => {
    it('shows the Mattermost notice, source link and sections', async () => {
        renderWithContext(<OpenSourceTab collapseModal={jest.fn()}/>);
        expect(await screen.findByText(/based on Mattermost/)).toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Source code'})).toHaveAttribute('href', 'https://github.com/team-orlu/orlu-server');
        expect(screen.getByText('Web app')).toBeInTheDocument();
        expect(screen.getByText('Server')).toBeInTheDocument();
        expect(screen.getByText('Desktop app')).toBeInTheDocument();
        expect(screen.getByText(/Yuya Ochiai/)).toBeInTheDocument();
    });

    it('does not render license text until expanded', async () => {
        renderWithContext(<OpenSourceTab collapseModal={jest.fn()}/>);
        await screen.findByText(/based on Mattermost/);

        const pkg = notices.sections[0].packages.find((p) => p.text.trim());
        if (!pkg) {
            throw new Error('no package with license text');
        }
        const firstLine = pkg.text.trim().split('\n')[0].trim();
        const button = screen.getAllByRole('button').find((b) => b.textContent?.startsWith(`${pkg.name} ${pkg.version}`));
        if (!button) {
            throw new Error('package button not found');
        }

        expect(button).toHaveAttribute('aria-expanded', 'false');
        const count = () => screen.queryAllByText((_, el) => el?.tagName === 'PRE' && (el.textContent ?? '').includes(firstLine)).length;
        expect(count()).toBe(0);

        fireEvent.click(button);
        expect(button).toHaveAttribute('aria-expanded', 'true');
        expect(count()).toBeGreaterThan(0);
    });
});
