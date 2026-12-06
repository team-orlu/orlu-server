// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {HuddleParticipant} from '@orlu/types/huddles';

import {Client4} from '@orlu/redux/client';

import {receivedHuddleParticipant} from 'actions/huddles';
import {getMyHuddle} from 'selectors/huddles';

import {act, renderWithContext} from 'tests/react_testing_utils';

import {HuddleControllerProvider, useHuddleController} from './huddle_controller';
import type {HuddleController} from './huddle_controller';
import {HuddleMedia} from './media';

jest.mock('./media');

const huddle = {id: 'h1', channel_id: 'c1', team_id: 't1', creator_id: 'me', post_id: 'p1', create_at: 1, end_at: 0};

describe('HuddleControllerProvider', () => {
    let track: {stop: jest.Mock; enabled: boolean};
    let ctl: HuddleController;
    let dispatch: ReturnType<typeof useDispatch>;
    let mine: ReturnType<typeof getMyHuddle>;

    const Probe = () => {
        ctl = useHuddleController();
        dispatch = useDispatch();
        mine = useSelector(getMyHuddle);
        return null;
    };

    beforeEach(() => {
        jest.mocked(HuddleMedia).mockClear();
        jest.mocked(HuddleMedia.prototype.publishMic).mockResolvedValue(undefined);
        jest.mocked(HuddleMedia.prototype.subscribe).mockClear().mockResolvedValue(undefined);
        jest.mocked(HuddleMedia.prototype.unsubscribe).mockClear().mockResolvedValue(undefined);
        track = {stop: jest.fn(), enabled: true};
        const stream = {getTracks: () => [track], getAudioTracks: () => [track]};
        Object.defineProperty(navigator, 'mediaDevices', {
            configurable: true,
            value: {getUserMedia: jest.fn().mockResolvedValue(stream)},
        });
        jest.spyOn(Client4, 'joinHuddle').mockResolvedValue({huddle, participants: [], ice_servers: []});
        jest.spyOn(Client4, 'leaveHuddle').mockResolvedValue({status: 'OK'});
        jest.spyOn(Client4, 'patchHuddleMe').mockResolvedValue({status: 'OK'});
        jest.spyOn(Client4, 'huddleHeartbeat').mockResolvedValue({status: 'OK'});
        renderWithContext(
            <HuddleControllerProvider>
                <Probe/>
            </HuddleControllerProvider>,
            {entities: {general: {config: {EnableHuddles: 'true'}}, users: {currentUserId: 'me'}}},
        );
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('a second join while one is in flight is ignored', async () => {
        await act(async () => {
            await Promise.all([ctl.join('c1'), ctl.join('c1')]);
        });
        expect(Client4.joinHuddle).toHaveBeenCalledTimes(1);
        expect(HuddleMedia).toHaveBeenCalledTimes(1);
    });

    test('leave stops the mic and closes the media', async () => {
        await act(() => ctl.join('c1'));
        await act(() => ctl.leave());
        expect(track.stop).toHaveBeenCalled();
        expect(jest.mocked(HuddleMedia).mock.instances[0].close).toHaveBeenCalled();
        expect(Client4.leaveHuddle).toHaveBeenCalledWith('h1');
    });

    test('leaving during the join undoes it and releases the mic', async () => {
        let resolveJoin: (v: Awaited<ReturnType<typeof Client4.joinHuddle>>) => void = () => undefined;
        jest.mocked(Client4.joinHuddle).mockReturnValue(new Promise((r) => {
            resolveJoin = r;
        }));
        let joining: Promise<void> = Promise.resolve();
        await act(async () => {
            joining = ctl.join('c1');
        });
        await act(() => ctl.leave());
        await act(async () => {
            resolveJoin({huddle, participants: [], ice_servers: []});
            await joining;
        });
        expect(track.stop).toHaveBeenCalled();
        expect(HuddleMedia).not.toHaveBeenCalled();
        expect(Client4.leaveHuddle).toHaveBeenCalledWith('h1');
    });

    test('the automatic rejoin keeps the user muted', async () => {
        await act(() => ctl.join('c1'));
        act(() => ctl.toggleMute());
        const failed = jest.mocked(HuddleMedia.prototype.onConnectionFailed).mock.calls[0][0];
        await act(async () => {
            failed();
        });
        await act(async () => undefined);

        expect(Client4.joinHuddle).toHaveBeenCalledTimes(2);
        const second = jest.mocked(HuddleMedia).mock.instances[1];
        expect(second.setMuted).toHaveBeenLastCalledWith(true);
        expect(Client4.patchHuddleMe).toHaveBeenLastCalledWith('h1', {muted: true});
        expect(ctl.muted).toBe(true);
    });

    test('a heartbeat refused by the server tears the huddle down', async () => {
        const setIntervalSpy = jest.spyOn(window, 'setInterval');
        await act(() => ctl.join('c1'));
        const beat = setIntervalSpy.mock.calls.find(([, ms]) => ms === 15000)![0] as () => void;
        const clearSpy = jest.spyOn(window, 'clearInterval');
        jest.mocked(Client4.huddleHeartbeat).mockRejectedValue({status_code: 403});

        await act(async () => {
            beat();
        });

        expect(mine).toBeNull();
        expect(jest.mocked(HuddleMedia).mock.instances[0].close).toHaveBeenCalled();
        expect(track.stop).toHaveBeenCalled();
        expect(clearSpy).toHaveBeenCalled();
    });

    test('a participant who rejoined is subscribed again', async () => {
        await act(() => ctl.join('c1'));
        const media = jest.mocked(HuddleMedia).mock.instances[0];
        const other = (joinAt: number) => ({huddle_id: 'h1', user_id: 'u2', join_at: joinAt, tracks: {mic: true}} as unknown as HuddleParticipant);

        await act(async () => {
            dispatch(receivedHuddleParticipant(other(1)));
        });
        expect(media.subscribe).toHaveBeenCalledTimes(1);

        await act(async () => {
            dispatch(receivedHuddleParticipant(other(2)));
        });
        expect(media.unsubscribe).toHaveBeenCalledWith('u2');
        expect(media.subscribe).toHaveBeenCalledTimes(2);
    });

    test('follows other people\'s screen shares', async () => {
        await act(() => ctl.join('c1'));
        const media = jest.mocked(HuddleMedia).mock.instances[0];
        const other = (tracks: Record<string, boolean>) => ({huddle_id: 'h1', user_id: 'u2', join_at: 1, tracks} as unknown as HuddleParticipant);

        await act(async () => {
            dispatch(receivedHuddleParticipant(other({mic: true, screen: true})));
        });
        expect(media.subscribe).toHaveBeenCalledWith('u2', 'screen');

        const onTrack = jest.mocked(media.onRemoteTrack).mock.calls[0][0];
        global.MediaStream = jest.fn() as unknown as typeof MediaStream;
        act(() => onTrack('u2', 'screen', {} as MediaStreamTrack));
        expect(Object.keys(ctl.screens)).toEqual(['u2']);

        await act(async () => {
            dispatch(receivedHuddleParticipant(other({mic: true})));
        });
        expect(media.unsubscribe).toHaveBeenCalledWith('u2', 'screen');
        expect(ctl.screens).toEqual({});
    });

    test('sharing my screen publishes it and stopping unpublishes it', async () => {
        await act(() => ctl.join('c1'));
        const media = jest.mocked(HuddleMedia).mock.instances[0];
        jest.mocked(media.publishScreen).mockResolvedValue(undefined);
        jest.mocked(media.stopScreen).mockResolvedValue(undefined);
        const screenTrack = {stop: jest.fn(), addEventListener: jest.fn()};
        const screenStream = {getTracks: () => [screenTrack], getVideoTracks: () => [screenTrack]};
        navigator.mediaDevices.getDisplayMedia = jest.fn().mockResolvedValue(screenStream);

        await act(() => ctl.toggleScreenShare());
        expect(media.publishScreen).toHaveBeenCalledWith(screenTrack);
        expect(ctl.sharing).toBe(true);

        await act(() => ctl.toggleScreenShare());
        expect(screenTrack.stop).toHaveBeenCalled();
        expect(media.stopScreen).toHaveBeenCalled();
        expect(ctl.sharing).toBe(false);
    });

    test('closing the screen picker is not an error', async () => {
        await act(() => ctl.join('c1'));
        const media = jest.mocked(HuddleMedia).mock.instances[0];
        navigator.mediaDevices.getDisplayMedia = jest.fn().mockRejectedValue(Object.assign(new Error('x'), {name: 'NotAllowedError'}));

        await act(() => ctl.toggleScreenShare());
        expect(media.publishScreen).not.toHaveBeenCalled();
        expect(ctl.sharing).toBe(false);
    });

    test('joining opens the huddle window and leaving closes it', async () => {
        const popup = {closed: false, close: jest.fn(), focus: jest.fn(), addEventListener: jest.fn()};
        const open = jest.spyOn(window, 'open').mockReturnValue(popup as unknown as Window);

        await act(() => ctl.join('c1'));
        expect(open).toHaveBeenCalledWith('', 'orlu-huddle', expect.any(String));
        expect(ctl.huddleWindow).toBe(popup);

        // Joining again only brings the open window forward.
        await act(() => ctl.join('c1'));
        expect(open).toHaveBeenCalledTimes(1);
        expect(popup.focus).toHaveBeenCalled();

        await act(() => ctl.leave());
        expect(popup.close).toHaveBeenCalled();
        expect(ctl.huddleWindow).toBeNull();
    });

    test('a blocked huddle window still joins', async () => {
        jest.spyOn(window, 'open').mockReturnValue(null);
        await act(() => ctl.join('c1'));
        expect(ctl.huddleWindow).toBeNull();
        expect(Client4.joinHuddle).toHaveBeenCalled();
    });

    const failConnection = async (i: number) => {
        const failed = jest.mocked(HuddleMedia.prototype.onConnectionFailed).mock.calls[i][0];
        await act(async () => {
            failed();
        });
        await act(async () => undefined);
    };

    test('a reconnect that worked allows another automatic rejoin', async () => {
        await act(() => ctl.join('c1'));
        await failConnection(0);
        const connected = jest.mocked(HuddleMedia.prototype.onConnected).mock.calls[1][0];
        act(() => connected());
        await failConnection(1);
        expect(Client4.joinHuddle).toHaveBeenCalledTimes(3);
        expect(ctl.failed).toBe(false);
    });

    test('a rejoin that never connects gives up instead of retrying again', async () => {
        await act(() => ctl.join('c1'));
        await failConnection(0);
        await failConnection(1);
        expect(Client4.joinHuddle).toHaveBeenCalledTimes(2);
        expect(ctl.failed).toBe(true);
    });

    test('Ctrl+Shift+Space toggles mute while in a huddle', async () => {
        const press = () => act(() => {
            window.dispatchEvent(new KeyboardEvent('keydown', {code: 'Space', ctrlKey: true, shiftKey: true}));
        });
        press();
        expect(ctl.muted).toBe(false);

        await act(() => ctl.join('c1'));
        press();
        expect(ctl.muted).toBe(true);
        expect(Client4.patchHuddleMe).toHaveBeenLastCalledWith('h1', {muted: true});
    });

    test('switching the mic mid-huddle replaces the track and remembers the device', async () => {
        await act(() => ctl.join('c1'));
        const media = jest.mocked(HuddleMedia).mock.instances[0];
        const next = {stop: jest.fn(), enabled: true};
        jest.mocked(navigator.mediaDevices.getUserMedia).mockResolvedValue({getTracks: () => [next], getAudioTracks: () => [next]} as unknown as MediaStream);

        await act(() => ctl.setMicDevice('mic-2'));

        expect(navigator.mediaDevices.getUserMedia).toHaveBeenLastCalledWith({audio: expect.objectContaining({deviceId: {ideal: 'mic-2'}})});
        expect(media.replaceMic).toHaveBeenCalledWith(next);
        expect(track.stop).toHaveBeenCalled();
        expect(ctl.micDeviceId).toBe('mic-2');
        expect(localStorage.getItem('huddle.micDeviceId')).toBe('mic-2');
        localStorage.removeItem('huddle.micDeviceId');
    });
});
