// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

func TestClientSelfServiceAccountDeletion(t *testing.T) {
	const setting = "EnableSelfServiceAccountDeletion"
	cfg := &model.Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.EnableAPIUserDeletion = true
	require.Equal(t, "false", GenerateClientConfig(cfg, "", nil)[setting])
	require.NoError(t, json.Unmarshal([]byte(`{"ServiceSettings":{"EnableSelfServiceAccountDeletion":true,"EnableAPIUserDeletion":false}}`), cfg))
	require.Equal(t, "true", GenerateClientConfig(cfg, "", nil)[setting])
}
