// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {ServerChannel} from '@orlu/types/channels';

import {updateMessageCount} from './message_counts';

describe('reducers.entities.channels', () => {
    describe('updateMessageCounts', () => {
        it('root and total should be different if there are threads', () => {
            const state = {
                myid: {
                    total: 0,
                    root: 0,
                },
            };
            const channel = {
                id: 'myid',
                total_msg_count_root: 1,
                total_msg_count: 5,
            };
            const results = updateMessageCount(state, channel as ServerChannel);
            expect(results.myid.root).toBe(1);
            expect(results.myid.total).toBe(5);
        });
    });
});
