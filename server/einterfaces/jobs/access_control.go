// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package jobs

import (
	"github.com/team-orlu/orlu-server/server/public/model"
)

type AccessControlSyncJobInterface interface {
	MakeWorker() model.Worker
	MakeScheduler() Scheduler
}
