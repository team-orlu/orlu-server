// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package einterfaces

import (
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
	saml2 "github.com/team-orlu/orlu-server/server/third_party/gosaml2"
)

type SamlInterface interface {
	ConfigureSP(rctx request.CTX) error
	BuildRequest(rctx request.CTX, relayState string) (*model.SamlAuthRequest, *model.AppError)
	DoLogin(rctx request.CTX, encodedXML string, relayState map[string]string) (*model.User, *saml2.AssertionInfo, *model.AppError)
	GetMetadata(rctx request.CTX) (string, *model.AppError)
	CheckProviderAttributes(rctx request.CTX, SS *model.SamlSettings, ouser *model.User, patch *model.UserPatch) string
}
