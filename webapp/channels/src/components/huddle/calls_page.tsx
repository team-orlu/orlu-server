// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useEffect, useMemo, useState} from 'react';
import {FormattedDate, FormattedMessage, FormattedTime, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import {useHistory} from 'react-router-dom';

import type {HuddleWithParticipants} from '@orlu/types/huddles';

import {getChannel as fetchChannel} from '@orlu/redux/actions/channels';
import {Client4} from '@orlu/redux/client';
import {makeGetChannel} from '@orlu/redux/selectors/entities/channels';
import {getCurrentTeamId} from '@orlu/redux/selectors/entities/teams';
import {getUser} from '@orlu/redux/selectors/entities/users';

import {selectPostById} from 'actions/views/rhs';
import {getMyHuddle} from 'selectors/huddles';
import {getChannelURL} from 'selectors/urls';

import Header from 'components/widgets/header';
import Avatar from 'components/widgets/users/avatar';

import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {useHuddleController} from './huddle_controller';

import './calls_page.scss';

const AVATARS_MAX = 4;

// A call's people once each, in the order they first joined: someone who rejoined has several visits.
export function distinctUserIds(call: HuddleWithParticipants) {
    return [...new Set(call.participants.map((p) => p.user_id))];
}

export function durationMinutes(ms: number) {
    return Math.max(1, Math.round(ms / 60000));
}

function CallAvatars({userIds}: {userIds: string[]}) {
    const users = useSelector((state: GlobalState) => userIds.slice(0, AVATARS_MAX).map((id) => getUser(state, id)));
    return (
        <span
            className='CallsPage__avatars'
            aria-hidden='true'
        >
            {userIds.slice(0, AVATARS_MAX).map((id, i) => (
                <Avatar
                    key={id}
                    size='sm'
                    url={imageURLForUser(id, users[i]?.last_picture_update)}
                    username={users[i]?.username}
                />
            ))}
            {userIds.length > AVATARS_MAX && <span className='CallsPage__more'>{`+${userIds.length - AVATARS_MAX}`}</span>}
        </span>
    );
}

function CallRow({call, live}: {call: HuddleWithParticipants; live: boolean}) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const history = useHistory();
    const {join} = useHuddleController();
    const getChannel = useMemo(() => makeGetChannel(), []);
    const channel = useSelector((state: GlobalState) => getChannel(state, call.huddle.channel_id));
    const url = useSelector((state: GlobalState) => (channel ? getChannelURL(state, channel, call.huddle.team_id) : ''));
    const inThisCall = useSelector((state: GlobalState) => getMyHuddle(state)?.huddleId === call.huddle.id);
    const userIds = distinctUserIds(call);
    const minutes = durationMinutes((call.huddle.end_at || Date.now()) - call.huddle.create_at);
    const name = channel?.display_name || channel?.name || '';

    useEffect(() => {
        if (!channel) {
            dispatch(fetchChannel(call.huddle.channel_id));
        }
    }, [channel, call.huddle.channel_id, dispatch]);

    return (
        <li className={classNames('CallsPage__row', {'CallsPage__row--live': live})}>
            <button
                className='CallsPage__open'
                disabled={!url}
                onClick={() => history.push(url)}
            >
                <span className='CallsPage__icon'>
                    <i
                        aria-hidden='true'
                        className='icon icon-headphones'
                    />
                </span>
                <span className='CallsPage__text'>
                    <span className='CallsPage__name'>{name}</span>
                    <span className='CallsPage__meta'>
                        <FormattedDate
                            value={call.huddle.create_at}
                            month='long'
                            day='numeric'
                            weekday='short'
                        />
                        {' '}
                        <FormattedTime value={call.huddle.create_at}/>
                        {' · '}
                        {live ? (
                            <FormattedMessage
                                id='huddle.calls.live'
                                defaultMessage='Live'
                            />
                        ) : (
                            <FormattedMessage
                                id='huddle.calls.duration'
                                defaultMessage='{minutes} min'
                                values={{minutes}}
                            />
                        )}
                    </span>
                </span>
            </button>
            <CallAvatars userIds={userIds}/>
            {call.huddle.post_id && (
                <button
                    className='btn btn-icon btn-sm'
                    aria-label={formatMessage({id: 'huddle.open_thread', defaultMessage: 'Open thread'})}
                    title={formatMessage({id: 'huddle.open_thread', defaultMessage: 'Open thread'})}
                    onClick={() => dispatch(selectPostById(call.huddle.post_id))}
                >
                    <i className='icon icon-message-text-outline'/>
                </button>
            )}
            {live && !inThisCall && (
                <button
                    className='btn btn-sm btn-primary'
                    onClick={() => join(call.huddle.channel_id)}
                >
                    <FormattedMessage
                        id='huddle.join'
                        defaultMessage='Join'
                    />
                </button>
            )}
        </li>
    );
}

