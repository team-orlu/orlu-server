// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {ShortcutKeys} from '@orlu/shared/components/shortcut_key';
import {WithTooltip} from '@orlu/shared/components/tooltip';
import type {HuddleParticipant} from '@orlu/types/huddles';

import {getChannel} from '@orlu/redux/selectors/entities/channels';
import {getUser} from '@orlu/redux/selectors/entities/users';

import {selectPostById} from 'actions/views/rhs';
import {getHuddleForChannel, getHuddleParticipants, getMyHuddle, isHuddlesEnabled} from 'selectors/huddles';

import Avatar from 'components/widgets/users/avatar';

import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {useHuddleController} from './huddle_controller';
import HuddleDeviceMenu, {canPickSpeaker} from './huddle_device_menu';
import HuddleInviteMenu from './huddle_invite_menu';
import HuddleScreenView from './huddle_screen_view';
import HuddleWindow from './huddle_window';

import './huddle_bar.scss';

const EMPTY: HuddleParticipant[] = [];

const MUTE_SHORTCUT = {
    default: [ShortcutKeys.ctrl, ShortcutKeys.shift, 'Space'],
    mac: [ShortcutKeys.cmd, ShortcutKeys.shift, 'Space'],
};

export function HuddleParticipantAvatar({participant, speaking}: {participant: HuddleParticipant; speaking?: boolean}) {
    const {formatMessage} = useIntl();
    const user = useSelector((state: GlobalState) => getUser(state, participant.user_id));
    return (
        <span
            data-testid={`huddleParticipant-${participant.user_id}`}
            className={classNames('HuddleBar__participant', {'HuddleBar__participant--speaking': speaking})}
            title={user?.username}
        >
            <Avatar
                size='sm'
                url={imageURLForUser(participant.user_id, user?.last_picture_update)}
                username={user?.username}
            />
            {participant.muted && (
                <i
                    role='img'
                    className='icon icon-microphone-off HuddleBar__mutedIcon'
                    aria-label={formatMessage({id: 'huddle.muted', defaultMessage: 'Muted'})}
                />
            )}
        </span>
    );
}

