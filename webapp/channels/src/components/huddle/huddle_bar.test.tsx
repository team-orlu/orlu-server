// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import HuddleBar, {formatElapsed} from './huddle_bar';
import {HuddleControllerContext} from './huddle_controller';
import type {HuddleController} from './huddle_controller';

const huddle = {id: 'h1', channel_id: 'c1', team_id: 't1', creator_id: 'a', post_id: 'p1', create_at: 1, end_at: 0};
const participant = (userId: string, joinAt: number) => ({huddle_id: 'h1', user_id: userId, join_at: joinAt, leave_at: 0, last_seen_at: 0, muted: false, tracks: {mic: true}});

function makeController(overrides: Partial<HuddleController> = {}): HuddleController {
    return {join: jest.fn(), leave: jest.fn().mockResolvedValue(undefined), toggleMute: jest.fn(), muted: false, speaking: {}, failed: false, detached: false, micDeviceId: '', speakerDeviceId: '', setMicDevice: jest.fn(), setSpeakerDevice: jest.fn(), sharing: false, toggleScreenShare: jest.fn(), screens: {}, huddleWindow: null, openHuddleWindow: jest.fn(), ...overrides};
}

function renderBar(controller: HuddleController, mine = true, enabled = true) {
    return renderWithContext(
        <HuddleControllerContext.Provider value={controller}>
            <HuddleBar/>
        </HuddleControllerContext.Provider>,
        {
            entities: {
                general: {config: {EnableHuddles: String(enabled)}},
                channels: {channels: {c1: {id: 'c1', display_name: 'Town Square', type: 'O', team_id: 't1'}}},
            },
            views: {
                huddles: {
                    byChannel: {c1: huddle},
                    participants: {h1: {a: participant('a', 1), b: participant('b', 2)}},
                    mine: mine ? {huddleId: 'h1', channelId: 'c1'} : null,
                    invite: null,
                },
            },
        },
    );
}

describe('HuddleBar', () => {
    test('renders nothing when I am not in a huddle', () => {
        const {container} = renderBar(makeController(), false);
        expect(container).toBeEmptyDOMElement();
    });

    test('renders nothing when huddles are disabled', () => {
        const {container} = renderBar(makeController(), true, false);
        expect(container).toBeEmptyDOMElement();
    });

    test('marks only speaking participants', () => {
        renderBar(makeController({speaking: {a: true}}));
        expect(screen.getByTestId('huddleParticipant-a')).toHaveClass('HuddleBar__participant--speaking');
        expect(screen.getByTestId('huddleParticipant-b')).not.toHaveClass('HuddleBar__participant--speaking');
    });

    test('mute and leave buttons call the controller', async () => {
        const controller = makeController();
        renderBar(controller);
        await userEvent.click(screen.getByRole('button', {name: 'Mute'}));
        expect(controller.toggleMute).toHaveBeenCalled();
        await userEvent.click(screen.getByRole('button', {name: 'Leave huddle'}));
        expect(controller.leave).toHaveBeenCalled();
    });

    test('leave is a labelled button and the window opens from the title row', async () => {
        const controller = makeController();
        renderBar(controller);
        expect(screen.getByRole('button', {name: 'Leave huddle'})).toHaveTextContent('Leave');
        await userEvent.click(screen.getByRole('button', {name: 'Open huddle window'}));
        expect(controller.openHuddleWindow).toHaveBeenCalled();
    });

    test('shows invite and microphone picker buttons', () => {
        renderBar(makeController());
        expect(screen.getByRole('button', {name: 'Invite people'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Choose microphone'})).toBeInTheDocument();
    });

    test('share screen button toggles sharing when the browser can capture', async () => {
        Object.defineProperty(navigator, 'mediaDevices', {value: {getDisplayMedia: jest.fn()}, configurable: true});
        try {
            const controller = makeController();
            const {unmount} = renderBar(controller);
            await userEvent.click(screen.getByRole('button', {name: 'Share screen'}));
            expect(controller.toggleScreenShare).toHaveBeenCalled();
            unmount();

            renderBar(makeController({sharing: true}));
            expect(screen.getByRole('button', {name: 'Stop sharing'})).toHaveAttribute('aria-pressed', 'true');
        } finally {
            Object.defineProperty(navigator, 'mediaDevices', {value: undefined, configurable: true});
        }
    });

    test('shows screens others share', () => {
        renderBar(makeController({screens: {b: {} as MediaStream}}));
        expect(screen.getByTestId('huddleScreen-b')).toBeInTheDocument();
        expect(screen.queryByTestId('huddleScreen-a')).not.toBeInTheDocument();
    });

    test('formats elapsed time like a call timer', () => {
        expect(formatElapsed(-5)).toBe('0:00');
        expect(formatElapsed(65_000)).toBe('1:05');
        expect(formatElapsed(3_725_000)).toBe('1:02:05');
    });
});
