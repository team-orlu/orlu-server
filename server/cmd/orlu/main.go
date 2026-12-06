// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package main

import (
	"os"

	"github.com/team-orlu/orlu-server/server/cmd/orlu/commands"
	// Import and register app layer slash commands
	_ "github.com/team-orlu/orlu-server/server/channels/app/slashcommands"
	// Plugins
	_ "github.com/team-orlu/orlu-server/server/channels/app/oauthproviders/gitlab"

	// Enterprise Imports
	_ "github.com/team-orlu/orlu-server/server/enterprise"
)

func main() {
	if err := commands.Run(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}
