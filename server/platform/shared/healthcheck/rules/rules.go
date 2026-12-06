// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

// Package rules registers the built-in health rule catalog; importing it for side effect
// populates healthcheck.Builtin(). Each area package gets one blank import here.
package rules

import (
	_ "github.com/team-orlu/orlu-server/server/platform/shared/healthcheck/rules/notifications"
	_ "github.com/team-orlu/orlu-server/server/platform/shared/healthcheck/rules/platform"
)
