// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/channels/store/storetest/mocks"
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

// createOrluTestCustomCommand adds a team custom command with trigger that answers in_channel with reply.
func createOrluTestCustomCommand(t *testing.T, th *TestHelper, teamID, trigger, reply string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response_type":"in_channel","text":"` + reply + `"}`))
	}))
	t.Cleanup(srv.Close)
	_, appErr := th.App.CreateCommand(&model.Command{
		CreatorId:    th.BasicUser.Id,
		TeamId:       teamID,
		Trigger:      trigger,
		Method:       model.CommandMethodPost,
		URL:          srv.URL,
		AutoComplete: true,
	})
	require.Nil(t, appErr)
}

func setupOrluCustomCommandHTTP(t *testing.T) *TestHelper {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableCommands = true
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})
	return th
}

func TestOrluPluginCommandCustomCommandWins(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("plugin installed in another team", func(t *testing.T) {
		th := setupOrluCustomCommandHTTP(t)
		otherTeam := th.CreateTeam(t)
		tp, _, trigger := installOrluCommandTestPlugin(t, th, otherTeam.Id)
		reply := "custom reply " + model.NewId()
		createOrluTestCustomCommand(t, th, th.BasicTeam.Id, trigger, reply)

		_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
		require.Nil(t, appErr)
		assert.Len(t, orluTestChannelPostsWithMessage(t, th, th.BasicChannel.Id, reply), 1)
		assert.Empty(t, tp.commandRequests())
	})

	t.Run("plugin installed in the same team", func(t *testing.T) {
		th := setupOrluCustomCommandHTTP(t)
		tp, p, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)
		addOrluTestBotToChannel(t, th, p, th.BasicChannel)
		reply := "custom reply " + model.NewId()
		createOrluTestCustomCommand(t, th, th.BasicTeam.Id, trigger, reply)

		_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
		require.Nil(t, appErr)
		posts := orluTestChannelPostsWithMessage(t, th, th.BasicChannel.Id, reply)
		require.Len(t, posts, 1)
		assert.Equal(t, th.BasicUser.Id, posts[0].UserId)
		assert.Empty(t, tp.commandRequests())

		cmds, appErr := th.App.ListAutocompleteCommands(th.BasicTeam.Id, i18n.IdentityTfunc())
		require.Nil(t, appErr)
		var matches []*model.Command
		for _, c := range cmds {
			if c.Trigger == trigger {
				matches = append(matches, c)
			}
		}
		require.Len(t, matches, 1)
		assert.Empty(t, matches[0].PluginId, "the listed command is the custom one")
	})
}

func TestOrluPluginCommandStoreFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)
	mockStore := th.App.Srv().Store().(*mocks.Store)
	pluginStore := mocks.OrluPluginStore{}
	pluginStore.On("GetAll", mock.Anything).Return(nil, errors.New("db down"))
	mockStore.On("OrluPlugin").Return(&pluginStore)

	args := &model.CommandArgs{Command: "/anything", TeamId: model.NewId(), ChannelId: model.NewId(), UserId: model.NewId(), T: i18n.IdentityTfunc()}
	cmd, resp, appErr := th.App.tryExecuteOrluPluginCommand(th.Context, args, "anything", "")
	assert.Nil(t, cmd)
	assert.Nil(t, resp)
	assert.Nil(t, appErr)
	assert.Empty(t, th.App.orluPluginAutocompleteCommands(th.Context, args.TeamId))
}

func TestOrluPluginCommandEphemeralFromBot(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p, trigger := installOrluCommandTestPlugin(t, th, th.BasicTeam.Id)

	events, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "", []model.WebsocketEventType{model.WebsocketEventEphemeralMessage, model.WebsocketEventPostEdited})
	defer closeWS()

	reply := func(responseType string) string {
		b, err := json.Marshal(map[string]any{
			"response_type": responseType,
			"text":          "pick one",
			"attachments": []any{map[string]any{
				"actions": []any{map[string]any{"id": model.NewId(), "type": model.PostActionTypeButton, "name": "go", "integration": map[string]any{"url": tp.server.URL + "/actions"}}},
			}},
		})
		require.NoError(t, err)
		return string(b)
	}

	clickSigned := func(t *testing.T, post *model.Post, cookie *model.PostActionCookie) {
		t.Helper()
		before := len(tp.actionRequests())
		_, _, appErr := th.App.DoPostActionWithCookie(th.Context, post.Id, post.Attachments()[0].Actions[0].Id, th.BasicUser.Id, "", cookie, nil, nil, "")
		require.Nil(t, appErr)
		reqs := tp.actionRequests()
		require.Len(t, reqs, before+1)
		requireOrluSignedEvent(t, p, reqs[before])
	}

	for _, tc := range []struct {
		name         string
		responseType string
		botInChannel bool
	}{
		{"ephemeral reply, bot not in channel", model.CommandResponseTypeEphemeral, false},
		{"in_channel reply downgraded, bot not in channel", model.CommandResponseTypeInChannel, false},
		{"ephemeral reply, bot in channel", model.CommandResponseTypeEphemeral, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.botInChannel {
				addOrluTestBotToChannel(t, th, p, th.BasicChannel)
			}
			tp.set(func(tp *orluTestPlugin) {
				tp.commandReply = reply(tc.responseType)
				tp.actionReply = orluTestUpdateReply(t, "", tp.server.URL+"/actions")
			})

			_, appErr := th.App.ExecuteCommand(th.Context, orluTestCommandArgs(th, "/"+trigger))
			require.Nil(t, appErr)

			// The invoker's socket gets the ephemeral, authored by the bot.
			post, cookie := nextOrluButtonPost(t, th, events)
			assert.Equal(t, p.BotUserId, post.UserId)
			assert.Equal(t, p.BotUserId, cookie.UserId)
			clickSigned(t, post, cookie)

			// The plugin's ephemeral update keeps the bot as author, so the next button signs too.
			updated, next := nextOrluButtonPost(t, th, events)
			assert.Equal(t, p.BotUserId, updated.UserId)
			clickSigned(t, updated, next)
			// Drain the second update so the next case starts clean.
			_, _ = nextOrluButtonPost(t, th, events)
		})
	}
}
