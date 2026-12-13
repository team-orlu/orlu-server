// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

func installOrluActionTestPlugin(t *testing.T, th *TestHelper) (*orluTestPlugin, *model.OrluPlugin) {
	t.Helper()
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{th.BasicTeam.Id}, model.NewId())
	require.Nil(t, appErr)
	require.Equal(t, model.OrluPluginStatusEnabled, p.Status)
	addOrluTestBotToChannel(t, th, p, th.BasicChannel)
	return tp, p
}

func (tp *orluTestPlugin) actionRequests() []orluTestEventRequest {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return slices.Clone(tp.actions)
}

// createOrluTestButtonPost creates an attachment post by authorID with one button pointing at url and returns the post and button id.
func createOrluTestButtonPost(t *testing.T, th *TestHelper, authorID, url string) (*model.Post, string) {
	t.Helper()
	post, _, appErr := th.App.CreatePostAsUser(th.Context, &model.Post{
		Message:       "buttons",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        authorID,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{
				Text: "hello",
				Actions: []*model.PostAction{{
					Type:        model.PostActionTypeButton,
					Name:        "go",
					Integration: &model.PostActionIntegration{URL: url},
				}},
			}},
		},
	}, "", true)
	require.Nil(t, appErr)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)
	return post, attachments[0].Actions[0].Id
}

func requireOrluUnsigned(t *testing.T, req orluTestEventRequest) {
	t.Helper()
	assert.Empty(t, req.header.Get("X-Orlu-Plugin-Id"))
	assert.Empty(t, req.header.Get("X-Orlu-Request-Timestamp"))
	assert.Empty(t, req.header.Get("X-Orlu-Signature"))
}

func TestOrluPluginButtonSigned(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p := installOrluActionTestPlugin(t, th)

	t.Run("attachment button", func(t *testing.T) {
		post, actionID := createOrluTestButtonPost(t, th, p.BotUserId, tp.server.URL+"/actions")
		_, _, appErr := th.App.DoPostActionWithCookie(th.Context, post.Id, actionID, th.BasicUser.Id, "", nil, nil, nil, "")
		require.Nil(t, appErr)

		reqs := tp.actionRequests()
		require.Len(t, reqs, 1)
		requireOrluSignedEvent(t, p, reqs[0])
		var body model.PostActionIntegrationRequest
		require.NoError(t, json.Unmarshal(reqs[0].body, &body))
		assert.Equal(t, th.BasicUser.Id, body.UserId)
		assert.Equal(t, post.Id, body.PostId)
	})

	t.Run("orlu_blocks button", func(t *testing.T) {
		actionID := model.NewId()
		post, _, appErr := th.App.CreatePostAsUser(th.Context.WithSession(&model.Session{UserId: p.BotUserId}), &model.Post{
			Message:       "blocks",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        p.BotUserId,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: map[string]any{
					actionID: map[string]any{"type": model.MmBlocksActionTypeExternal, "url": tp.server.URL + "/actions"},
				},
			},
		}, "", true)
		require.Nil(t, appErr)
		require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions))

		before := len(tp.actionRequests())
		_, _, appErr = th.App.DoPostActionWithCookie(th.Context, post.Id, actionID, th.BasicUser.Id, "", nil, nil, nil, model.PostActionIntegrationFormatMmBlock)
		require.Nil(t, appErr)

		reqs := tp.actionRequests()
		require.Len(t, reqs, before+1)
		requireOrluSignedEvent(t, p, reqs[before])
	})
}

func TestOrluPluginButtonFromUserNotSigned(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, _ := installOrluActionTestPlugin(t, th)

	post, actionID := createOrluTestButtonPost(t, th, th.BasicUser.Id, tp.server.URL+"/actions")
	_, _, appErr := th.App.DoPostActionWithCookie(th.Context, post.Id, actionID, th.BasicUser2.Id, "", nil, nil, nil, "")
	require.Nil(t, appErr)

	reqs := tp.actionRequests()
	require.Len(t, reqs, 1)
	requireOrluUnsigned(t, reqs[0])
}

func TestOrluPluginButtonURLBoundary(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p := installOrluActionTestPlugin(t, th)
	root := tp.server.URL

	for _, tc := range []struct {
		name, author, url string
		want              bool
	}{
		{"path under root", p.BotUserId, root + "/actions", true},
		{"root itself", p.BotUserId, root, true},
		{"query under root", p.BotUserId, root + "/a?b=c", true},
		{"lookalike host", p.BotUserId, root + ".evil.example.com/actions", false},
		{"longer port", p.BotUserId, root + "0/actions", false},
		{"suffix without slash", p.BotUserId, root + "X", false},
		{"userinfo trick", p.BotUserId, root + "@evil.example.com/actions", false},
		{"other host", p.BotUserId, "https://example.com/actions", false},
		{"author is not a plugin bot", th.BasicUser.Id, root + "/actions", false},
		{"no author", "", root + "/actions", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := th.App.orluPluginForAction(th.Context, tc.author, tc.url)
			if tc.want {
				require.NotNil(t, got)
				assert.Equal(t, p.Id, got.Id)
			} else {
				assert.Nil(t, got)
			}
		})
	}

	t.Run("disabled plugin", func(t *testing.T) {
		_, appErr := th.App.DisableOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		assert.Nil(t, th.App.orluPluginForAction(th.Context, p.BotUserId, root+"/actions"))
	})
}

