// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import type {Team} from '@orlu/types/teams';

import {Client4} from '@orlu/redux/client';

// shortcut: only the first 200 teams, add paging when a server has more.
// `failed` lets the caller say the list could not be loaded instead of showing an empty picker.
export default function useAllTeams(): {teams: Team[]; failed: boolean} {
    const [teams, setTeams] = useState<Team[]>([]);
    const [failed, setFailed] = useState(false);
    useEffect(() => {
        let cancelled = false;
        Client4.getTeams(0, 200).then((result) => {
            if (!cancelled) {
                setTeams(Array.isArray(result) ? result : result.teams);
            }
        }).catch(() => {
            if (!cancelled) {
                setFailed(true);
            }
        });
        return () => {
            cancelled = true;
        };
    }, []);
    return {teams, failed};
}
