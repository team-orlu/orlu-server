// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/i18n"
)

// installOrluCommandTestPlugin installs a plugin with one slash command into teamID and returns it with its trigger.
func installOrluCommandTestPlugin(t *testing.T, th *TestHelper, teamID string) (*orluTestPlugin, *model.OrluPlugin, string) {
	t.Helper()
	trigger := "orlutest" + model.NewId()[:6]
	tp := newOrluTestPlugin(t, orluTestPluginID(), trigger)
	tp.set(func(tp *orluTestPlugin) { tp.manifest.SlashCommands[0].Autocomplete = true })
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{teamID}, model.NewId())
	require.Nil(t, appErr)
	return tp, p, trigger
}

func orluTestCommandArgs(th *TestHelper, command string) *model.CommandArgs {
	return &model.CommandArgs{
		Command:   command,
		TeamId:    th.BasicTeam.Id,
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		T:         i18n.GetUserTranslations("en"),
	}
}

func (tp *orluTestPlugin) commandRequests() []orluTestEventRequest {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return slices.Clone(tp.commands)
}

func orluTestChannelPostsWithMessage(t *testing.T, th *TestHelper, channelID, message string) []*model.Post {
	t.Helper()
	list, appErr := th.App.GetPosts(th.Context, channelID, 0, 50)
	require.Nil(t, appErr)
	var out []*model.Post
	for _, post := range list.Posts {
		if post.Message == message {
			out = append(out, post)
		}
	}
	return out
}

func orluTestAutocompleteHas(t *testing.T, th *TestHelper, teamID, trigger string) bool {
	t.Helper()
	cmds, appErr := th.App.ListAutocompleteCommands(teamID, i18n.IdentityTfunc())
	require.Nil(t, appErr)
	return slices.ContainsFunc(cmds, func(c *model.Command) bool { return c.Trigger == trigger })
}

func TestOrluPluginCommandRouting(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)
	addOrluTestBotToChannel(t, th, p, th.BasicChannel)

	message := "hello from plugin " + model.NewId()
	tp.set(func(tp *orluTestPlugin) {
		tp.commandReply = `{"response_type":"in_channel","text":"` + message + `"}`
	})

	_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger+" list"))
	require.Nil(t, appErr)

	reqs := tp.commandRequests()
	require.Len(t, reqs, 1)
	requireOrluSignedEvent(t, p, reqs[0])

	var body map[string]any
	require.NoError(t, json.Unmarshal(reqs[0].body, &body))
	assert.Equal(t, "/"+trigger, body["command"])
	assert.Equal(t, "list", body["text"])
	assert.Equal(t, th.BasicUser.Id, body["user_id"])
	assert.Equal(t, th.BasicChannel.Id, body["channel_id"])
	assert.Equal(t, th.BasicTeam.Id, body["team_id"])
	assert.NotEmpty(t, body["trigger_id"])
	assert.Equal(t, true, body["bot_in_channel"])

	posts := orluTestChannelPostsWithMessage(t, th, th.BasicChannel.Id, message)
	require.Len(t, posts, 1)
	assert.Equal(t, p.BotUserId, posts[0].UserId)

	assert.True(t, orluTestAutocompleteHas(t, th, th.BasicTeam.Id, trigger))
}

func TestOrluPluginCommandBotNotInChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, _, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)

	message := "hello from plugin " + model.NewId()
	tp.set(func(tp *orluTestPlugin) {
		tp.commandReply = `{"response_type":"in_channel","text":"` + message + `"}`
	})

	resp, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
	require.Nil(t, appErr)
	assert.Equal(t, model.CommandResponseTypeEphemeral, resp.ResponseType)

	reqs := tp.commandRequests()
	require.Len(t, reqs, 1)
	var body map[string]any
	require.NoError(t, json.Unmarshal(reqs[0].body, &body))
	assert.Equal(t, false, body["bot_in_channel"])

	assert.Empty(t, orluTestChannelPostsWithMessage(t, th, th.BasicChannel.Id, message))
}

func TestOrluPluginCommandOtherTeam(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	otherTeam := th.CreateTeam(t)
	tp, _, trigger := installOrluCommandTestPlugin(t, th, otherTeam.Id)

	resp, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
	require.Nil(t, appErr)
	assert.Equal(t, model.CommandResponseTypeEphemeral, resp.ResponseType)
	assert.Equal(t, i18n.GetUserTranslations("en")("app.orlu_plugin.command_not_in_team"), resp.Text)
	assert.NotEqual(t, "app.orlu_plugin.command_not_in_team", resp.Text)
	assert.Empty(t, tp.commandRequests())

	assert.False(t, orluTestAutocompleteHas(t, th, th.BasicTeam.Id, trigger))
	assert.True(t, orluTestAutocompleteHas(t, th, otherTeam.Id, trigger))
}

func TestOrluPluginCommandDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)

	requireUnknown := func(t *testing.T, tp *orluTestPlugin, trigger string) {
		t.Helper()
		_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
		require.NotNil(t, appErr)
		assert.Equal(t, "api.command.execute_command.not_found.app_error", appErr.Id)
		assert.Empty(t, tp.commandRequests())
		assert.False(t, orluTestAutocompleteHas(t, th, th.BasicTeam.Id, trigger))
	}

	t.Run("disabled", func(t *testing.T) {
		tp, p, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)
		_, appErr := th.App.DisableOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		requireUnknown(t, tp, trigger)
	})

	t.Run("connect failed", func(t *testing.T) {
		trigger := "orlutest" + model.NewId()[:6]
		tp := newOrluTestPlugin(t, orluTestPluginID(), trigger)
		tp.set(func(tp *orluTestPlugin) {
			tp.installStatus = http.StatusInternalServerError
			tp.manifest.SlashCommands[0].Autocomplete = true
		})
		p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{th.BasicTeam.Id}, model.NewId())
		require.Nil(t, appErr)
		require.Equal(t, model.OrluPluginStatusConnectFailed, p.Status)
		requireUnknown(t, tp, trigger)
	})
}

func TestOrluPluginCommandBadResponse(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, _, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)

	for name, tc := range map[string]struct {
		status int
		reply  string
		errID  string
	}{
		"non-2xx":   {http.StatusInternalServerError, `{}`, "api.command.execute_command.failed_resp.app_error"},
		"malformed": {http.StatusOK, `{not json`, "api.command.execute_command.failed.app_error"},
	} {
		t.Run(name, func(t *testing.T) {
			tp.set(func(tp *orluTestPlugin) {
				tp.commandStatus = tc.status
				tp.commandReply = tc.reply
			})
			_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
			require.NotNil(t, appErr)
			assert.Equal(t, tc.errID, appErr.Id)
		})
	}
}
