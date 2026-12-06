// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import {Settings} from 'luxon';
import {useEffect} from 'react';
import {useSelector} from 'react-redux';

import {getCurrentTimezone} from '@orlu/redux/selectors/entities/timezone';

import {getCurrentLocale} from 'selectors/i18n';

export default function LuxonController() {
    const locale = useSelector(getCurrentLocale);

    useEffect(() => {
        Settings.defaultLocale = locale;
    }, [locale]);

    const tz = useSelector(getCurrentTimezone);
    useEffect(() => {
        Settings.defaultZone = tz ?? 'system';
    }, [tz]);

    return null;
}
