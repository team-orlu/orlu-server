// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package rawSql

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAll(t *testing.T) {
	// The analyzer only runs on the sqlstore package with full path
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, Analyzer, "github.com/team-orlu/orlu-server/server/channels/store/sqlstore")
}
