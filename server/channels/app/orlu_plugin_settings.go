// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"

	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

// orluPluginForSettings returns the plugin, refusing with status a non-empty teamID its bot is not a member of.
// An empty teamID is the server-default layer.
func (a *App) orluPluginForSettings(rctx request.CTX, where, pluginID, teamID string, status int) (*model.OrluPlugin, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, pluginID)
	if appErr != nil || teamID == "" {
		return p, appErr
	}
	member, appErr := a.GetTeamMember(rctx, teamID, p.BotUserId)
	if appErr != nil && appErr.StatusCode != http.StatusNotFound {
		return nil, appErr
	}
	if member == nil || member.DeleteAt != 0 {
		return nil, model.NewAppError(where, "app.orlu_plugin.settings.team_not_added.app_error", nil, "team_id="+teamID, status)
	}
	return p, nil
}

func orluPluginSettingDef(p *model.OrluPlugin, key string) *model.OrluPluginSettingDef {
	i := slices.IndexFunc(p.Manifest.Settings, func(d model.OrluPluginSettingDef) bool { return d.Key == key })
	if i < 0 {
		return nil
	}
	return &p.Manifest.Settings[i]
}

// GetOrluPluginSettingsView returns the values stored at one layer (teamID, or "" for server defaults), without
// inherited values. Secrets show as {"configured": true}; keys no longer in the manifest are left out.
func (a *App) GetOrluPluginSettingsView(rctx request.CTX, pluginID, teamID string) (map[string]any, *model.AppError) {
	p, appErr := a.orluPluginForSettings(rctx, "GetOrluPluginSettingsView", pluginID, teamID, http.StatusBadRequest)
	if appErr != nil {
		return nil, appErr
	}
	stored, err := a.Srv().Store().OrluPlugin().GetSettings(rctx, p.Id, teamID)
	if err != nil {
		return nil, orluPluginStoreError("GetOrluPluginSettingsView", err)
	}
	view := map[string]any{}
	for k, v := range stored {
		switch def := orluPluginSettingDef(p, k); {
		case def == nil:
		case def.Type == "secret":
			view[k] = map[string]any{"configured": true}
		default:
			view[k] = v
		}
	}
	return view, nil
}

// UpdateOrluPluginSettings applies patch to one layer: a value saves, nil (or an empty secret) deletes, a missing key
// stays. The whole patch is checked against the manifest before anything is written. The plugin gets a
// settings_changed event with the changed keys when any stored value actually changed.
func (a *App) UpdateOrluPluginSettings(rctx request.CTX, pluginID, teamID string, patch map[string]*string) *model.AppError {
	p, appErr := a.orluPluginForSettings(rctx, "UpdateOrluPluginSettings", pluginID, teamID, http.StatusBadRequest)
	if appErr != nil {
		return appErr
	}
	stored, err := a.Srv().Store().OrluPlugin().GetSettings(rctx, p.Id, teamID)
	if err != nil {
		return orluPluginStoreError("UpdateOrluPluginSettings", err)
	}

	set := map[string]string{}
	var remove, changed []string
	for k, v := range patch {
		def := orluPluginSettingDef(p, k)
		if def == nil {
			return model.NewAppError("UpdateOrluPluginSettings", "app.orlu_plugin.settings.unknown_key.app_error", map[string]any{"Key": k}, "", http.StatusBadRequest)
		}
		old, exists := stored[k]
		if v == nil || (def.Type == "secret" && *v == "") {
			if exists {
				remove = append(remove, k)
				changed = append(changed, k)
			}
			continue
		}
		// The error text names the key only, so a bad secret never ends up in logs.
		if def.ValidateValue(*v) != nil {
			return model.NewAppError("UpdateOrluPluginSettings", "app.orlu_plugin.settings.invalid_value.app_error", map[string]any{"Key": k}, "", http.StatusBadRequest)
		}
		if !exists || old != *v {
			set[k] = *v
			changed = append(changed, k)
		}
	}
	if len(changed) == 0 {
		return nil
	}

	if err := a.Srv().Store().OrluPlugin().SetSettings(rctx, p.Id, teamID, set, remove); err != nil {
		return orluPluginStoreError("UpdateOrluPluginSettings", err)
	}
	slices.Sort(changed)
	a.emitOrluPluginSettingsChanged(rctx, p.Id, teamID, changed)
	return nil
}

// GetEffectiveOrluPluginSettings merges the team value, the server default and the manifest default, in that order,
// for every key in the manifest. Secrets are in plain text: this is for the plugin itself. A team the bot is not in
// gets a 403.
func (a *App) GetEffectiveOrluPluginSettings(rctx request.CTX, pluginID, teamID string) (map[string]string, *model.AppError) {
	p, appErr := a.orluPluginForSettings(rctx, "GetEffectiveOrluPluginSettings", pluginID, teamID, http.StatusForbidden)
	if appErr != nil {
		return nil, appErr
	}
	server, err := a.Srv().Store().OrluPlugin().GetSettings(rctx, p.Id, "")
	if err != nil {
		return nil, orluPluginStoreError("GetEffectiveOrluPluginSettings", err)
	}
	team := map[string]string{}
	if teamID != "" {
		if team, err = a.Srv().Store().OrluPlugin().GetSettings(rctx, p.Id, teamID); err != nil {
			return nil, orluPluginStoreError("GetEffectiveOrluPluginSettings", err)
		}
	}

	out := map[string]string{}
	for _, def := range p.Manifest.Settings {
		// A stored value that no longer fits the definition (say, a select option dropped by a refresh) falls through.
		if v, ok := team[def.Key]; ok && def.ValidateValue(v) == nil {
			out[def.Key] = v
		} else if v, ok := server[def.Key]; ok && def.ValidateValue(v) == nil {
			out[def.Key] = v
		} else if v, ok := def.DefaultValue(); ok {
			out[def.Key] = v
		}
	}
	return out, nil
}

// deleteOrluPluginStaleSecrets deletes, at every layer, the stored values of keys that were secret in oldM and
// have another type in newM or are gone from it, so they are never shown unmasked, not even when a later manifest
// adds the key back with another type. Each affected layer gets a settings_changed event. Other removed keys keep
// their rows.
func (a *App) deleteOrluPluginStaleSecrets(rctx request.CTX, pluginID string, oldM, newM *model.OrluPluginManifest) *model.AppError {
	var keys []string
	for _, o := range oldM.Settings {
		if o.Type != "secret" {
			continue
		}
		if i := slices.IndexFunc(newM.Settings, func(d model.OrluPluginSettingDef) bool { return d.Key == o.Key }); i < 0 || newM.Settings[i].Type != "secret" {
			keys = append(keys, o.Key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	deleted, err := a.Srv().Store().OrluPlugin().DeleteSettingsKeys(rctx, pluginID, keys)
	if err != nil {
		return orluPluginStoreError("deleteOrluPluginStaleSecrets", err)
	}
	for teamID, ks := range deleted {
		slices.Sort(ks)
		a.emitOrluPluginSettingsChanged(rctx, pluginID, teamID, ks)
	}
	return nil
}
