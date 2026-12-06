// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

//go:build enterprise || sourceavailable

package enterprise

import (
	// Needed to ensure the init() method in the EE gets run
	_ "github.com/team-orlu/orlu-server/server/enterprise/metrics"
	// Needed to ensure the init() method in the EE gets run
	_ "github.com/team-orlu/orlu-server/server/enterprise/elasticsearch"
)
