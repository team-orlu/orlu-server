// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package platform

import (
	"testing"
	"time"

	"github.com/team-orlu/orlu-server/server/public/model"
)

func TestClusterDiscoveryService(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	ds := th.Service.NewClusterDiscoveryService()
	ds.Type = model.CDSTypeApp
	ds.ClusterName = "ClusterA"
	ds.AutoFillHostname()

	ds.Start()
	time.Sleep(2 * time.Second)

	ds.Stop()
	time.Sleep(2 * time.Second)
}
