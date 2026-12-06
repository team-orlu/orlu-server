// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package healthcheck

import "testing"

func TestMemoryStore(t *testing.T) {
	t.Parallel()

	TestFindingStore(t, "user-1", func(*testing.T) FindingStore {
		return NewMemoryStore()
	})
}
