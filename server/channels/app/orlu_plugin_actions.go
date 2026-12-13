// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

const orluPluginDialogTTL = 30 * time.Minute

// orluPluginOwnsURL reports whether url is the plugin's root_url or a path under it.
// The "/" boundary keeps lookalike hosts such as root_url + ".evil.com" out.
func orluPluginOwnsURL(p *model.OrluPlugin, url string) bool {
	root := p.Manifest.RootURL
	return url == root || strings.HasPrefix(url, root+"/")
}

// orluPluginForAction returns the active plugin whose bot is postAuthorID when url is under that plugin's root_url, otherwise nil.
// Only then may a button or dialog request carry the plugin's signature.
func (a *App) orluPluginForAction(rctx request.CTX, postAuthorID, url string) *model.OrluPlugin {
	if postAuthorID == "" {
		return nil
	}
	p, appErr := a.GetOrluPluginForBot(rctx, postAuthorID)
	if appErr != nil {
		rctx.Logger().Warn("Failed to look up the plugin for an action author", mlog.String("user_id", postAuthorID), mlog.Err(appErr))
		return nil
	}
	if p == nil || !orluPluginActive(p) || !orluPluginOwnsURL(p, url) {
		return nil
	}
	return p
}

// recordOrluPluginDialog stores the real submit URL of a dialog a plugin bot opens and returns the opaque URL the client gets instead.
func (a *App) recordOrluPluginDialog(rctx request.CTX, p *model.OrluPlugin, url string) (string, *model.AppError) {
	d := &model.OrluPluginDialog{PluginId: p.Id, URL: url, ExpireAt: model.GetMillis() + orluPluginDialogTTL.Milliseconds()}
	if err := a.Srv().Store().OrluPlugin().SaveDialog(rctx, d); err != nil {
		return "", orluPluginStoreError("recordOrluPluginDialog", err)
	}
	return model.OrluPluginDialogURLPrefix + d.Id, nil
}

// resolveOrluPluginDialogURL turns an orlu-plugin-dialog:// URL back into the recorded submit URL and its plugin.
// Any other URL is returned unchanged with a nil plugin. An unknown, expired or inactive record is a 400.
func (a *App) resolveOrluPluginDialogURL(rctx request.CTX, url string) (string, *model.OrluPlugin, *model.AppError) {
	id, ok := strings.CutPrefix(url, model.OrluPluginDialogURLPrefix)
	if !ok {
		return url, nil, nil
	}
	invalid := func(details string, err error) *model.AppError {
		return model.NewAppError("resolveOrluPluginDialogURL", "app.orlu_plugin.dialog_invalid.app_error", nil, details, http.StatusBadRequest).Wrap(err)
	}

	d, err := a.Srv().Store().OrluPlugin().GetDialog(rctx, id, model.GetMillis())
	if err != nil {
		var nfErr *store.ErrNotFound
		if errors.As(err, &nfErr) {
			return "", nil, invalid("unknown or expired dialog", err)
		}
		return "", nil, orluPluginStoreError("resolveOrluPluginDialogURL", err)
	}
	p, appErr := a.GetOrluPlugin(rctx, d.PluginId)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return "", nil, invalid("plugin deleted", appErr)
		}
		return "", nil, appErr
	}
	// root_url may have changed since the dialog opened; never sign for a host the plugin no longer owns.
	if !orluPluginActive(p) || !orluPluginOwnsURL(p, d.URL) {
		return "", nil, invalid("plugin inactive or moved", nil)
	}
	return d.URL, p, nil
}