export function formatElapsed(ms: number) {
    const total = Math.max(0, Math.floor(ms / 1000));
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = String(total % 60).padStart(2, '0');
    return h ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`;
}

export function Elapsed({since}: {since: number}) {
    const [now, setNow] = useState(Date.now);
    useEffect(() => {
        const timer = setInterval(() => setNow(Date.now()), 1000);
        return () => clearInterval(timer);
    }, []);
    return (
        <span
            className='HuddleBar__elapsed'
            role='timer'
        >
            {formatElapsed(now - since)}
        </span>
    );
}

export default function HuddleBar() {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const {join, leave, toggleMute, muted, speaking, failed, detached, sharing, toggleScreenShare, huddleWindow, openHuddleWindow} = useHuddleController();
    const mine = useSelector(getMyHuddle);
    const channel = useSelector((state: GlobalState) => (mine ? getChannel(state, mine.channelId) : undefined));
    const huddle = useSelector((state: GlobalState) => (mine ? getHuddleForChannel(state, mine.channelId) : undefined));
    const participants = useSelector((state: GlobalState) => (mine ? getHuddleParticipants(state, mine.huddleId) : EMPTY));
    const enabled = useSelector(isHuddlesEnabled);

    if (!mine || !enabled) {
        return null;
    }

    const muteLabel = muted ? formatMessage({id: 'huddle.unmute', defaultMessage: 'Unmute'}) : formatMessage({id: 'huddle.mute', defaultMessage: 'Mute'});
    const shareLabel = sharing ? formatMessage({id: 'huddle.stop_screen_share', defaultMessage: 'Stop sharing'}) : formatMessage({id: 'huddle.screen_share', defaultMessage: 'Share screen'});
    const windowLabel = formatMessage({id: 'huddle.open_window', defaultMessage: 'Open huddle window'});
    const threadLabel = formatMessage({id: 'huddle.open_thread', defaultMessage: 'Open thread'});
    const leaveLabel = formatMessage({id: 'huddle.leave', defaultMessage: 'Leave huddle'});
    const noMedia = failed || detached;

    return (
        <div
            className='HuddleBar'
            role='region'
            aria-label={formatMessage({id: 'huddle.bar', defaultMessage: 'Huddle'})}
        >
            <div className='HuddleBar__info'>
                <div className='HuddleBar__participants'>
                    {participants.map((p) => (
                        <HuddleParticipantAvatar
                            key={p.user_id}
                            participant={p}
                            speaking={speaking[p.user_id]}
                        />
                    ))}
                </div>
                <div className='HuddleBar__text'>
                    <span className='HuddleBar__channel'>
                        <FormattedMessage
                            id='huddle.title'
                            defaultMessage='Huddle in {channel}'
                            values={{channel: channel?.display_name ?? ''}}
                        />
                    </span>
                    {huddle?.create_at ? <Elapsed since={huddle.create_at}/> : null}
                </div>
            </div>
            <div className='HuddleBar__actions'>
                {noMedia ? (
                    <button
                        className='btn btn-sm btn-tertiary HuddleBar__rejoin'
                        onClick={() => join(mine.channelId)}
                    >
                        {failed ? (
                            <FormattedMessage
                                id='huddle.rejoin'
                                defaultMessage='Disconnected. Rejoin'
                            />
                        ) : (
                            <FormattedMessage
                                id='huddle.join_here'
                                defaultMessage='Join in this tab'
                            />
                        )}
                    </button>
                ) : (
                    <>
                        <div className='HuddleControl__group'>
                            <WithTooltip
                                title={muteLabel}
                                shortcut={MUTE_SHORTCUT}
                            >
                                <button
                                    className={classNames('btn btn-icon HuddleControl', {'HuddleControl--on': !muted})}
                                    aria-label={muteLabel}
                                    aria-pressed={muted}
                                    onClick={toggleMute}
                                >
                                    <i className={muted ? 'icon icon-microphone-off' : 'icon icon-microphone'}/>
                                </button>
                            </WithTooltip>
                            <HuddleDeviceMenu kind='audioinput'/>
                        </div>
                        {canPickSpeaker && <HuddleDeviceMenu kind='audiooutput'/>}
                        {Boolean(navigator.mediaDevices?.getDisplayMedia) && (
                            <WithTooltip title={shareLabel}>
                                <button
                                    className={classNames('btn btn-icon HuddleControl', {'HuddleControl--on': sharing})}
                                    aria-label={shareLabel}
                                    aria-pressed={sharing}
                                    onClick={toggleScreenShare}
                                >
                                    <i className={sharing ? 'icon icon-monitor-off' : 'icon icon-monitor-share'}/>
                                </button>
                            </WithTooltip>
                        )}
                        <HuddleInviteMenu
                            huddleId={mine.huddleId}
                            channelId={mine.channelId}
                        />
                    </>
                )}
                {huddle?.post_id && (
                    <WithTooltip title={threadLabel}>
                        <button
                            className='btn btn-icon HuddleControl'
                            aria-label={threadLabel}
                            onClick={() => dispatch(selectPostById(huddle.post_id))}
                        >
                            <i className='icon icon-message-text-outline'/>
                        </button>
                    </WithTooltip>
                )}
            </div>
            <div className='HuddleBar__end'>
                {!huddleWindow && (
                    <WithTooltip title={windowLabel}>
                        <button
                            className='btn btn-icon HuddleControl'
                            aria-label={windowLabel}
                            onClick={openHuddleWindow}
                        >
                            <i className='icon icon-open-in-new'/>
                        </button>
                    </WithTooltip>
                )}
                <button
                    className='btn btn-danger HuddleLeave'
                    aria-label={leaveLabel}
                    onClick={leave}
                >
                    <FormattedMessage
                        id='huddle.leave_short'
                        defaultMessage='Leave'
                    />
                </button>
            </div>
            {huddleWindow ? <HuddleWindow target={huddleWindow}/> : <HuddleScreenView/>}
        </div>
    );
}
