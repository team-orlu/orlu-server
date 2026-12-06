// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package mobile_session_metadata

import (
	"github.com/team-orlu/orlu-server/server/channels/jobs"
	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/einterfaces"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
)

func MakeWorker(jobServer *jobs.JobServer, store store.Store, getMetrics func() einterfaces.MetricsInterface) *jobs.SimpleWorker {
	const workerName = "MobileSessionMetadata"

	isEnabled := func(cfg *model.Config) bool {
		return *cfg.MetricsSettings.EnableClientMetrics
	}
	execute := func(logger mlog.LoggerIFace, job *model.Job) error {
		defer jobServer.HandleJobPanic(logger, job)

		metrics := getMetrics()
		if metrics == nil {
			return nil
		}

		versions, err := store.Session().GetMobileSessionMetadata()
		if err != nil {
			return err
		}

		metrics.ClearMobileClientSessionMetadata()
		for _, v := range versions {
			metrics.ObserveMobileClientSessionMetadata(v.Version, v.Platform, v.Count, v.NotificationDisabled)
		}

		return nil
	}
	worker := jobs.NewSimpleWorker(workerName, jobServer, execute, isEnabled)
	return worker
}
