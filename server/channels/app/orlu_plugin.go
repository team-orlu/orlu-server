// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

// orluPluginStoreError turns a store error into an AppError, 404 for a missing plugin.
func orluPluginStoreError(where string, err error) *model.AppError {
	if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
		return model.NewAppError(where, "app.orlu_plugin.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
	}
	return model.NewAppError(where, "app.orlu_plugin.store.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
}

func (a *App) GetOrluPlugin(rctx request.CTX, id string) (*model.OrluPlugin, *model.AppError) {
	p, err := a.Srv().Store().OrluPlugin().Get(rctx, id)
	if err != nil {
		return nil, orluPluginStoreError("GetOrluPlugin", err)
	}
	return p, nil
}

func (a *App) GetOrluPlugins(rctx request.CTX) ([]*model.OrluPlugin, *model.AppError) {
	ps, err := a.Srv().Store().OrluPlugin().GetAll(rctx)
	if err != nil {
		return nil, orluPluginStoreError("GetOrluPlugins", err)
	}
	return ps, nil
}

// GetOrluPluginDeliveryCounts counts the plugin's event deliveries that finished as delivered or failed since the given time.
func (a *App) GetOrluPluginDeliveryCounts(rctx request.CTX, id string, since int64) (delivered, failed int64, appErr *model.AppError) {
	delivered, failed, err := a.Srv().Store().OrluPlugin().CountDeliveries(rctx, id, since)
	if err != nil {
		return 0, 0, orluPluginStoreError("GetOrluPluginDeliveryCounts", err)
	}
	return delivered, failed, nil
}

// GetOrluPluginForBot returns the plugin that owns the bot, or nil if the user is not a plugin bot.
func (a *App) GetOrluPluginForBot(rctx request.CTX, botUserID string) (*model.OrluPlugin, *model.AppError) {
	p, err := a.Srv().Store().OrluPlugin().GetByBotUserId(rctx, botUserID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, nil
		}
		return nil, orluPluginStoreError("GetOrluPluginForBot", err)
	}
	return p, nil
}

func (a *App) updateOrluPlugin(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, *model.AppError) {
	p, err := a.Srv().Store().OrluPlugin().Update(rctx, p)
	if err != nil {
		return nil, orluPluginStoreError("updateOrluPlugin", err)
	}
	return p, nil
}

// orluPluginCommandTriggerTaken reports whether a built-in command or another plugin already uses trigger.
func (a *App) orluPluginCommandTriggerTaken(rctx request.CTX, trigger, exceptPluginID string) bool {
	if GetCommandProvider(trigger) != nil {
		return true
	}
	plugins, err := a.Srv().Store().OrluPlugin().GetAll(rctx)
	if err != nil {
		// Fail closed: a clash would make one of the two commands unreachable.
		rctx.Logger().Warn("Failed to list plugins for the trigger check", mlog.Err(err))
		return true
	}
	for _, p := range plugins {
		if p.Id != exceptPluginID && slices.ContainsFunc(p.Manifest.SlashCommands, func(c model.OrluPluginCommand) bool { return c.Trigger == trigger }) {
			return true
		}
	}
	return false
}

func (a *App) checkOrluPluginTriggers(rctx request.CTX, m *model.OrluPluginManifest, exceptPluginID string) *model.AppError {
	for _, c := range m.SlashCommands {
		if a.orluPluginCommandTriggerTaken(rctx, c.Trigger, exceptPluginID) {
			return model.NewAppError("checkOrluPluginTriggers", "app.orlu_plugin.trigger_taken.app_error", map[string]any{"Trigger": c.Trigger}, "", http.StatusBadRequest)
		}
	}
	return nil
}

// PreviewOrluPlugin fetches and validates a manifest for the install screen without creating anything.
func (a *App) PreviewOrluPlugin(rctx request.CTX, manifestURL string) (*model.OrluPluginManifest, *model.AppError) {
	m, appErr := a.fetchOrluPluginManifest(rctx, manifestURL)
	if appErr != nil {
		return nil, appErr
	}
	if appErr := a.checkOrluPluginTriggers(rctx, m, ""); appErr != nil {
		return nil, appErr
	}
	return m, nil
}

