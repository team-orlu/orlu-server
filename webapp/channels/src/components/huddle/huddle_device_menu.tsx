// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {CheckIcon} from '@orlu/compass-icons/components';

import * as Menu from 'components/menu';

import {useHuddleController} from './huddle_controller';

const canPickSpeaker = typeof HTMLMediaElement !== 'undefined' && 'setSinkId' in HTMLMediaElement.prototype;

export default function HuddleDeviceMenu() {
    const {formatMessage} = useIntl();
    const {micDeviceId, speakerDeviceId, setMicDevice, setSpeakerDevice} = useHuddleController();
    const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);

    const label = formatMessage({id: 'huddle.devices', defaultMessage: 'Audio settings'});
    const defaultLabel = formatMessage({id: 'huddle.devices.default', defaultMessage: 'System default'});

    // "default"/"communications" are Chrome's aliases for the system default, which the first item already covers.
    const list = (kind: MediaDeviceKind) => devices.filter((d) => d.kind === kind && d.deviceId && d.deviceId !== 'default' && d.deviceId !== 'communications');

    const items = (kind: MediaDeviceKind, selected: string, pick: (id: string) => void) => [
        {deviceId: '', label: defaultLabel},
        ...list(kind).map((d, i) => ({deviceId: d.deviceId, label: d.label || `${kind} ${i + 1}`})),
    ].map((d) => (
        <Menu.Item
            key={`${kind}-${d.deviceId}`}
            id={`huddleDevice-${kind}-${d.deviceId || 'default'}`}
            role='menuitemradio'
            aria-checked={selected === d.deviceId}
            forceCloseOnSelect={true}
            labels={<span>{d.label}</span>}
            trailingElements={selected === d.deviceId ? <CheckIcon size={16}/> : null}
            onClick={() => pick(d.deviceId)}
        />
    ));

    return (
        <Menu.Container
            menuButton={{
                id: 'huddleDeviceButton',
                class: 'btn btn-icon HuddleControl HuddleControl--chevron',
                'aria-label': label,
                children: <i className='icon icon-chevron-up'/>,
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: 'huddleDeviceMenu',
                'aria-label': label,
                maxWidth: '320px',
                onToggle: (open) => {
                    if (open) {
                        navigator.mediaDevices?.enumerateDevices().then(setDevices).catch(() => setDevices([]));
                    }
                },
            }}
            anchorOrigin={{vertical: 'top', horizontal: 'left'}}
            transformOrigin={{vertical: 'bottom', horizontal: 'left'}}
        >
            <Menu.Title>
                <FormattedMessage
                    id='huddle.devices.mic'
                    defaultMessage='Microphone'
                />
            </Menu.Title>
            {items('audioinput', micDeviceId, setMicDevice)}
            {canPickSpeaker && <Menu.Separator/>}
            {canPickSpeaker && (
                <Menu.Title>
                    <FormattedMessage
                        id='huddle.devices.speaker'
                        defaultMessage='Speaker'
                    />
                </Menu.Title>
            )}
            {canPickSpeaker && items('audiooutput', speakerDeviceId, setSpeakerDevice)}
        </Menu.Container>
    );
}
