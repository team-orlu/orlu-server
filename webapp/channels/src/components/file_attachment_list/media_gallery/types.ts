// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {FileInfo} from '@orlu/types/files';

export type TileKind = 'image' | 'video';

export type ClassifiedFile = {
    file: FileInfo;
    kind: TileKind;
};
