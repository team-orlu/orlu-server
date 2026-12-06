// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package sqlstore

import (
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
)

var enableFullyParallelTests bool

func InitTest(logger mlog.LoggerIFace, parallelism int) {
	enableFullyParallelTests = parallelism > 1
	initStores(logger, parallelism)
}

func TearDownTest() {
	tearDownStores()
}
