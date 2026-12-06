// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package commands

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
)

type Command = cobra.Command

func Run(args []string) error {
	RootCmd.SetArgs(args)
	return RootCmd.Execute()
}

var RootCmd = &cobra.Command{
	Use:   "orlu",
	Short: "Open source, self-hosted Slack-alternative",
	Long:  `orlu offers workplace messaging across web, PC and phones with archiving, search and integration with your existing systems.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		checkForRootUser()
	},
}

func init() {
	RootCmd.PersistentFlags().StringP("config", "c", "", "Configuration file to use.")
}

// checkForRootUser logs a warning if the process is running as root
func checkForRootUser() {
	if os.Geteuid() == 0 {
		mlog.Warn("Running orlu as root is not recommended. Please use a non-root user.")
	}
}
