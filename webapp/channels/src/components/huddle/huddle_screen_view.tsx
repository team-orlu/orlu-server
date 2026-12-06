// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import ReactDOM from 'react-dom';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {getUser} from '@orlu/redux/selectors/entities/users';

import {getDisplayNameByUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {useHuddleController} from './huddle_controller';

// inWindow: shown in the huddle window, which has room for the whole screen, so it doesn't collapse.
export function SharedScreen({userId, stream, inWindow}: {userId: string; stream: MediaStream; inWindow?: boolean}) {
    const {formatMessage} = useIntl();
    const name = useSelector((state: GlobalState) => getDisplayNameByUser(state, getUser(state, userId)));
    const videoRef = useRef<HTMLVideoElement>(null);
    const [collapsed, setCollapsed] = useState(false);

    useEffect(() => {
        if (videoRef.current) {
            videoRef.current.srcObject = stream;
        }
    }, [stream, collapsed]);

    const title = formatMessage({id: 'huddle.screen_of', defaultMessage: '{name}\'s screen'}, {name});
    const collapseLabel = collapsed ? formatMessage({id: 'huddle.screen_expand', defaultMessage: 'Show screen'}) : formatMessage({id: 'huddle.screen_collapse', defaultMessage: 'Hide screen'});
    const fullscreenLabel = formatMessage({id: 'huddle.screen_fullscreen', defaultMessage: 'Full screen'});

    return (
        <section
            className='HuddleScreen'
            aria-label={title}
            data-testid={`huddleScreen-${userId}`}
        >
            <div className='HuddleScreen__header'>
                <i
                    aria-hidden='true'
                    className='icon icon-monitor-share'
                />
                <span className='HuddleScreen__title'>{title}</span>
                {!collapsed && (
                    <button
                        className='btn btn-icon btn-xs'
                        aria-label={fullscreenLabel}
                        title={fullscreenLabel}
                        onClick={() => videoRef.current?.requestFullscreen?.().catch(() => undefined)}
                    >
                        <i className='icon icon-arrow-expand'/>
                    </button>
                )}
                {!inWindow && (
                    <button
                        className='btn btn-icon btn-xs'
                        aria-label={collapseLabel}
                        aria-expanded={!collapsed}
                        title={collapseLabel}
                        onClick={() => setCollapsed(!collapsed)}
                    >
                        <i className={collapsed ? 'icon icon-chevron-up' : 'icon icon-chevron-down'}/>
                    </button>
                )}
            </div>
            {!collapsed && (
                <video
                    ref={videoRef}
                    className='HuddleScreen__video'
                    autoPlay={true}
                    playsInline={true}
                    muted={true}
                />
            )}
        </section>
    );
}

// Floats over the app so the shared screen stays in view while moving between channels.
export default function HuddleScreenView() {
    const {screens} = useHuddleController();
    const entries = Object.entries(screens);
    if (!entries.length) {
        return null;
    }
    return ReactDOM.createPortal(
        <div className='HuddleScreenView'>
            {entries.map(([userId, stream]) => (
                <SharedScreen
                    key={userId}
                    userId={userId}
                    stream={stream}
                />
            ))}
        </div>,
        document.body,
    );
}
