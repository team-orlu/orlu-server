// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Team} from '@orlu/types/teams';

type Props = {
    teams: Team[];
    selected: string[];
    onChange: (teamIds: string[]) => void;
};

// One checkbox per team; used for the install modal and the detail screen.
export default function TeamCheckboxes({teams, selected, onChange}: Props) {
    return (
        <>
            {teams.map((team) => (
                <div
                    key={team.id}
                    className='checkbox'
                >
                    <label>
                        <input
                            type='checkbox'
                            checked={selected.includes(team.id)}
                            onChange={(e) => onChange(e.target.checked ? [...selected, team.id] : selected.filter((id) => id !== team.id))}
                        />
                        {team.display_name}
                    </label>
                </div>
            ))}
        </>
    );
}
