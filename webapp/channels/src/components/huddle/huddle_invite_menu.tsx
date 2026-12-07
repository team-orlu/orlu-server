// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useMemo, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {getProfilesInChannel} from '@orlu/redux/actions/users';
import {Client4} from '@orlu/redux/client';
import {getTeammateNameDisplaySetting} from '@orlu/redux/selectors/entities/preferences';
import {getCurrentUserId, makeGetProfilesInChannel} from '@orlu/redux/selectors/entities/users';
import {displayUsername} from '@orlu/redux/utils/user_utils';

import {openModal} from 'actions/views/modals';
import {getHuddleParticipants} from 'selectors/huddles';

import InfoToast from 'components/info_toast/info_toast';
import * as Menu from 'components/menu';
import Avatar from 'components/widgets/users/avatar';

import {ModalIdentifiers} from 'utils/constants';
import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

const FILTERS = {active: true, exclude_bots: true};
const MAX_SHOWN = 30;
const PAGE_SIZE = 200;

type Props = {
    huddleId: string;
    channelId: string;
};

export default function HuddleInviteMenu({huddleId, channelId}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const [query, setQuery] = useState('');
    const getProfiles = useMemo(() => makeGetProfilesInChannel(), []);
    const profiles = useSelector((state: GlobalState) => getProfiles(state, channelId, FILTERS));
    const participants = useSelector((state: GlobalState) => getHuddleParticipants(state, huddleId));
    const currentUserId = useSelector(getCurrentUserId);
    const nameDisplay = useSelector(getTeammateNameDisplaySetting);

    const candidates = useMemo(() => {
        const inHuddle = new Set(participants.map((p) => p.user_id));
        const q = query.trim().toLowerCase();
        return profiles.
            filter((u) => u.id !== currentUserId && !inHuddle.has(u.id)).
            map((u) => ({user: u, name: displayUsername(u, nameDisplay)})).
            filter(({user, name}) => !q || name.toLowerCase().includes(q) || user.username.toLowerCase().includes(q)).
            slice(0, MAX_SHOWN);
    }, [profiles, participants, currentUserId, nameDisplay, query]);

    const label = formatMessage({id: 'huddle.invite', defaultMessage: 'Invite people'});

    const invite = async (userId: string, name: string) => {
        let message;
        try {
            await Client4.inviteToHuddle(huddleId, [userId]);
            message = formatMessage({id: 'huddle.invite.sent', defaultMessage: 'Invited {name} to the huddle.'}, {name});
        } catch {
            message = formatMessage({id: 'huddle.invite.failed', defaultMessage: 'Couldn\'t invite {name}.'}, {name});
        }
        dispatch(openModal({modalId: ModalIdentifiers.INFO_TOAST, dialogType: InfoToast, dialogProps: {content: {message}}}));
    };

    return (
        <Menu.Container
            menuButton={{
                id: 'huddleInviteButton',
                class: 'btn btn-icon HuddleControl',
                'aria-label': label,
                children: <i className='icon icon-account-plus-outline'/>,
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: 'huddleInviteMenu',
                'aria-label': label,
                maxWidth: '280px',
                autoFocusItem: false,
                onToggle: (open) => {
                    if (open) {
                        setQuery('');
                        dispatch(getProfilesInChannel(channelId, 0, PAGE_SIZE));
                    }
                },
            }}
            menuHeader={(
                <div className='HuddleInviteMenu__search'>
                    <input
                        className='form-control'
                        type='text'

                        // A search field that opens with the menu is where the user means to type.
                        // eslint-disable-next-line jsx-a11y/no-autofocus
                        autoFocus={true}
                        value={query}
                        placeholder={formatMessage({id: 'huddle.invite.search', defaultMessage: 'Search channel members'})}
                        aria-label={formatMessage({id: 'huddle.invite.search', defaultMessage: 'Search channel members'})}
                        onChange={(e) => setQuery(e.target.value)}

                        // The menu would otherwise treat typed letters as item navigation.
                        onKeyDown={(e) => e.key !== 'Escape' && e.key !== 'ArrowDown' && e.stopPropagation()}
                    />
                </div>
            )}
            anchorOrigin={{vertical: 'top', horizontal: 'left'}}
            transformOrigin={{vertical: 'bottom', horizontal: 'left'}}
        >
            {candidates.length ? candidates.map(({user, name}) => (
                <Menu.Item
                    key={user.id}
                    id={`huddleInvite-${user.id}`}
                    leadingElement={(
                        <Avatar
                            size='xs'
                            url={imageURLForUser(user.id, user.last_picture_update)}
                            username={user.username}
                        />
                    )}
                    labels={<span>{name}</span>}
                    onClick={() => invite(user.id, name)}
                />
            )) : (
                <Menu.Item
                    id='huddleInvite-empty'
                    disabled={true}
                    labels={(
                        <FormattedMessage
                            id='huddle.invite.empty'
                            defaultMessage='No one else to invite'
                        />
                    )}
                />
            )}
        </Menu.Container>
    );
}
