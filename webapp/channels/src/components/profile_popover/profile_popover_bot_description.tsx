// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import React from 'react';

import type {UserProfile} from '@orlu/types/users';

type Props = {
    botDescription: UserProfile['bot_description'];
};

const ProfilePopoverBotDescription = ({
    botDescription,
}: Props) => {
    return (
        <p
            className='user-profile-popover__non-heading'
            title={botDescription}
        >
            {botDescription}
        </p>
    );
};

export default ProfilePopoverBotDescription;
