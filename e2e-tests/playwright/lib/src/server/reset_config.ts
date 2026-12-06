// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {Client4} from '@orlu/client';

import {getAdminClientHealing} from './admin_lockout';
import {resetConfigWith} from './reset_config_with';

/** Re-applies the on-prem config overrides. Pass a logged-in admin client when a lockout may be active. */
export async function resetConfig(adminClient?: Client4) {
    return resetConfigWith(adminClient ?? (await getAdminClientHealing()).adminClient);
}
