// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import keyMirror from '@orlu/redux/utils/key_mirror';

export default keyMirror({
    GET_USER_DRAFTS: null,
    CREATE_USER_DRAFT: null,
    DELETE_USER_DRAFT: null,
    UPDATE_USER_DRAFT: null,
    UPSERT_USER_DRAFT: null,

    GET_DRAFTS_FAILURE: null,
    UPSERT_DRAFT_FAILURE: null,
    DELETE_DRAFT_FAILURE: null,
});
