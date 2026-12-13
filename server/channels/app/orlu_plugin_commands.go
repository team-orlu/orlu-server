// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

// orluPluginCommandRequest is the JSON body sent to {root_url}/orlu/commands. Field names follow custom slash commands.
type orluPluginCommandRequest struct {
	Command      string `json:"command"`
	Text         string `json:"text"`
	UserId       string `json:"user_id"`
	ChannelId    string `json:"channel_id"`
	TeamId       string `json:"team_id"`
	RootId       string `json:"root_id"`
	TriggerId    string `json:"trigger_id"`
	BotInChannel bool   `json:"bot_in_channel"`
}

// orluPluginCommand stands in for a Commands row: PluginId marks it, CreatorId is the plugin's bot.
func orluPluginCommand(p *model.OrluPlugin, c model.OrluPluginCommand, teamID string) *model.Command {
	return &model.Command{
		Trigger:          c.Trigger,
		TeamId:           teamID,
		CreatorId:        p.BotUserId,
		PluginId:         p.Id,
		DisplayName:      p.Manifest.Name,
		Description:      c.Description,
		AutoComplete:     c.Autocomplete,
		AutoCompleteDesc: c.Description,
		AutoCompleteHint: c.Hint,
	}
}

// isOrluPluginCommand tells a plugin command from a Commands row, which always has an Id, and from a built-in.
func isOrluPluginCommand(cmd *model.Command) bool {
	return cmd.Id == "" && cmd.PluginId != ""
}

// teamHasCustomCommand reports whether the team's own custom command uses trigger. It wins over a plugin command in every team.
// With custom commands turned off nothing shadows the plugin, matching autocomplete.
func (a *App) teamHasCustomCommand(rctx request.CTX, teamID, trigger string) bool {
	if !*a.Config().ServiceSettings.EnableCommands {
		return false
	}
	teamCmds, err := a.Srv().Store().Command().GetByTeam(teamID)
	if err != nil {
		// Let tryExecuteCustomCommand run and report the store error itself.
		rctx.Logger().Warn("Failed to list team commands for a plugin command", mlog.Err(err))
		return true
	}
	return slices.ContainsFunc(teamCmds, func(c *model.Command) bool { return c.Trigger == trigger })
}

// orluPluginInTeam reports whether the plugin's bot belongs to teamID. Plugins only answer commands in their bot's teams.
func (a *App) orluPluginInTeam(rctx request.CTX, p *model.OrluPlugin, teamID string) (bool, *model.AppError) {
	teamIDs, appErr := a.GetOrluPluginTeamIDs(rctx, p.Id)
	if appErr != nil {
		return false, appErr
	}
	return slices.Contains(teamIDs, teamID), nil
}

// tryExecuteOrluPluginCommand sends the command to the plugin that owns trigger. It returns nil, nil, nil if no active plugin does.
func (a *App) tryExecuteOrluPluginCommand(rctx request.CTX, args *model.CommandArgs, trigger, message string) (*model.Command, *model.CommandResponse, *model.AppError) {
	plugins, appErr := a.GetOrluPlugins(rctx)
	if appErr != nil {
		// Fall through: a broken plugin table must not break custom and built-in commands.
		rctx.Logger().Warn("Failed to list plugins for a slash command", mlog.Err(appErr))
		return nil, nil, nil
	}
	var p *model.OrluPlugin
	var pc model.OrluPluginCommand
	for _, candidate := range plugins {
		if !orluPluginActive(candidate) {
			continue
		}
		if i := slices.IndexFunc(candidate.Manifest.SlashCommands, func(c model.OrluPluginCommand) bool { return c.Trigger == trigger }); i >= 0 {
			p, pc = candidate, candidate.Manifest.SlashCommands[i]
			break
		}
	}
	if p == nil || a.teamHasCustomCommand(rctx, args.TeamId, trigger) {
		return nil, nil, nil
	}
	cmd := orluPluginCommand(p, pc, args.TeamId)
	rctx = rctx.WithLogFields(mlog.String("orlu_plugin_id", p.Id))

	inTeam, appErr := a.orluPluginInTeam(rctx, p, args.TeamId)
	if appErr != nil {
		return nil, nil, appErr
	}
	if !inTeam {
		return cmd, &model.CommandResponse{ResponseType: model.CommandResponseTypeEphemeral, Text: args.T("app.orlu_plugin.command_not_in_team")}, nil
	}

	_, memberErr := a.GetChannelMember(rctx, args.ChannelId, p.BotUserId)
	body, err := json.Marshal(orluPluginCommandRequest{
		Command:      "/" + trigger,
		Text:         message,
		UserId:       args.UserId,
		ChannelId:    args.ChannelId,
		TeamId:       args.TeamId,
		RootId:       args.RootId,
		TriggerId:    args.TriggerId,
		BotInChannel: memberErr == nil,
	})
	if err != nil {
		return cmd, nil, model.NewAppError("command", "api.command.execute_command.failed.app_error", map[string]any{"Trigger": trigger}, "", http.StatusInternalServerError).Wrap(err)
	}

	resp, err := a.doOrluPluginRequest(rctx, p, p.Manifest.RootURL+"/orlu/commands", body, true)
	if err != nil {
		return cmd, nil, model.NewAppError("command", "api.command.execute_command.failed.app_error", map[string]any{"Trigger": trigger}, "", http.StatusInternalServerError).Wrap(err)
	}
	defer resp.Body.Close()

	response, appErr := readCommandResponse(rctx, resp, trigger)
	return cmd, response, appErr
}

// orluPluginAutocompleteCommands lists the autocomplete commands of active plugins whose bot belongs to teamID.
func (a *App) orluPluginAutocompleteCommands(rctx request.CTX, teamID string) []*model.Command {
	plugins, appErr := a.GetOrluPlugins(rctx)
	if appErr != nil {
		rctx.Logger().Warn("Failed to list plugins for slash command autocomplete", mlog.Err(appErr))
		return nil
	}
	var cmds []*model.Command
	for _, p := range plugins {
		if !orluPluginActive(p) || !slices.ContainsFunc(p.Manifest.SlashCommands, func(c model.OrluPluginCommand) bool { return c.Autocomplete }) {
			continue
		}
		inTeam, appErr := a.orluPluginInTeam(rctx, p, teamID)
		if appErr != nil {
			rctx.Logger().Warn("Failed to load plugin teams for slash command autocomplete", mlog.String("orlu_plugin_id", p.Id), mlog.Err(appErr))
			continue
		}
		if !inTeam {
			continue
		}
		for _, c := range p.Manifest.SlashCommands {
			if c.Autocomplete {
				cmd := orluPluginCommand(p, c, teamID)
				cmd.Sanitize()
				cmds = append(cmds, cmd)
			}
		}
	}
	return cmds
}
