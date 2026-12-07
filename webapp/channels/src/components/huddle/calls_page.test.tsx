// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {distinctUserIds, durationMinutes} from './calls_page';

const visit = (userId: string) => ({huddle_id: 'h1', user_id: userId, join_at: 1, leave_at: 2, last_seen_at: 0, muted: false, tracks: {}});

describe('calls_page helpers', () => {
    test('lists each person once in join order', () => {
        const call = {huddle: {id: 'h1', channel_id: 'c1', team_id: 't1', creator_id: 'a', post_id: '', create_at: 1, end_at: 2}, participants: [visit('a'), visit('b'), visit('a')]};
        expect(distinctUserIds(call)).toEqual(['a', 'b']);
    });

    test('rounds durations to at least a minute', () => {
        expect(durationMinutes(5_000)).toBe(1);
        expect(durationMinutes(65 * 60_000)).toBe(65);
    });
});
