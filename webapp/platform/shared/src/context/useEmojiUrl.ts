// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import React from 'react';

import type {Emoji} from '@orlu/types/emojis';

import {SharedContext} from './context';

export function useEmojiUrl(emoji?: Emoji) {
    const context = React.useContext(SharedContext);

    return context.useEmojiUrl(emoji);
}
