// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {getTeammateNameDisplaySetting} from '@orlu/redux/selectors/entities/preferences';
import {displayUsername} from '@orlu/redux/utils/user_utils';

import {getHuddleForChannel, getHuddleParticipants, getMyHuddle, isHuddlesEnabled} from 'selectors/huddles';

import HeaderIconWrapper from 'components/channel_header/components/header_icon_wrapper';

import type {GlobalState} from 'types/store';

import {useHuddleController} from './huddle_controller';
import {HuddleAvatarStack, useHuddleUsers} from './sidebar_huddle_indicator';

const NAMES_MAX = 10;

export default function HuddleHeaderButton({channelId}: {channelId: string}) {
    const {formatMessage} = useIntl();
    const {join} = useHuddleController();
    const enabled = useSelector(isHuddlesEnabled);
    const huddle = useSelector((state: GlobalState) => (enabled ? getHuddleForChannel(state, channelId) : undefined));
    const count = useSelector((state: GlobalState) => (huddle ? getHuddleParticipants(state, huddle.id).length : 0));
    const active = useSelector((state: GlobalState) => Boolean(huddle) && getMyHuddle(state)?.huddleId === huddle?.id);
    const users = useHuddleUsers(huddle?.id);
    const nameDisplay = useSelector(getTeammateNameDisplaySetting);

    if (!enabled) {
        return null;
    }

    let label;
    if (!huddle) {
        label = formatMessage({id: 'huddle.start', defaultMessage: 'Start huddle'});
    } else if (active) {
        label = formatMessage({id: 'huddle.in_huddle', defaultMessage: 'In huddle ({count})'}, {count});
    } else {
        label = formatMessage({id: 'huddle.join_count', defaultMessage: 'Join ({count})'}, {count});
    }
    if (users.length) {
        const names = users.slice(0, NAMES_MAX).map(({user}) => displayUsername(user, nameDisplay)).join(', ');
        const more = users.length > NAMES_MAX ? formatMessage({id: 'huddle.names_more', defaultMessage: ' and {count} more'}, {count: users.length - NAMES_MAX}) : '';
        label = `${label}: ${names}${more}`;
    }

    return (
        <HeaderIconWrapper
            buttonClass={classNames('channel-header__icon channel-header__icon--wide channel-header__icon--left btn btn-icon btn-xs', {
                'channel-header__icon--active': active,
            })}
            buttonId='channelHeaderHuddleButton'
            onClick={() => {
                if (!active) {
                    join(channelId);
                }
            }}
            tooltip={label}
        >
            <i
                aria-hidden='true'
                className='icon icon-headphones'
            />
            {huddle && <HuddleAvatarStack huddleId={huddle.id}/>}
            {huddle && <span className='icon__text'>{count}</span>}
        </HeaderIconWrapper>
    );
}
