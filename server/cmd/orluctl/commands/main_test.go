// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

//go:build e2e

package commands

import (
	"testing"

	"github.com/team-orlu/orlu-server/server/channels/api4"
	"github.com/team-orlu/orlu-server/server/channels/testlib"
)

func TestMain(m *testing.M) {
	var options = testlib.HelperOptions{
		EnableStore:     true,
		EnableResources: true,
	}

	mainHelper := testlib.NewMainHelperWithOptions(&options)
	api4.SetMainHelper(mainHelper)
	defer mainHelper.Close()

	mainHelper.Main(m)
}
