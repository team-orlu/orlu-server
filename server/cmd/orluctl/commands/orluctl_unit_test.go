// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

//go:build unit

package commands

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

func TestOrluctlUnitSuite(t *testing.T) {
	suite.Run(t, new(OrluctlUnitTestSuite))
}
