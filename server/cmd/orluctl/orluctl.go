// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package main

import (
	"os"

	_ "go.uber.org/mock/mockgen/model"

	"github.com/team-orlu/orlu-server/server/cmd/orluctl/commands"
)

func main() {
	if err := commands.Run(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}
