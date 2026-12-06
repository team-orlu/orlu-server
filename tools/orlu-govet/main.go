// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package main

import (
	"github.com/team-orlu/orlu-server/tools/orlu-govet/apiAuditLogs"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/concurrentIndex"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/configtelemetry"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/emptyInterface"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/emptyStrCmp"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/equalLenAsserts"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/errorAssertions"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/errorVars"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/errorVarsName"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/immut"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/inconsistentReceiverName"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/license"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/mlogFieldNaming"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/mutexLock"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/noSelectStar"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/openApiSync"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/pointerToSlice"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/rawSql"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/requestCtxNaming"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/sortSlices"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/structuredLogging"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/tFatal"
	"github.com/team-orlu/orlu-server/tools/orlu-govet/wraperrors"
	"golang.org/x/tools/go/analysis/unitchecker"
)

func main() {
	unitchecker.Main(
		license.Analyzer,
		license.EEAnalyzer,
		structuredLogging.Analyzer,
		mlogFieldNaming.Analyzer,
		// appErrorWhere.Analyzer,
		tFatal.Analyzer,
		equalLenAsserts.Analyzer,
		openApiSync.Analyzer,
		rawSql.Analyzer,
		inconsistentReceiverName.Analyzer,
		apiAuditLogs.Analyzer,
		immut.Analyzer,
		emptyInterface.Analyzer,
		emptyStrCmp.Analyzer,
		configtelemetry.Analyzer,
		errorAssertions.Analyzer,
		errorVarsName.Analyzer,
		errorVars.Analyzer,
		pointerToSlice.Analyzer,
		mutexLock.Analyzer,
		wraperrors.Analyzer,
		noSelectStar.Analyzer,
		requestCtxNaming.Analyzer,
		concurrentIndex.Analyzer,
		sortSlices.Analyzer,
	)
}
