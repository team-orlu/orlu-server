// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import type {Team} from '@orlu/types/teams';

import {Client4} from '@orlu/redux/client';

// shortcut: only the first 200 teams, add paging when a server has more.
export default function useAllTeams(): Team[] {
    const [teams, setTeams] = useState<Team[]>([]);
    useEffect(() => {
        let cancelled = false;
        Client4.getTeams(0, 200).then((result) => {
            if (!cancelled) {
                setTeams(Array.isArray(result) ? result : result.teams);
            }
        }).catch(() => {});
        return () => {
            cancelled = true;
        };
    }, []);
    return teams;
}
