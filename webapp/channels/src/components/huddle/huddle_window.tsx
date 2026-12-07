// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useEffect, useState} from 'react';
import ReactDOM from 'react-dom';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import type {HuddleParticipant} from '@orlu/types/huddles';

import {getChannel} from '@orlu/redux/selectors/entities/channels';
import {getUser} from '@orlu/redux/selectors/entities/users';

import {selectPostById} from 'actions/views/rhs';
import {getHuddleForChannel, getHuddleParticipants, getMyHuddle} from 'selectors/huddles';

import Avatar from 'components/widgets/users/avatar';

import {getDisplayNameByUser, imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {Elapsed} from './huddle_bar';
import {isMuteShortcut, useHuddleController} from './huddle_controller';
import {SharedScreen} from './huddle_screen_view';

const EMPTY: HuddleParticipant[] = [];

// The window is a blank page of the same origin: give it the app's styles. Rules added through CSSOM (the theme)
// are not in a <style>'s text, so they are copied as serialized rules.
function copyStyles(doc: Document) {
    doc.head.replaceChildren();
    document.querySelectorAll<HTMLLinkElement | HTMLStyleElement>('link[rel="stylesheet"], style').forEach((node) => {
        if (node instanceof HTMLLinkElement) {
            const link = doc.createElement('link');
            link.rel = 'stylesheet';
            link.href = node.href;
            doc.head.appendChild(link);
            return;
        }
        const style = doc.createElement('style');
        try {
            style.textContent = [...(node.sheet?.cssRules ?? [])].map((r) => r.cssText).join('\n');
        } catch {
            style.textContent = node.textContent;
        }
        doc.head.appendChild(style);
    });
    doc.documentElement.className = document.documentElement.className;
    doc.documentElement.style.cssText = document.documentElement.style.cssText;
}

function ParticipantTile({participant, speaking}: {participant: HuddleParticipant; speaking?: boolean}) {
    const {formatMessage} = useIntl();
    const user = useSelector((state: GlobalState) => getUser(state, participant.user_id));
    const name = useSelector((state: GlobalState) => getDisplayNameByUser(state, user));
    return (
        <div
            className={classNames('HuddleWindow__tile', {'HuddleWindow__tile--speaking': speaking})}
            data-testid={`huddleTile-${participant.user_id}`}
        >
            <Avatar
                size='xxl'
                url={imageURLForUser(participant.user_id, user?.last_picture_update)}
                username={user?.username}
            />
            <span
                className='HuddleWindow__name'
                title={name}
            >
                {participant.muted && (
                    <i
                        role='img'
                        className='icon icon-microphone-off'
                        aria-label={formatMessage({id: 'huddle.muted', defaultMessage: 'Muted'})}
                    />
                )}
                {name}
            </span>
        </div>
    );
}

function HuddleWindowContent({target}: {target: Window}) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const {leave, toggleMute, muted, speaking, failed, detached, sharing, toggleScreenShare, screens} = useHuddleController();
    const mine = useSelector(getMyHuddle);
    const channel = useSelector((state: GlobalState) => (mine ? getChannel(state, mine.channelId) : undefined));
    const huddle = useSelector((state: GlobalState) => (mine ? getHuddleForChannel(state, mine.channelId) : undefined));
    const participants = useSelector((state: GlobalState) => (mine ? getHuddleParticipants(state, mine.huddleId) : EMPTY));
    const screenEntries = Object.entries(screens);
    const noMedia = failed || detached;

    useEffect(() => {
        target.document.title = formatMessage({id: 'huddle.window_title', defaultMessage: 'Huddle: {channel}'}, {channel: channel?.display_name ?? ''});
    }, [target, channel?.display_name, formatMessage]);

    // The mute shortcut works while this window has focus too.
    useEffect(() => {
        const onKeyDown = (e: KeyboardEvent) => {
            if (isMuteShortcut(e)) {
                e.preventDefault();
                toggleMute();
            }
        };
        target.addEventListener('keydown', onKeyDown);
        return () => target.removeEventListener('keydown', onKeyDown);
    }, [target, toggleMute]);

    const muteLabel = muted ? formatMessage({id: 'huddle.unmute', defaultMessage: 'Unmute'}) : formatMessage({id: 'huddle.mute', defaultMessage: 'Mute'});
    const shareLabel = sharing ? formatMessage({id: 'huddle.stop_screen_share', defaultMessage: 'Stop sharing'}) : formatMessage({id: 'huddle.screen_share', defaultMessage: 'Share screen'});
    const threadLabel = formatMessage({id: 'huddle.open_thread', defaultMessage: 'Open thread'});
    const leaveLabel = formatMessage({id: 'huddle.leave', defaultMessage: 'Leave huddle'});

    return (
        <div
            className='HuddleWindow__inner'
            role='region'
            aria-label={formatMessage({id: 'huddle.bar', defaultMessage: 'Huddle'})}
        >
            <header className='HuddleWindow__header'>
                <i
                    aria-hidden='true'
                    className='icon icon-headphones'
                />
                <span className='HuddleWindow__channel'>
                    <FormattedMessage
                        id='huddle.title'
                        defaultMessage='Huddle in {channel}'
                        values={{channel: channel?.display_name ?? ''}}
                    />
                </span>
                <span className='HuddleWindow__count'>
                    <FormattedMessage
                        id='huddle.participant_count'
                        defaultMessage='{count, plural, one {# participant} other {# participants}}'
                        values={{count: participants.length}}
                    />
                </span>
                {huddle?.create_at ? <Elapsed since={huddle.create_at}/> : null}
            </header>
            <main className={classNames('HuddleWindow__stage', {'HuddleWindow__stage--screen': screenEntries.length > 0})}>
                {screenEntries.length ? screenEntries.map(([userId, stream]) => (
                    <SharedScreen
                        key={userId}
                        userId={userId}
                        stream={stream}
                        inWindow={true}
                    />
                )) : participants.map((p) => (
                    <ParticipantTile
                        key={p.user_id}
                        participant={p}
                        speaking={speaking[p.user_id]}
                    />
                ))}
            </main>
            {screenEntries.length > 0 && (
                <div className='HuddleWindow__strip'>
                    {participants.map((p) => (
                        <ParticipantTile
                            key={p.user_id}
                            participant={p}
                            speaking={speaking[p.user_id]}
                        />
                    ))}
                </div>
            )}
            <footer className='HuddleWindow__controls'>
                <div className='HuddleWindow__actions'>
                    <button
                        className={classNames('btn btn-icon HuddleControl', {'HuddleControl--on': !muted})}
                        aria-label={muteLabel}
                        aria-pressed={muted}
                        title={muteLabel}
                        disabled={noMedia}
                        onClick={toggleMute}
                    >
                        <i className={muted ? 'icon icon-microphone-off' : 'icon icon-microphone'}/>
                    </button>
                    {Boolean(navigator.mediaDevices?.getDisplayMedia) && (
                        <button
                            className={classNames('btn btn-icon HuddleControl', {'HuddleControl--on': sharing})}
                            aria-label={shareLabel}
                            aria-pressed={sharing}
                            title={shareLabel}
                            disabled={noMedia}
                            onClick={toggleScreenShare}
                        >
                            <i className={sharing ? 'icon icon-monitor-off' : 'icon icon-monitor-share'}/>
                        </button>
                    )}
                    {huddle?.post_id && (
                        <button
                            className='btn btn-icon HuddleControl'
                            aria-label={threadLabel}
                            title={threadLabel}
                            onClick={() => {
                                dispatch(selectPostById(huddle.post_id));
                                window.focus();
                            }}
                        >
                            <i className='icon icon-message-text-outline'/>
                        </button>
                    )}
                </div>
                <button
                    className='btn btn-danger HuddleLeave'
                    aria-label={leaveLabel}
                    title={leaveLabel}
                    onClick={leave}
                >
                    <FormattedMessage
                        id='huddle.leave_short'
                        defaultMessage='Leave'
                    />
                </button>
            </footer>
        </div>
    );
}

// Renders the huddle into its own window. The window has no app of its own: this tree lives in the main window,
// so it shares the store, the media session and the streams.
export default function HuddleWindow({target}: {target: Window}) {
    const [container, setContainer] = useState<HTMLElement | null>(null);

    useEffect(() => {
        const doc = target.document;
        copyStyles(doc);
        doc.body.className = `${document.body.className} HuddleWindowBody`;
        const root = doc.createElement('div');
        root.className = 'HuddleWindow';
        doc.body.replaceChildren(root);
        setContainer(root);
        return () => setContainer(null);
    }, [target]);

    return container ? ReactDOM.createPortal(<HuddleWindowContent target={target}/>, container) : null;
}
