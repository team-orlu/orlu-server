// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';
import {NavLink, useRouteMatch} from 'react-router-dom';

import {getCurrentTeamId} from '@orlu/redux/selectors/entities/teams';

import {isHuddlesEnabled} from 'selectors/huddles';

import type {GlobalState} from 'types/store';

import {HuddleAvatarStack} from './sidebar_huddle_indicator';

import './huddle_bar.scss';

// The first ongoing call in the current team or a direct message, to show who is talking right now.
const getOngoingCallId = (state: GlobalState, teamId: string) => Object.values(state.views.huddles.byChannel).find((h) => h && !h.end_at && (h.team_id === teamId || !h.team_id))?.id;

export default function CallsLink() {
    const {url} = useRouteMatch();
    const enabled = useSelector(isHuddlesEnabled);
    const teamId = useSelector(getCurrentTeamId);
    const ongoingId = useSelector((state: GlobalState) => getOngoingCallId(state, teamId));

    if (!enabled) {
        return null;
    }

    return (
        <ul className='SidebarCalls NavGroupContent nav nav-pills__container'>
            <li
                className='SidebarChannel'
                tabIndex={-1}
                id='sidebar-calls-button'
            >
                <NavLink
                    to={`${url}/calls`}
                    id='sidebarItem_calls'
                    activeClassName='active'
                    draggable='false'
                    className='SidebarLink sidebar-item'
                    tabIndex={0}
                >
                    <i className='icon icon-headphones'/>
                    <div className='SidebarChannelLinkLabel_wrapper'>
                        <span className='SidebarChannelLinkLabel sidebar-item__name'>
                            <FormattedMessage
                                id='huddle.sidebar_link'
                                defaultMessage='Calls'
                            />
                        </span>
                    </div>
                    {ongoingId && <HuddleAvatarStack huddleId={ongoingId}/>}
                </NavLink>
            </li>
        </ul>
    );
}
