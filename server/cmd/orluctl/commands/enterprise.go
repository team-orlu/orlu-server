// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

//go:build enterprise

// This file is needed to ensure the enterprise code get complied
// when running tests.

package commands

import (
	// Enterprise Deps
	_ "github.com/elastic/go-elasticsearch/v8"
	_ "github.com/gorilla/handlers"
	_ "github.com/hako/durafmt"
	_ "github.com/hashicorp/memberlist"
	_ "github.com/prometheus/client_golang/prometheus"
	_ "github.com/prometheus/client_golang/prometheus/collectors"
	_ "github.com/prometheus/client_golang/prometheus/promhttp"
	_ "github.com/team-orlu/orlu-server/server/channels/utils/testutils"
	_ "github.com/team-orlu/orlu-server/server/enterprise"
	_ "github.com/team-orlu/orlu-server/server/public/third_party/ldap"
	_ "github.com/team-orlu/orlu-server/server/third_party/gosaml2"
	_ "github.com/team-orlu/orlu-server/server/third_party/rsc/qr"
	_ "github.com/tylerb/graceful"
)
