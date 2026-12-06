// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package sqlstore

import (
	"testing"

	"github.com/team-orlu/orlu-server/server/channels/store/storetest"
)

func TestPostPersistentNotificationStore(t *testing.T) {
	StoreTestWithSqlStore(t, storetest.TestPostPersistentNotificationStore)
}
