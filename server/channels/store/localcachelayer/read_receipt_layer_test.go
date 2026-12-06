// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package localcachelayer

import (
	"testing"

	"github.com/team-orlu/orlu-server/server/channels/store/storetest"
)

func TestReadReceiptStore(t *testing.T) {
	StoreTestWithSqlStore(t, storetest.TestReadReceiptStore)
}
