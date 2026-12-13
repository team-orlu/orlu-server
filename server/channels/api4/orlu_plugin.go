// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/team-orlu/orlu-server/server/public/model"
)

// orluPluginResponse is a plugin in the admin list and detail responses.
type orluPluginResponse struct {
	*model.OrluPlugin
	TeamIDs      []string `json:"team_ids"`
	Delivered24h int64    `json:"delivered_24h"`
	Failed24h    int64    `json:"failed_24h"`
}

// orluTeamPluginResponse is a plugin in a team's settings tab: what the tab shows, never root_url or secrets.
type orluTeamPluginResponse struct {
	Id       string                       `json:"id"`
	Name     string                       `json:"name"`
	IconURL  string                       `json:"icon_url"`
	Status   string                       `json:"status"`
	Settings []model.OrluPluginSettingDef `json:"settings"`
}

type orluPluginRefreshResponse struct {
	NeedsApproval bool                      `json:"needs_approval"`
	Manifest      *model.OrluPluginManifest `json:"manifest"`
	Plugin        *model.OrluPlugin         `json:"plugin"`
}

func (api *API) InitOrluPlugins() {
	plugins := api.BaseRoutes.APIRoot.PathPrefix("/orlu-plugins").Subrouter()
	// Before /{plugin_id}, which would also match "me".
	plugins.Handle("/me/settings", api.APISessionRequired(getMyOrluPluginSettings)).Methods(http.MethodGet)
	plugins.Handle("/preview", api.APISessionRequired(orluPluginAdmin(previewOrluPlugin))).Methods(http.MethodPost)
	plugins.Handle("", api.APISessionRequired(orluPluginAdmin(installOrluPlugin))).Methods(http.MethodPost)
	plugins.Handle("", api.APISessionRequired(orluPluginAdmin(getOrluPlugins))).Methods(http.MethodGet)

	plugin := plugins.PathPrefix("/{plugin_id:[A-Za-z0-9]+}").Subrouter()
	plugin.Handle("", api.APISessionRequired(orluPluginAdmin(getOrluPlugin))).Methods(http.MethodGet)
	plugin.Handle("", api.APISessionRequired(orluPluginAdmin(deleteOrluPlugin))).Methods(http.MethodDelete)
	plugin.Handle("/enable", api.APISessionRequired(orluPluginAdmin(enableOrluPlugin))).Methods(http.MethodPost)
	plugin.Handle("/disable", api.APISessionRequired(orluPluginAdmin(disableOrluPlugin))).Methods(http.MethodPost)
	plugin.Handle("/reconnect", api.APISessionRequired(orluPluginAdmin(reconnectOrluPlugin))).Methods(http.MethodPost)
	plugin.Handle("/refresh", api.APISessionRequired(orluPluginAdmin(refreshOrluPlugin))).Methods(http.MethodPost)
	plugin.Handle("/teams", api.APISessionRequired(orluPluginAdmin(setOrluPluginTeams))).Methods(http.MethodPut)
	plugin.Handle("/settings", api.APISessionRequired(getOrluPluginSettings)).Methods(http.MethodGet)
	plugin.Handle("/settings", api.APISessionRequired(updateOrluPluginSettings)).Methods(http.MethodPut)
	plugin.Handle("/settings/teams/{team_id:[A-Za-z0-9]+}", api.APISessionRequired(getOrluPluginSettings)).Methods(http.MethodGet)
	plugin.Handle("/settings/teams/{team_id:[A-Za-z0-9]+}", api.APISessionRequired(updateOrluPluginSettings)).Methods(http.MethodPut)

	api.BaseRoutes.Team.Handle("/orlu-plugins", api.APISessionRequired(getTeamOrluPlugins)).Methods(http.MethodGet)
}

func orluPluginAdmin(next handlerFunc) handlerFunc {
	return func(c *Context, w http.ResponseWriter, r *http.Request) {
		if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
			c.SetPermissionError(model.PermissionManageSystem)
			return
		}
		next(c, w, r)
	}
}

func writeOrluPluginJSON(c *Context, w http.ResponseWriter, value any) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		c.Logger.Warn("Error writing Orlu plugin response")
	}
}

// requireOrluPluginTeams checks every team exists, so an unknown id is a 400 before anything changes.
func requireOrluPluginTeams(c *Context, teamIDs []string) bool {
	for _, id := range teamIDs {
		if !model.IsValidId(id) {
			c.SetInvalidParam("team_ids")
			return false
		}
		if _, appErr := c.App.GetTeam(id); appErr != nil {
			if appErr.StatusCode == http.StatusNotFound {
				c.SetInvalidParam("team_ids")
			} else {
				c.Err = appErr
			}
			return false
		}
	}
	return true
}

