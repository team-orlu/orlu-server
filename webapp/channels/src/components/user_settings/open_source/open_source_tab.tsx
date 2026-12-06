// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import ExternalLink from 'components/external_link';
import LoadingScreen from 'components/loading_screen';

import SettingDesktopHeader from '../headers/setting_desktop_header';
import SettingMobileHeader from '../headers/setting_mobile_header';

import './open_source_tab.scss';

type Notice = {name: string; version: string; license: string; homepage: string; text: string};
type NoticesFile = {
    sourceUrl: string;
    licenses: Array<{id: string; text: string}>;
    sections: Array<{id: string; packages: Notice[]}>;
};

type Props = {
    collapseModal: () => void;
    closeModal?: () => void;
};

function Expandable({title, text, children}: {title: React.ReactNode; text: string; children?: React.ReactNode}) {
    const [open, setOpen] = useState(false);
    return (
        <div className='openSourceItem'>
            <button
                type='button'
                className='openSourceToggle'
                aria-expanded={open}
                onClick={() => setOpen(!open)}
            >
                {title}
            </button>
            {children}
            {open && (
                <pre className='openSourceText'>
                    {text.trim() || (
                        <FormattedMessage
                            id='user.settings.openSource.noLicenseText'
                            defaultMessage='License text not included in the package.'
                        />
                    )}
                </pre>
            )}
        </div>
    );
}

export default function OpenSourceTab({collapseModal, closeModal = () => {}}: Props) {
    const {formatMessage} = useIntl();
    const [notices, setNotices] = useState<NoticesFile>();
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        // Loaded lazily so the ~700KB file stays out of the main bundle.
        import('./notices.json').then((m) => setNotices(m.default as NoticesFile)).catch(() => setFailed(true));
    }, []);

    const title = formatMessage({id: 'user.settings.openSource.title', defaultMessage: 'Open Source'});
    const licenseTitles: Record<string, string> = {
        server: formatMessage({id: 'user.settings.openSource.license.server', defaultMessage: 'Server license (AGPL v3)'}),
        enterprise: formatMessage({id: 'user.settings.openSource.license.enterprise', defaultMessage: 'Enterprise license'}),
        apps: formatMessage({id: 'user.settings.openSource.license.apps', defaultMessage: 'App license (Apache 2.0)'}),
        desktop: formatMessage({id: 'user.settings.openSource.license.desktop', defaultMessage: 'Desktop app license'}),
    };
    const sectionTitles: Record<string, string> = {
        web: formatMessage({id: 'user.settings.openSource.section.web', defaultMessage: 'Web app'}),
        server: formatMessage({id: 'user.settings.openSource.section.server', defaultMessage: 'Server'}),
        desktop: formatMessage({id: 'user.settings.openSource.section.desktop', defaultMessage: 'Desktop app'}),
    };

    const placeholder = failed ? (
        <p className='openSourceNotice'>
            <FormattedMessage
                id='user.settings.openSource.loadError'
                defaultMessage="Couldn't load the open source list. Reload the page and try again."
            />
        </p>
    ) : <LoadingScreen/>;

    return (
        <div
            id='openSourceSettings'
            aria-labelledby='open_sourceButton'
            role='tabpanel'
        >
            <SettingMobileHeader
                closeModal={closeModal}
                collapseModal={collapseModal}
                text={title}
            />
            <div className='user-settings openSourceTab'>
                <SettingDesktopHeader text={title}/>
                <div className='divider-dark first'/>
                {notices ? (
                    <>
                        <p className='openSourceNotice'>
                            <FormattedMessage
                                id='user.settings.openSource.notice.base'
                                defaultMessage='Orlu is based on Mattermost (Copyright (c) 2015-present Mattermost, Inc.) and has been modified by BeginBuddy, Inc.'
                            />
                        </p>
                        <p className='openSourceNotice'>
                            <FormattedMessage
                                id='user.settings.openSource.notice.license'
                                defaultMessage='The Orlu server is licensed under the AGPL v3, with some parts under the Apache License 2.0. The web, desktop and mobile apps are licensed under the Apache License 2.0.'
                            />
                        </p>
                        <p className='openSourceNotice'>
                            <FormattedMessage
                                id='user.settings.openSource.notice.enterprise'
                                defaultMessage='The server source includes code under the Mattermost Source Available License in the enterprise folder.'
                            />
                        </p>
                        <p className='openSourceNotice'>
                            <FormattedMessage
                                id='user.settings.openSource.notice.desktop'
                                defaultMessage='Parts of the desktop app: Copyright (c) 2015-2016 Yuya Ochiai'
                            />
                        </p>
                        <p className='openSourceNotice'>
                            <ExternalLink href={notices.sourceUrl}>
                                <FormattedMessage
                                    id='user.settings.openSource.sourceCode'
                                    defaultMessage='Source code'
                                />
                            </ExternalLink>
                        </p>
                        {notices.licenses.map((l) => (
                            <Expandable
                                key={l.id}
                                title={licenseTitles[l.id] ?? l.id}
                                text={l.text}
                            />
                        ))}
                        {notices.sections.map((s) => (
                            <div
                                key={s.id}
                                className='openSourceSection'
                            >
                                <h4>{sectionTitles[s.id] ?? s.id}</h4>
                                {s.packages.map((p) => (
                                    <Expandable
                                        key={`${p.name}@${p.version}`}
                                        title={`${p.name} ${p.version} · ${p.license}`}
                                        text={p.text}
                                    >
                                        {p.homepage && (
                                            <ExternalLink
                                                className='openSourceHomepage'
                                                href={p.homepage}
                                            >
                                                {p.homepage}
                                            </ExternalLink>
                                        )}
                                    </Expandable>
                                ))}
                            </div>
                        ))}
                    </>
                ) : placeholder}
            </div>
        </div>
    );
}
