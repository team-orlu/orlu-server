// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/team-orlu/orlu-server/server/platform/shared/healthcheck"
)

func TestBuiltinRegistry(t *testing.T) {
	registry := healthcheck.Builtin()
	require.NoError(t, registry.Validate())

	for _, code := range []string{"PUSH_EMPTY_URL", "PUSH_BAD_SCHEME", "SITE_URL_EMPTY", "SITE_URL_HTTP"} {
		_, ok := registry.Get(code)
		assert.True(t, ok, code)
	}
}

func TestBuiltinRulesOnCloud(t *testing.T) {
	var cloud []string
	for _, rule := range healthcheck.Builtin().Rules() {
		if rule.AppliesTo(healthcheck.Deployment{IsCloud: true}) {
			cloud = append(cloud, rule.Code)
		}
	}

	assert.ElementsMatch(t, []string{"PUSH_EMPTY_URL", "PUSH_BAD_SCHEME"}, cloud)
}