func previewOrluPlugin(c *Context, w http.ResponseWriter, r *http.Request) {
	var input struct {
		ManifestURL string `json:"manifest_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}
	m, appErr := c.App.PreviewOrluPlugin(c.AppContext, input.ManifestURL)
	if appErr != nil {
		c.Err = appErr
		return
	}
	writeOrluPluginJSON(c, w, m)
}

func installOrluPlugin(c *Context, w http.ResponseWriter, r *http.Request) {
	var input struct {
		ManifestURL string   `json:"manifest_url"`
		TeamIDs     []string `json:"team_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventInstallOrluPlugin, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "manifest_url", input.ManifestURL)
	model.AddEventParameterToAuditRec(auditRec, "team_ids", input.TeamIDs)

	if !requireOrluPluginTeams(c, input.TeamIDs) {
		return
	}
	// A plugin whose install call failed still comes back, as connect_failed, and can be reconnected.
	p, appErr := c.App.InstallOrluPlugin(c.AppContext, input.ManifestURL, input.TeamIDs, c.AppContext.Session().UserId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	p.Sanitize()
	auditRec.Success()
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", p.Id)

	w.WriteHeader(http.StatusCreated)
	writeOrluPluginJSON(c, w, p)
}

func orluPluginWithStats(c *Context, p *model.OrluPlugin) *orluPluginResponse {
	teamIDs, appErr := c.App.GetOrluPluginTeamIDs(c.AppContext, p.Id)
	if appErr != nil {
		c.Err = appErr
		return nil
	}
	delivered, failed, appErr := c.App.GetOrluPluginDeliveryCounts(c.AppContext, p.Id, model.GetMillisForTime(time.Now().Add(-24*time.Hour)))
	if appErr != nil {
		c.Err = appErr
		return nil
	}
	p.Sanitize()
	return &orluPluginResponse{OrluPlugin: p, TeamIDs: teamIDs, Delivered24h: delivered, Failed24h: failed}
}

func getOrluPlugins(c *Context, w http.ResponseWriter, r *http.Request) {
	ps, appErr := c.App.GetOrluPlugins(c.AppContext)
	if appErr != nil {
		c.Err = appErr
		return
	}
	out := make([]*orluPluginResponse, 0, len(ps))
	for _, p := range ps {
		res := orluPluginWithStats(c, p)
		if res == nil {
			return
		}
		out = append(out, res)
	}
	writeOrluPluginJSON(c, w, out)
}

func getOrluPlugin(c *Context, w http.ResponseWriter, r *http.Request) {
	p, appErr := c.App.GetOrluPlugin(c.AppContext, c.Params.PluginId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	if res := orluPluginWithStats(c, p); res != nil {
		writeOrluPluginJSON(c, w, res)
	}
}

// orluPluginAction runs one of the admin calls that return the updated plugin, with its audit record.
func orluPluginAction(event string, f func(c *Context, id string) (*model.OrluPlugin, *model.AppError)) handlerFunc {
	return func(c *Context, w http.ResponseWriter, r *http.Request) {
		auditRec := c.MakeAuditRecord(event, model.AuditStatusFail)
		defer c.LogAuditRec(auditRec)
		model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)

		p, appErr := f(c, c.Params.PluginId)
		if appErr != nil {
			c.Err = appErr
			return
		}
		p.Sanitize()
		auditRec.Success()
		writeOrluPluginJSON(c, w, p)
	}
}

var (
	enableOrluPlugin = orluPluginAction(model.AuditEventEnableOrluPlugin, func(c *Context, id string) (*model.OrluPlugin, *model.AppError) {
		return c.App.EnableOrluPlugin(c.AppContext, id)
	})
	disableOrluPlugin = orluPluginAction(model.AuditEventDisableOrluPlugin, func(c *Context, id string) (*model.OrluPlugin, *model.AppError) {
		return c.App.DisableOrluPlugin(c.AppContext, id)
	})
	reconnectOrluPlugin = orluPluginAction(model.AuditEventReconnectOrluPlugin, func(c *Context, id string) (*model.OrluPlugin, *model.AppError) {
		return c.App.ReconnectOrluPlugin(c.AppContext, id)
	})
)

func deleteOrluPlugin(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventDeleteOrluPlugin, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)

	if appErr := c.App.DeleteOrluPlugin(c.AppContext, c.Params.PluginId); appErr != nil {
		c.Err = appErr
		return
	}
	auditRec.Success()
	ReturnStatusOK(w)
}

// refreshOrluPlugin always answers 200 when the manifest was fetched: a manifest that asks for more access comes
// back with needs_approval and no plugin, so the admin can approve it with ?approve=true.
func refreshOrluPlugin(c *Context, w http.ResponseWriter, r *http.Request) {
	approved := r.URL.Query().Get("approve") == "true"
	auditRec := c.MakeAuditRecord(model.AuditEventRefreshOrluPlugin, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)
	model.AddEventParameterToAuditRec(auditRec, "approve", approved)

	p, m, appErr := c.App.RefreshOrluPlugin(c.AppContext, c.Params.PluginId, approved)
	if appErr != nil && appErr.Id == "app.orlu_plugin.refresh.needs_approval" {
		writeOrluPluginJSON(c, w, orluPluginRefreshResponse{NeedsApproval: true, Manifest: m})
		return
	}
	if appErr != nil {
		c.Err = appErr
		return
	}
	p.Sanitize()
	auditRec.Success()
	writeOrluPluginJSON(c, w, orluPluginRefreshResponse{Manifest: m, Plugin: p})
}

func setOrluPluginTeams(c *Context, w http.ResponseWriter, r *http.Request) {
	var input struct {
		TeamIDs []string `json:"team_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventSetOrluPluginTeams, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)
	model.AddEventParameterToAuditRec(auditRec, "team_ids", input.TeamIDs)

	if !requireOrluPluginTeams(c, input.TeamIDs) {
		return
	}
	if appErr := c.App.SetOrluPluginTeams(c.AppContext, c.Params.PluginId, input.TeamIDs); appErr != nil {
		c.Err = appErr
		return
	}
	auditRec.Success()
	ReturnStatusOK(w)
}

// requireOrluPluginSettingsAccess allows system admins on the server-default layer (no team_id in the path) and
// anyone who manages the team on a team layer, which includes system admins.
func requireOrluPluginSettingsAccess(c *Context) bool {
	if c.Params.TeamId == "" {
		if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
			c.SetPermissionError(model.PermissionManageSystem)
			return false
		}
		return true
	}
	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionManageTeam) {
		c.SetPermissionError(model.PermissionManageTeam)
		return false
	}
	return true
}

func getOrluPluginSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requireOrluPluginSettingsAccess(c) {
		return
	}
	view, appErr := c.App.GetOrluPluginSettingsView(c.AppContext, c.Params.PluginId, c.Params.TeamId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	writeOrluPluginJSON(c, w, view)
}

// updateOrluPluginSettings takes a JSON object of key to value, where null deletes the key, and answers with the
// stored layer as GET shows it (secrets masked).
func updateOrluPluginSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requireOrluPluginSettingsAccess(c) {
		return
	}
	var patch map[string]*string
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateOrluPluginSettings, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)
	model.AddEventParameterToAuditRec(auditRec, "team_id", c.Params.TeamId)
	keys := make([]string, 0, len(patch))
	for k := range patch {
		keys = append(keys, k) // keys only: values may be secrets
	}
	model.AddEventParameterToAuditRec(auditRec, "keys", keys)

	if appErr := c.App.UpdateOrluPluginSettings(c.AppContext, c.Params.PluginId, c.Params.TeamId, patch); appErr != nil {
		c.Err = appErr
		return
	}
	auditRec.Success()

	view, appErr := c.App.GetOrluPluginSettingsView(c.AppContext, c.Params.PluginId, c.Params.TeamId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	writeOrluPluginJSON(c, w, view)
}

func getTeamOrluPlugins(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.RequireTeamId(); c.Err != nil {
		return
	}
	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionManageTeam) {
		c.SetPermissionError(model.PermissionManageTeam)
		return
	}
	ps, appErr := c.App.GetOrluPlugins(c.AppContext)
	if appErr != nil {
		c.Err = appErr
		return
	}
	out := []orluTeamPluginResponse{}
	for _, p := range ps {
		member, appErr := c.App.GetTeamMember(c.AppContext, c.Params.TeamId, p.BotUserId)
		if appErr != nil && appErr.StatusCode != http.StatusNotFound {
			c.Err = appErr
			return
		}
		if member == nil || member.DeleteAt != 0 {
			continue
		}
		settings := p.Manifest.Settings
		if settings == nil {
			settings = []model.OrluPluginSettingDef{}
		}
		out = append(out, orluTeamPluginResponse{Id: p.Id, Name: p.Manifest.Name, IconURL: p.Manifest.IconURL, Status: p.Status, Settings: settings})
	}
	writeOrluPluginJSON(c, w, out)
}

// getMyOrluPluginSettings gives a plugin bot its effective settings for one of its teams, secrets in plain text.
func getMyOrluPluginSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	// Required: an empty team would skip the membership check and return the server defaults.
	teamID := r.URL.Query().Get("team_id")
	if !model.IsValidId(teamID) {
		c.SetInvalidParam("team_id")
		return
	}
	p, appErr := c.App.GetOrluPluginForBot(c.AppContext, c.AppContext.Session().UserId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	if p == nil {
		c.SetPermissionError()
		return
	}
	settings, appErr := c.App.GetEffectiveOrluPluginSettings(c.AppContext, p.Id, teamID)
	if appErr != nil {
		c.Err = appErr
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeOrluPluginJSON(c, w, settings)
}
