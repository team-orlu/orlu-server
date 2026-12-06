// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {ChannelCategoryType} from '@orlu/types/channel_categories';

export const CategoryTypes: {[name: string]: ChannelCategoryType} = {
    FAVORITES: 'favorites',
    CHANNELS: 'channels',
    DIRECT_MESSAGES: 'direct_messages',
    CUSTOM: 'custom',
    MANAGED: 'managed',
};

export const ManagedCategoryPropertyGroupName = 'managed_channel_categories';
export const ManagedCategoryPropertyFieldName = 'category_name';
