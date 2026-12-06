// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import {renderWithContext} from 'tests/react_testing_utils';

import OpenSourceTab from './open_source_tab';

jest.mock('./notices.json', () => {
    throw new Error('chunk failed');
});

describe('OpenSourceTab when the list fails to load', () => {
    it('shows an error message instead of loading forever', async () => {
        renderWithContext(<OpenSourceTab collapseModal={jest.fn()}/>);
        expect(await screen.findByText(/Couldn't load the open source list/)).toBeInTheDocument();
    });
});
