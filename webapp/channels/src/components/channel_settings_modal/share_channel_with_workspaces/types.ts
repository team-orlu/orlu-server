// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {RemoteClusterInfo} from '@orlu/types/shared_channels';

export type WorkspaceWithStatus = RemoteClusterInfo & {pendingSave?: boolean};
