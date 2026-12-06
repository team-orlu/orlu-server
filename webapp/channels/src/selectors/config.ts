// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {GlobalState} from '@orlu/types/store';

import {getConfig, getLicense} from '@orlu/redux/selectors/entities/general';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

export function isAnonymousURLEnabled(state: GlobalState): boolean {
    const license = getLicense(state);
    const config = getConfig(state);

    return (
        config.UseAnonymousURLs === 'true' &&
        isMinimumEnterpriseAdvancedLicense(license)
    );
}
