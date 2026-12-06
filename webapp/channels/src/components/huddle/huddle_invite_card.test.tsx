// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import {HuddleControllerContext} from './huddle_controller';
import type {HuddleController} from './huddle_controller';
import HuddleInviteCard, {RING_FOR_MS} from './huddle_invite_card';
import {playHuddleSound} from './sounds';

jest.mock('./sounds');
jest.mock('@orlu/redux/actions/users', () => ({
    ...jest.requireActual('@orlu/redux/actions/users'),
    getMissingProfilesByIds: () => () => Promise.resolve({data: []}),
}));

const controller = {join: jest.fn().mockResolvedValue(undefined)} as unknown as HuddleController;

function renderCard() {
    return renderWithContext(
        <HuddleControllerContext.Provider value={controller}>
            <HuddleInviteCard/>
        </HuddleControllerContext.Provider>,
        {
            entities: {
                general: {config: {EnableHuddles: 'true'}},
                users: {profiles: {u2: {id: 'u2', username: 'kim'}}},
                channels: {channels: {c1: {id: 'c1', display_name: 'Design', type: 'O', team_id: 't1'}}},
            },
            views: {huddles: {byChannel: {}, participants: {}, mine: null, invite: {huddleId: 'h1', channelId: 'c1', inviterId: 'u2'}}},
        },
    );
}

describe('HuddleInviteCard', () => {
    afterEach(() => {
        jest.useRealTimers();
        jest.mocked(controller.join).mockClear();
    });

    test('rings and joins on Join', async () => {
        const {store} = renderCard();
        expect(screen.getByRole('alertdialog')).toHaveTextContent('kim invited you to a huddle in Design');
        expect(playHuddleSound).toHaveBeenCalledWith('ring');

        await userEvent.click(screen.getByRole('button', {name: 'Join'}));
        expect(controller.join).toHaveBeenCalledWith('c1');
        expect(store.getState().views.huddles.invite).toBeNull();
    });

    test('stops ringing after a while like a missed call', () => {
        jest.useFakeTimers();
        const {store} = renderCard();
        act(() => {
            jest.advanceTimersByTime(RING_FOR_MS);
        });
        expect(store.getState().views.huddles.invite).toBeNull();
        expect(controller.join).not.toHaveBeenCalled();
    });
});
