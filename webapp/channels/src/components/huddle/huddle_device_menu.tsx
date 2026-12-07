// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {useIntl} from 'react-intl';

import {CheckIcon} from '@orlu/compass-icons/components';

import * as Menu from 'components/menu';

import {useHuddleController} from './huddle_controller';

export const canPickSpeaker = typeof HTMLMediaElement !== 'undefined' && 'setSinkId' in HTMLMediaElement.prototype;

type Props = {

    // audioinput: the chevron half of the mic split button. audiooutput: a standalone speaker button.
    kind: 'audioinput' | 'audiooutput';
};

export default function HuddleDeviceMenu({kind}: Props) {
    const {formatMessage} = useIntl();
    const {micDeviceId, speakerDeviceId, setMicDevice, setSpeakerDevice} = useHuddleController();
    const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);

    const isMic = kind === 'audioinput';
    const selected = isMic ? micDeviceId : speakerDeviceId;
    const pick = isMic ? setMicDevice : setSpeakerDevice;
    const label = isMic ? formatMessage({id: 'huddle.devices.mic_settings', defaultMessage: 'Choose microphone'}) : formatMessage({id: 'huddle.devices.speaker_settings', defaultMessage: 'Choose speaker'});
    const title = isMic ? formatMessage({id: 'huddle.devices.mic', defaultMessage: 'Microphone'}) : formatMessage({id: 'huddle.devices.speaker', defaultMessage: 'Speaker'});
    const defaultLabel = formatMessage({id: 'huddle.devices.default', defaultMessage: 'System default'});

    // "default"/"communications" are Chrome's aliases for the system default, which the first item already covers.
    const items = [
        {deviceId: '', label: defaultLabel},
        ...devices.
            filter((d) => d.kind === kind && d.deviceId && d.deviceId !== 'default' && d.deviceId !== 'communications').
            map((d, i) => ({deviceId: d.deviceId, label: d.label || `${title} ${i + 1}`})),
    ];

    return (
        <Menu.Container
            menuButton={{
                id: isMic ? 'huddleMicDeviceButton' : 'huddleSpeakerDeviceButton',
                class: isMic ? 'btn btn-icon HuddleControl HuddleControl--chevron' : 'btn btn-icon HuddleControl',
                'aria-label': label,
                children: <i className={isMic ? 'icon icon-chevron-up' : 'icon icon-headphones'}/>,
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: isMic ? 'huddleMicDeviceMenu' : 'huddleSpeakerDeviceMenu',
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
            <Menu.Title>{title}</Menu.Title>
            {items.map((d) => (
                <Menu.Item
                    key={d.deviceId}
                    id={`huddleDevice-${kind}-${d.deviceId || 'default'}`}
                    role='menuitemradio'
                    aria-checked={selected === d.deviceId}
                    forceCloseOnSelect={true}
                    labels={<span>{d.label}</span>}
                    trailingElements={selected === d.deviceId ? <CheckIcon size={16}/> : null}
                    onClick={() => pick(d.deviceId)}
                />
            ))}
        </Menu.Container>
    );
}