// orluPluginBotUsername derives a free username from the manifest id: dots become dashes, and a number is added on a clash.
func (a *App) orluPluginBotUsername(manifestID string) (string, *model.AppError) {
	base := strings.ReplaceAll(manifestID, ".", "-")
	// Leave room for a "-NNN" suffix within the 64-character username limit.
	if len(base) > model.UserNameMaxLength-4 {
		base = base[:model.UserNameMaxLength-4]
	}
	name := base
	for i := 2; ; i++ {
		_, err := a.Srv().Store().User().GetByUsername(name)
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return name, nil
		}
		if err != nil {
			return "", model.NewAppError("orluPluginBotUsername", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		name = base + "-" + strconv.Itoa(i)
	}
}

func orluPluginTeamsRequired(where string) *model.AppError {
	return model.NewAppError(where, "app.orlu_plugin.teams_required.app_error", nil, "", http.StatusBadRequest)
}

// InstallOrluPlugin creates the plugin's bot, adds it to teamIDs, saves the record and calls the plugin's install endpoint.
// A failed install call does not undo the install: the plugin is saved as connect_failed and can be reconnected.
func (a *App) InstallOrluPlugin(rctx request.CTX, manifestURL string, teamIDs []string, creatorID string) (*model.OrluPlugin, *model.AppError) {
	if len(teamIDs) == 0 {
		return nil, orluPluginTeamsRequired("InstallOrluPlugin")
	}

	m, appErr := a.PreviewOrluPlugin(rctx, manifestURL)
	if appErr != nil {
		return nil, appErr
	}

	_, err := a.Srv().Store().OrluPlugin().GetByManifestId(rctx, m.Id)
	if err == nil {
		return nil, model.NewAppError("InstallOrluPlugin", "app.orlu_plugin.install.duplicate.app_error", nil, "manifest_id="+m.Id, http.StatusConflict)
	} else if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
		return nil, orluPluginStoreError("InstallOrluPlugin", err)
	}

	for _, teamID := range teamIDs {
		if _, appErr := a.GetTeam(teamID); appErr != nil {
			return nil, appErr
		}
	}

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, model.NewAppError("InstallOrluPlugin", "app.orlu_plugin.store.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	username, appErr := a.orluPluginBotUsername(m.Id)
	if appErr != nil {
		return nil, appErr
	}
	displayName := m.Name
	if r := []rune(displayName); len(r) > model.BotDisplayNameMaxRunes {
		displayName = string(r[:model.BotDisplayNameMaxRunes])
	}
	// OwnerId is the manifest id, not a user, so deactivating any admin never disables this bot.
	bot, appErr := a.CreateBot(rctx, &model.Bot{Username: username, DisplayName: displayName, OwnerId: m.Id})
	if appErr != nil {
		return nil, appErr
	}

	rollback := func(cause *model.AppError) (*model.OrluPlugin, *model.AppError) {
		user, appErr := a.GetUser(rctx, bot.UserId)
		if appErr == nil {
			appErr = a.PermanentDeleteUser(rctx, user)
		}
		if appErr != nil {
			rctx.Logger().Error("Failed to remove the bot of a failed plugin install", mlog.String("bot_user_id", bot.UserId), mlog.Err(appErr))
		}
		return nil, cause
	}

	for _, teamID := range teamIDs {
		if _, appErr := a.AddTeamMember(rctx, teamID, bot.UserId); appErr != nil {
			return rollback(appErr)
		}
	}

	// Saved as connect_failed until the install call succeeds, so no events go out before the plugin has its secret.
	p, err := a.Srv().Store().OrluPlugin().Save(rctx, &model.OrluPlugin{
		ManifestId:  m.Id,
		ManifestURL: manifestURL,
		Manifest:    *m,
		Status:      model.OrluPluginStatusConnectFailed,
		Secret:      hex.EncodeToString(secret),
		BotUserId:   bot.UserId,
		CreatorId:   creatorID,
	})
	if err != nil {
		if _, ok := errors.AsType[*store.ErrConflict](err); ok {
			return rollback(model.NewAppError("InstallOrluPlugin", "app.orlu_plugin.install.duplicate.app_error", nil, "manifest_id="+m.Id, http.StatusConflict).Wrap(err))
		}
		return rollback(orluPluginStoreError("InstallOrluPlugin", err))
	}

	return a.connectOrluPlugin(rctx, p)
}

// connectOrluPlugin replaces the bot's access tokens with a new one, sends it to the plugin's install
// endpoint and saves the outcome as enabled or connect_failed. The token is kept only when the plugin
// accepts it, so a bot with a token is a plugin that has connected (EnableOrluPlugin relies on this).
func (a *App) connectOrluPlugin(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, *model.AppError) {
	if appErr := a.revokeOrluPluginBotTokens(rctx, p.BotUserId); appErr != nil {
		return nil, appErr
	}
	token, appErr := a.CreateUserAccessToken(rctx, &model.UserAccessToken{UserId: p.BotUserId, Description: "Orlu plugin " + p.ManifestId})
	if appErr != nil {
		return nil, appErr
	}

	body, err := json.Marshal(model.OrluPluginInstallPayload{
		PluginId:       p.Id,
		BotUserId:      p.BotUserId,
		BotAccessToken: token.Token,
		Secret:         p.Secret,
		ServerURL:      a.GetSiteURL(),
	})
	if err != nil {
		return nil, model.NewAppError("connectOrluPlugin", "app.orlu_plugin.store.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	p.Status = model.OrluPluginStatusConnectFailed
	resp, err := a.doOrluPluginRequest(rctx, p, p.Manifest.RootURL+"/orlu/install", body, false)
	switch {
	case err != nil:
		rctx.Logger().Warn("Plugin install call failed", mlog.String("plugin_id", p.Id), mlog.Err(err))
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		rctx.Logger().Warn("Plugin install call returned an error status", mlog.String("plugin_id", p.Id), mlog.Int("status", resp.StatusCode))
	default:
		p.Status = model.OrluPluginStatusEnabled
		p.FailingSince = 0
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	if p.Status != model.OrluPluginStatusEnabled {
		if appErr := a.revokeOrluPluginBotTokens(rctx, p.BotUserId); appErr != nil {
			return nil, appErr
		}
	}

	return a.updateOrluPlugin(rctx, p)
}

// revokeOrluPluginBotTokens deletes every access token of the bot and ends the sessions made from them.
func (a *App) revokeOrluPluginBotTokens(rctx request.CTX, botUserID string) *model.AppError {
	if err := a.Srv().Store().UserAccessToken().DeleteAllForUser(botUserID); err != nil {
		return model.NewAppError("revokeOrluPluginBotTokens", "app.user_access_token.delete.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return a.RevokeAllSessions(rctx, botUserID)
}

// ReconnectOrluPlugin repeats the install call with a fresh bot token.
func (a *App) ReconnectOrluPlugin(rctx request.CTX, id string) (*model.OrluPlugin, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return nil, appErr
	}
	// Its bot is deactivated, so a successful install call must not mark it enabled.
	if p.Status == model.OrluPluginStatusDisabled {
		return nil, model.NewAppError("ReconnectOrluPlugin", "app.orlu_plugin.reconnect.disabled.app_error", nil, "", http.StatusBadRequest)
	}
	return a.connectOrluPlugin(rctx, p)
}

// EnableOrluPlugin reactivates a disabled plugin's bot. A plugin that never completed its install call
// (its bot has no token, see connectOrluPlugin) comes back as connect_failed and needs a reconnect.
func (a *App) EnableOrluPlugin(rctx request.CTX, id string) (*model.OrluPlugin, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return nil, appErr
	}
	if p.Status != model.OrluPluginStatusDisabled {
		return nil, model.NewAppError("EnableOrluPlugin", "app.orlu_plugin.enable.not_disabled.app_error", nil, "status="+p.Status, http.StatusBadRequest)
	}
	if _, appErr := a.UpdateBotActive(rctx, p.BotUserId, true); appErr != nil {
		return nil, appErr
	}
	tokens, err := a.Srv().Store().UserAccessToken().GetByUser(p.BotUserId, 0, 1)
	if err != nil {
		return nil, model.NewAppError("EnableOrluPlugin", "app.user_access_token.get_by_user.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	p.Status = model.OrluPluginStatusEnabled
	if len(tokens) == 0 {
		p.Status = model.OrluPluginStatusConnectFailed
	}
	p.FailingSince = 0
	return a.updateOrluPlugin(rctx, p)
}

// DisableOrluPlugin stops events and commands, drops queued events and deactivates the bot, which blocks its token.
func (a *App) DisableOrluPlugin(rctx request.CTX, id string) (*model.OrluPlugin, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return nil, appErr
	}
	// Status first, so nothing new is queued while the pending rows are deleted.
	p.Status = model.OrluPluginStatusDisabled
	if p, appErr = a.updateOrluPlugin(rctx, p); appErr != nil {
		return nil, appErr
	}
	if err := a.Srv().Store().OrluPlugin().DeletePendingDeliveries(rctx, p.Id); err != nil {
		return nil, orluPluginStoreError("DisableOrluPlugin", err)
	}
	// A bot an admin already deleted for good has nothing left to deactivate.
	if _, appErr := a.UpdateBotActive(rctx, p.BotUserId, false); appErr != nil && appErr.StatusCode != http.StatusNotFound {
		return nil, appErr
	}
	return p, nil
}

// DeleteOrluPlugin disables the plugin, tells it once that it is uninstalled (ignoring failure),
// revokes the bot's tokens and deletes the record. The bot account and its posts stay.
func (a *App) DeleteOrluPlugin(rctx request.CTX, id string) *model.AppError {
	p, appErr := a.DisableOrluPlugin(rctx, id)
	if appErr != nil {
		return appErr
	}

	body, err := json.Marshal(map[string]string{"plugin_id": p.Id})
	if err != nil {
		return model.NewAppError("DeleteOrluPlugin", "app.orlu_plugin.store.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	resp, err := a.doOrluPluginRequest(rctx, p, p.Manifest.RootURL+"/orlu/uninstall", body, true)
	if err != nil {
		rctx.Logger().Warn("Plugin uninstall call failed", mlog.String("plugin_id", p.Id), mlog.Err(err))
	} else {
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			rctx.Logger().Warn("Plugin uninstall call returned an error status", mlog.String("plugin_id", p.Id), mlog.Int("status", resp.StatusCode))
		}
		_ = resp.Body.Close()
	}

	if appErr := a.revokeOrluPluginBotTokens(rctx, p.BotUserId); appErr != nil {
		return appErr
	}
	if err := a.Srv().Store().OrluPlugin().Delete(rctx, p.Id); err != nil {
		return orluPluginStoreError("DeleteOrluPlugin", err)
	}
	return nil
}

// RefreshOrluPlugin fetches the manifest again from the URL it was installed from. If the new manifest asks for
// more permissions or events, or moves root_url, and approved is false, nothing changes and the new manifest
// comes back with a 409.
func (a *App) RefreshOrluPlugin(rctx request.CTX, id string, approved bool) (*model.OrluPlugin, *model.OrluPluginManifest, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return nil, nil, appErr
	}
	m, appErr := a.fetchOrluPluginManifest(rctx, p.ManifestURL)
	if appErr != nil {
		return nil, nil, appErr
	}
	if m.Id != p.ManifestId {
		return nil, nil, model.NewAppError("RefreshOrluPlugin", "app.orlu_plugin.refresh.id_changed.app_error", nil, "manifest_id="+m.Id, http.StatusBadRequest)
	}
	if appErr := a.checkOrluPluginTriggers(rctx, m, p.Id); appErr != nil {
		return nil, nil, appErr
	}
	// A new root_url receives the signed requests and the bot's next token, so it needs approval too.
	if (p.Manifest.ExpandsAccess(m) || m.RootURL != p.Manifest.RootURL) && !approved {
		return nil, m, model.NewAppError("RefreshOrluPlugin", "app.orlu_plugin.refresh.needs_approval", nil, "", http.StatusConflict)
	}

	// Before the new manifest is stored, so a failure never leaves a stored secret shown as plain text.
	if appErr := a.deleteOrluPluginStaleSecrets(rctx, p.Id, &p.Manifest, m); appErr != nil {
		return nil, nil, appErr
	}
	p.Manifest = *m
	p, appErr = a.updateOrluPlugin(rctx, p)
	if appErr != nil {
		return nil, nil, appErr
	}
	return p, m, nil
}

// GetOrluPluginTeamIDs returns the teams the plugin's bot belongs to.
func (a *App) GetOrluPluginTeamIDs(rctx request.CTX, id string) ([]string, *model.AppError) {
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return nil, appErr
	}
	members, appErr := a.GetTeamMembersForUser(rctx, p.BotUserId, "", false)
	if appErr != nil {
		return nil, appErr
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.TeamId)
	}
	return ids, nil
}

// SetOrluPluginTeams makes the bot a member of exactly teamIDs. Leaving a team also removes the bot from its channels.
func (a *App) SetOrluPluginTeams(rctx request.CTX, id string, teamIDs []string) *model.AppError {
	if len(teamIDs) == 0 {
		return orluPluginTeamsRequired("SetOrluPluginTeams")
	}
	p, appErr := a.GetOrluPlugin(rctx, id)
	if appErr != nil {
		return appErr
	}
	current, appErr := a.GetOrluPluginTeamIDs(rctx, id)
	if appErr != nil {
		return appErr
	}

	// Add before removing, so a failed add leaves the bot in at least its old teams.
	for _, teamID := range teamIDs {
		if !slices.Contains(current, teamID) {
			if _, appErr := a.AddTeamMember(rctx, teamID, p.BotUserId); appErr != nil {
				return appErr
			}
		}
	}
	for _, teamID := range current {
		if !slices.Contains(teamIDs, teamID) {
			// The bot as requestor: an empty requestor would be logged as an access-policy removal.
			if appErr := a.RemoveUserFromTeam(rctx, teamID, p.BotUserId, p.BotUserId); appErr != nil {
				return appErr
			}
		}
	}
	return nil
}