export default function CallsPage() {
    const teamId = useSelector(getCurrentTeamId);

    // Live calls come over the websocket; reload the list whenever one starts or ends.
    const liveIds = useSelector((state: GlobalState) => Object.values(state.views.huddles.byChannel).filter((h) => h && !h.end_at).map((h) => h.id).sort().join(','));
    const [calls, setCalls] = useState<HuddleWithParticipants[] | null>(null);
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        let cancelled = false;
        Client4.getRecentHuddles(teamId).then((data) => {
            if (!cancelled) {
                setCalls(data);
                setFailed(false);
            }
        }).catch(() => {
            if (!cancelled) {
                setFailed(true);
            }
        });
        return () => {
            cancelled = true;
        };
    }, [teamId, liveIds]);

    const live = new Set(liveIds.split(','));
    const ongoing = calls?.filter((c) => live.has(c.huddle.id)) ?? [];
    const past = calls?.filter((c) => !live.has(c.huddle.id)) ?? [];

    let body;
    if (failed && !calls) {
        body = (
            <p className='CallsPage__empty'>
                <FormattedMessage
                    id='huddle.calls.failed'
                    defaultMessage="Couldn't load calls."
                />
            </p>
        );
    } else if (calls && !calls.length) {
        body = (
            <p className='CallsPage__empty'>
                <FormattedMessage
                    id='huddle.calls.empty'
                    defaultMessage='No calls yet. Start one from the headphones button in a channel header.'
                />
            </p>
        );
    } else if (calls) {
        body = (
            <>
                {ongoing.length > 0 && (
                    <section>
                        <h3 className='CallsPage__section'>
                            <FormattedMessage
                                id='huddle.calls.ongoing'
                                defaultMessage='Happening now'
                            />
                        </h3>
                        <ul className='CallsPage__list'>
                            {ongoing.map((c) => (
                                <CallRow
                                    key={c.huddle.id}
                                    call={c}
                                    live={true}
                                />
                            ))}
                        </ul>
                    </section>
                )}
                {past.length > 0 && (
                    <section>
                        <h3 className='CallsPage__section'>
                            <FormattedMessage
                                id='huddle.calls.recent'
                                defaultMessage='Recent'
                            />
                        </h3>
                        <ul className='CallsPage__list'>
                            {past.map((c) => (
                                <CallRow
                                    key={c.huddle.id}
                                    call={c}
                                    live={false}
                                />
                            ))}
                        </ul>
                    </section>
                )}
            </>
        );
    }

    return (
        <div
            id='app-content'
            className='CallsPage app__content'
        >
            <Header
                level={2}
                className='CallsPage__header'
                heading={
                    <FormattedMessage
                        id='huddle.sidebar_link'
                        defaultMessage='Calls'
                    />
                }
                subtitle={
                    <FormattedMessage
                        id='huddle.calls.subtitle'
                        defaultMessage='Calls in your channels and direct messages'
                    />
                }
            />
            <div className='CallsPage__body'>{body}</div>
        </div>
    );
}
