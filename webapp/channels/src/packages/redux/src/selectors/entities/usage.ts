// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {CloudUsage} from '@orlu/types/cloud';
import type {GlobalState} from '@orlu/types/store';

export function getUsage(state: GlobalState): CloudUsage {
    return state.entities.usage;
}
