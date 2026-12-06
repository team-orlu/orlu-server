// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package refresh_materialized_views

import (
	"github.com/team-orlu/orlu-server/server/channels/jobs"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
)

const jobName = "RefreshMaterializedViews"

func MakeWorker(jobServer *jobs.JobServer, sqlDriverName string) *jobs.SimpleWorker {
	isEnabled := func(cfg *model.Config) bool {
		return sqlDriverName == model.DatabaseDriverPostgres
	}
	execute := func(logger mlog.LoggerIFace, job *model.Job) error {
		defer jobServer.HandleJobPanic(logger, job)

		if err := jobServer.Store.Post().RefreshPostStats(); err != nil {
			return err
		}

		if err := jobServer.Store.FileInfo().RefreshFileStats(); err != nil {
			return err
		}

		return jobServer.Store.User().RefreshPostStatsForUsers()
	}

	worker := jobs.NewSimpleWorker(jobName, jobServer, execute, isEnabled)
	return worker
}
