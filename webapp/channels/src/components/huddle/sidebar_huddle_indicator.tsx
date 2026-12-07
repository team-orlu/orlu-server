// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';
import {shallowEqual, useSelector} from 'react-redux';

import type {UserProfile} from '@orlu/types/users';

import {getUser} from '@orlu/redux/selectors/entities/users';

import {getHuddleForChannel, getHuddleParticipants, isHuddlesEnabled} from 'selectors/huddles';

import Avatar from 'components/widgets/users/avatar';

import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import './huddle_bar.scss';

const STACK_MAX = 3;

// The first few people in a huddle, oldest first; undefined entries are users not loaded yet.
export function useHuddleUsers(huddleId: string | undefined): Array<{id: string; user?: UserProfile}> {
    return useSelector((state: GlobalState) => (huddleId ? getHuddleParticipants(state, huddleId).map((p) => ({id: p.user_id, user: getUser(state, p.user_id)})) : []), (a, b) => a.length === b.length && a.every((x, i) => shallowEqual(x, b[i])));
}

export function HuddleAvatarStack({huddleId}: {huddleId: string}) {
    const users = useHuddleUsers(huddleId);
    return (
        <span
            className='HuddleAvatarStack'
            aria-hidden='true'
        >
            {users.slice(0, STACK_MAX).map(({id, user}) => (
                <Avatar
                    key={id}
                    size='xxs'
                    url={imageURLForUser(id, user?.last_picture_update)}
                    username={user?.username}
                />
            ))}
        </span>
    );
}

export default function SidebarHuddleIndicator({channelId}: {channelId: string}) {
    const {formatMessage} = useIntl();
    const huddle = useSelector((state: GlobalState) => (isHuddlesEnabled(state) ? getHuddleForChannel(state, channelId) : undefined));
    const count = useSelector((state: GlobalState) => (huddle ? getHuddleParticipants(state, huddle.id).length : 0));
    if (!huddle) {
        return null;
    }
    return (
        <span
            role='img'
            className='SidebarHuddleIndicator'
            aria-label={formatMessage({id: 'huddle.in_progress', defaultMessage: 'Huddle in progress'})}
        >
            <HuddleAvatarStack huddleId={huddle.id}/>
            <i
                aria-hidden='true'
                className='icon icon-headphones'
            />
            <span className='SidebarHuddleIndicator__count'>{count}</span>
        </span>
    );
}