func openOrluTestDialog(t *testing.T, th *TestHelper, sessionUserID, url string) model.OpenDialogRequest {
	t.Helper()
	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "", []model.WebsocketEventType{model.WebsocketEventOpenDialog})
	defer closeWS()

	_, triggerID, appErr := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
	require.Nil(t, appErr)
	appErr = th.App.OpenInteractiveDialog(th.Context.WithSession(&model.Session{UserId: sessionUserID}), model.OpenDialogRequest{
		TriggerId: triggerID,
		URL:       url,
		Dialog: model.Dialog{
			CallbackId:  "cb",
			Title:       "Dialog",
			Elements:    []model.DialogElement{{DisplayName: "Name", Name: "name", Type: "text"}},
			SubmitLabel: "Submit",
		},
	})
	require.Nil(t, appErr)

	select {
	case msg := <-messages:
		var sent model.OpenDialogRequest
		require.NoError(t, json.Unmarshal([]byte(msg.GetData()["dialog"].(string)), &sent))
		return sent
	case <-time.After(5 * time.Second):
		require.FailNow(t, "open_dialog event not received")
		return model.OpenDialogRequest{}
	}
}

func orluTestSubmit(th *TestHelper, url string) model.SubmitDialogRequest {
	return model.SubmitDialogRequest{
		URL:        url,
		CallbackId: "cb",
		UserId:     th.BasicUser.Id,
		ChannelId:  th.BasicChannel.Id,
		TeamId:     th.BasicTeam.Id,
		Submission: map[string]any{"name": "value"},
	}
}

func TestOrluPluginDialogRoundTrip(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p := installOrluActionTestPlugin(t, th)
	realURL := tp.server.URL + "/actions"

	sent := openOrluTestDialog(t, th, p.BotUserId, realURL)
	require.True(t, strings.HasPrefix(sent.URL, model.OrluPluginDialogURLPrefix), sent.URL)
	assert.NotContains(t, sent.URL, tp.server.URL)

	_, appErr := th.App.SubmitInteractiveDialog(th.Context, orluTestSubmit(th, sent.URL))
	require.Nil(t, appErr)
	reqs := tp.actionRequests()
	require.Len(t, reqs, 1)
	requireOrluSignedEvent(t, p, reqs[0])
	var body model.SubmitDialogRequest
	require.NoError(t, json.Unmarshal(reqs[0].body, &body))
	assert.Equal(t, "dialog_submission", body.Type)
	assert.Empty(t, body.URL)
	assert.Equal(t, "value", body.Submission["name"])

	_, appErr = th.App.LookupInteractiveDialog(th.Context, orluTestSubmit(th, sent.URL))
	require.Nil(t, appErr)
	reqs = tp.actionRequests()
	require.Len(t, reqs, 2)
	requireOrluSignedEvent(t, p, reqs[1])

	_, appErr = th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, model.ExecuteDialogActionRequest{URL: sent.URL, ChannelId: th.BasicChannel.Id, TeamId: th.BasicTeam.Id})
	require.Nil(t, appErr)
	reqs = tp.actionRequests()
	require.Len(t, reqs, 3)
	requireOrluSignedEvent(t, p, reqs[2])

	t.Run("not opened by a plugin bot", func(t *testing.T) {
		assert.Equal(t, realURL, openOrluTestDialog(t, th, th.BasicUser.Id, realURL).URL)
	})

	t.Run("plugin bot opening a URL outside its root_url", func(t *testing.T) {
		other := "https://example.com/dialog"
		assert.Equal(t, other, openOrluTestDialog(t, th, p.BotUserId, other).URL)
	})
}

func TestOrluPluginDialogForgedURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp, p := installOrluActionTestPlugin(t, th)
	realURL := tp.server.URL + "/actions"

	t.Run("plugin root_url typed by the user is not signed", func(t *testing.T) {
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, orluTestSubmit(th, realURL))
		require.Nil(t, appErr)
		reqs := tp.actionRequests()
		require.Len(t, reqs, 1)
		requireOrluUnsigned(t, reqs[0])
	})

	saveDialog := func(t *testing.T, expireAt int64) string {
		t.Helper()
		d := &model.OrluPluginDialog{PluginId: p.Id, URL: realURL, ExpireAt: expireAt}
		require.NoError(t, th.App.Srv().Store().OrluPlugin().SaveDialog(th.Context, d))
		return model.OrluPluginDialogURLPrefix + d.Id
	}

	requireRejected := func(t *testing.T, token string) {
		t.Helper()
		before := len(tp.actionRequests())

		_, appErr := th.App.SubmitInteractiveDialog(th.Context, orluTestSubmit(th, token))
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "app.orlu_plugin.dialog_invalid.app_error", appErr.Id)

		_, appErr = th.App.LookupInteractiveDialog(th.Context, orluTestSubmit(th, token))
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		_, appErr = th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, model.ExecuteDialogActionRequest{URL: token, ChannelId: th.BasicChannel.Id, TeamId: th.BasicTeam.Id})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		assert.Len(t, tp.actionRequests(), before)
	}

	t.Run("unknown dialog id", func(t *testing.T) {
		requireRejected(t, model.OrluPluginDialogURLPrefix+model.NewId())
	})

	t.Run("expired dialog", func(t *testing.T) {
		requireRejected(t, saveDialog(t, model.GetMillis()-1))
	})

	t.Run("plugin no longer active", func(t *testing.T) {
		token := saveDialog(t, model.GetMillis()+orluPluginDialogTTL.Milliseconds())
		_, appErr := th.App.DisableOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		requireRejected(t, token)
	})
}
