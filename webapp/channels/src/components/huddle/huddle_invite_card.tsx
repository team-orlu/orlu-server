// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {getMissingProfilesByIds} from '@orlu/redux/actions/users';
import {getChannel} from '@orlu/redux/selectors/entities/channels';
import {getTeammateNameDisplaySetting} from '@orlu/redux/selectors/entities/preferences';
import {getUser} from '@orlu/redux/selectors/entities/users';
import {displayUsername} from '@orlu/redux/utils/user_utils';

import {dismissHuddleInvite} from 'actions/huddles';
import {isHuddlesEnabled} from 'selectors/huddles';

import Avatar from 'components/widgets/users/avatar';

import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {useHuddleController} from './huddle_controller';
import {playHuddleSound} from './sounds';

import './huddle_bar.scss';

export const RING_EVERY_MS = 3000;
export const RING_FOR_MS = 30000;

export default function HuddleInviteCard() {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const {join} = useHuddleController();
    const invite = useSelector((state: GlobalState) => (isHuddlesEnabled(state) ? state.views.huddles.invite : null));
    const inviter = useSelector((state: GlobalState) => (invite ? getUser(state, invite.inviterId) : undefined));
    const channel = useSelector((state: GlobalState) => (invite ? getChannel(state, invite.channelId) : undefined));
    const nameDisplay = useSelector(getTeammateNameDisplaySetting);

    const huddleId = invite?.huddleId;
    const inviterId = invite?.inviterId;

    useEffect(() => {
        if (inviterId) {
            dispatch(getMissingProfilesByIds([inviterId]));
        }
    }, [dispatch, inviterId]);

    // Ring a few times, then give up like a missed call.
    useEffect(() => {
        if (!huddleId) {
            return undefined;
        }
        playHuddleSound('ring');
        const ring = setInterval(() => playHuddleSound('ring'), RING_EVERY_MS);
        const stop = setTimeout(() => dispatch(dismissHuddleInvite(huddleId)), RING_FOR_MS);
        return () => {
            clearInterval(ring);
            clearTimeout(stop);
        };
    }, [dispatch, huddleId]);

    if (!invite) {
        return null;
    }

    const name = displayUsername(inviter, nameDisplay);

    return (
        <div
            className='HuddleInviteCard'
            role='alertdialog'
            aria-label={formatMessage({id: 'huddle.invite.card', defaultMessage: 'Huddle invitation'})}
        >
            <Avatar
                size='md'
                url={imageURLForUser(invite.inviterId, inviter?.last_picture_update)}
                username={inviter?.username}
            />
            <div className='HuddleInviteCard__text'>
                <FormattedMessage
                    id='huddle.invite.card.text'
                    defaultMessage='<b>{name}</b> invited you to a huddle in {channel}'
                    values={{name, channel: channel?.display_name ?? '', b: (chunks: React.ReactNode) => <b>{chunks}</b>}}
                />
            </div>
            <div className='HuddleInviteCard__actions'>
                <button
                    className='btn btn-sm btn-tertiary'
                    onClick={() => dispatch(dismissHuddleInvite(invite.huddleId))}
                >
                    <FormattedMessage
                        id='huddle.invite.decline'
                        defaultMessage='Not now'
                    />
                </button>
                <button
                    className='btn btn-sm btn-primary'
                    onClick={() => {
                        dispatch(dismissHuddleInvite(invite.huddleId));
                        join(invite.channelId);
                    }}
                >
                    <i
                        aria-hidden='true'
                        className='icon icon-headphones'
                    />
                    <FormattedMessage
                        id='huddle.join'
                        defaultMessage='Join'
                    />
                </button>
            </div>
        </div>
    );
}
