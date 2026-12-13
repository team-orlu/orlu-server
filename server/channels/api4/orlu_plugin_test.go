// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

// fakeOrluPlugin serves a manifest and accepts install calls, keeping the last bot token it was sent.
type fakeOrluPlugin struct {
	mu            sync.Mutex
	server        *httptest.Server
	manifest      model.OrluPluginManifest
	installStatus int
	botToken      string
}

func newFakeOrluPlugin(t *testing.T) *fakeOrluPlugin {
	fp := &fakeOrluPlugin{installStatus: http.StatusOK}
	fp.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fp.mu.Lock()
		defer fp.mu.Unlock()
		switch r.URL.Path {
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(fp.manifest)
		case "/orlu/install":
			var payload model.OrluPluginInstallPayload
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if fp.installStatus == http.StatusOK {
				fp.botToken = payload.BotAccessToken
			}
			w.WriteHeader(fp.installStatus)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(fp.server.Close)
	fp.manifest = model.OrluPluginManifest{
		Id:          "com.test" + model.NewId()[:10] + ".plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		IconURL:     "https://example.com/icon.png",
		RootURL:     fp.server.URL,
		Permissions: []string{model.OrluPluginPermPostMessages},
		Events:      []string{model.OrluPluginEventBotAddedToChannel},
		Settings: []model.OrluPluginSettingDef{
			{Key: "token", Type: "secret", Label: "Token"},
			{Key: "channel", Type: "text", Label: "Channel"},
		},
	}
	return fp
}

func (fp *fakeOrluPlugin) manifestURL() string { return fp.server.URL + "/manifest.json" }

func (fp *fakeOrluPlugin) set(f func(fp *fakeOrluPlugin)) {
	fp.mu.Lock()
	defer fp.mu.Unlock()
	f(fp)
}

// orluCall sends a request and returns the status code and body, or the error text for an error status.
func orluCall(t *testing.T, client *model.Client4, method, url, body string) (int, []byte) {
	t.Helper()
	resp, err := client.DoAPIRequestWithHeaders(context.Background(), method, url, body, nil)
	require.NotNil(t, resp, "%v", err)
	defer resp.Body.Close()
	if err != nil {
		return resp.StatusCode, []byte(err.Error())
	}
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, b
}

func setupOrluPluginAPI(t *testing.T) *TestHelper {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1"
		*cfg.ServiceSettings.EnableDeveloper = true
	})
	return th
}

func TestOrluPluginAPI(t *testing.T) {
	th := setupOrluPluginAPI(t)
	admin := th.SystemAdminClient
	teamAdmin := th.Client // BasicUser, made team admin of BasicTeam below
	th.UpdateUserToTeamAdmin(t, th.BasicUser, th.BasicTeam)
	// Created by the system admin: th.CreateTeam would make BasicUser their admin.
	otherTeam := th.CreateTeamWithClient(t, admin)
	th.LinkUserToTeam(t, th.BasicUser, otherTeam)    // a member there, but not its admin
	outsideTeam := th.CreateTeamWithClient(t, admin) // the bot never joins this one

	fp := newFakeOrluPlugin(t)
	installBody := `{"manifest_url":"` + fp.manifestURL() + `","team_ids":["` + th.BasicTeam.Id + `","` + otherTeam.Id + `"]}`

	t.Run("regular user cannot install", func(t *testing.T) {
		status, _ := orluCall(t, teamAdmin, http.MethodPost, "/orlu-plugins", installBody)
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, teamAdmin, http.MethodPost, "/orlu-plugins/preview", `{"manifest_url":"`+fp.manifestURL()+`"}`)
		assert.Equal(t, http.StatusForbidden, status)
	})

	t.Run("install with an unknown team is a bad request", func(t *testing.T) {
		status, _ := orluCall(t, admin, http.MethodPost, "/orlu-plugins", `{"manifest_url":"`+fp.manifestURL()+`","team_ids":["`+model.NewId()+`"]}`)
		assert.Equal(t, http.StatusBadRequest, status)
	})

	t.Run("preview returns the manifest", func(t *testing.T) {
		status, body := orluCall(t, admin, http.MethodPost, "/orlu-plugins/preview", `{"manifest_url":"`+fp.manifestURL()+`"}`)
		require.Equal(t, http.StatusOK, status, string(body))
		var m model.OrluPluginManifest
		require.NoError(t, json.Unmarshal(body, &m))
		assert.Equal(t, fp.manifest.Id, m.Id)
	})

	status, body := orluCall(t, admin, http.MethodPost, "/orlu-plugins", installBody)
	require.Equal(t, http.StatusCreated, status, string(body))
	var plugin model.OrluPlugin
	require.NoError(t, json.Unmarshal(body, &plugin))
	assert.Equal(t, model.OrluPluginStatusEnabled, plugin.Status)
	stored, appErr := th.App.GetOrluPlugin(th.Context, plugin.Id)
	require.Nil(t, appErr)
	assert.NotContains(t, string(body), stored.Secret)
	base := "/orlu-plugins/" + plugin.Id

	t.Run("list and detail", func(t *testing.T) {
		// Far-future attempts keep the delivery worker off these rows.
		far := model.GetMillis() + 3600*1000
		ds := []*model.OrluPluginDelivery{{PluginId: plugin.Id, Payload: "{}", NextAttemptAt: far}, {PluginId: plugin.Id, Payload: "{}", NextAttemptAt: far}, {PluginId: plugin.Id, Payload: "{}", NextAttemptAt: far}}
		require.NoError(t, th.App.Srv().Store().OrluPlugin().EnqueueDeliveries(th.Context, ds))
		require.NoError(t, th.App.Srv().Store().OrluPlugin().MarkDelivered(th.Context, ds[0].Id, model.GetMillis()))
		require.NoError(t, th.App.Srv().Store().OrluPlugin().MarkDelivered(th.Context, ds[1].Id, model.GetMillis()))
		require.NoError(t, th.App.Srv().Store().OrluPlugin().MarkFailed(th.Context, ds[2].Id, model.GetMillis()))

		status, body := orluCall(t, admin, http.MethodGet, base, "")
		require.Equal(t, http.StatusOK, status, string(body))
		assert.NotContains(t, string(body), stored.Secret)
		var got struct {
			model.OrluPlugin
			TeamIDs      []string `json:"team_ids"`
			Delivered24h *int64   `json:"delivered_24h"`
			Failed24h    *int64   `json:"failed_24h"`
		}
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, plugin.Id, got.Id)
		assert.ElementsMatch(t, []string{th.BasicTeam.Id, otherTeam.Id}, got.TeamIDs)
		require.NotNil(t, got.Delivered24h)
		require.NotNil(t, got.Failed24h)
		assert.EqualValues(t, 2, *got.Delivered24h)
		assert.EqualValues(t, 1, *got.Failed24h)

		status, body = orluCall(t, admin, http.MethodGet, "/orlu-plugins", "")
		require.Equal(t, http.StatusOK, status, string(body))
		var list []map[string]any
		require.NoError(t, json.Unmarshal(body, &list))
		i := slices.IndexFunc(list, func(p map[string]any) bool { return p["id"] == plugin.Id })
		require.GreaterOrEqual(t, i, 0)
		assert.Contains(t, list[i], "team_ids")
		assert.Contains(t, list[i], "delivered_24h")
		assert.Contains(t, list[i], "failed_24h")

		status, _ = orluCall(t, teamAdmin, http.MethodGet, "/orlu-plugins", "")
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, teamAdmin, http.MethodGet, base, "")
		assert.Equal(t, http.StatusForbidden, status)
	})

	t.Run("team admin manages only its own team's settings", func(t *testing.T) {
		status, body := orluCall(t, teamAdmin, http.MethodPut, base+"/settings/teams/"+th.BasicTeam.Id, `{"token":"team-secret","channel":"town-square"}`)
		require.Equal(t, http.StatusOK, status, string(body))
		assert.NotContains(t, string(body), "team-secret")
		var view map[string]any
		require.NoError(t, json.Unmarshal(body, &view))
		assert.Equal(t, map[string]any{"configured": true}, view["token"])
		assert.Equal(t, "town-square", view["channel"])

		status, body = orluCall(t, teamAdmin, http.MethodGet, base+"/settings/teams/"+th.BasicTeam.Id, "")
		require.Equal(t, http.StatusOK, status)
		assert.NotContains(t, string(body), "team-secret")

		status, _ = orluCall(t, teamAdmin, http.MethodPut, base+"/settings/teams/"+otherTeam.Id, `{"channel":"x"}`)
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, teamAdmin, http.MethodGet, base+"/settings/teams/"+otherTeam.Id, "")
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, teamAdmin, http.MethodGet, base+"/settings", "")
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, teamAdmin, http.MethodPut, base+"/settings", `{"channel":"x"}`)
		assert.Equal(t, http.StatusForbidden, status)
	})

	t.Run("admin manages server defaults", func(t *testing.T) {
		status, body := orluCall(t, admin, http.MethodPut, base+"/settings", `{"token":"server-secret","channel":"general"}`)
		require.Equal(t, http.StatusOK, status, string(body))
		assert.NotContains(t, string(body), "server-secret")
		status, body = orluCall(t, admin, http.MethodPut, base+"/settings", `{"channel":null}`)
		require.Equal(t, http.StatusOK, status, string(body))
		var view map[string]any
		require.NoError(t, json.Unmarshal(body, &view))
		assert.NotContains(t, view, "channel")
		assert.Contains(t, view, "token")

		status, _ = orluCall(t, admin, http.MethodPut, base+"/settings", `{"nope":"x"}`)
		assert.Equal(t, http.StatusBadRequest, status)
		status, _ = orluCall(t, admin, http.MethodGet, base+"/settings/teams/"+outsideTeam.Id, "")
		assert.Equal(t, http.StatusBadRequest, status, "the bot is not in that team")
	})

	t.Run("team admin cannot run plugin lifecycle", func(t *testing.T) {
		for _, c := range []struct{ method, url, body string }{
			{http.MethodPost, base + "/enable", ""},
			{http.MethodPost, base + "/disable", ""},
			{http.MethodPost, base + "/reconnect", ""},
			{http.MethodPost, base + "/refresh", ""},
			{http.MethodDelete, base, ""},
			{http.MethodPut, base + "/teams", `{"team_ids":["` + th.BasicTeam.Id + `"]}`},
		} {
			status, _ := orluCall(t, teamAdmin, c.method, c.url, c.body)
			assert.Equal(t, http.StatusForbidden, status, c.method+" "+c.url)
		}
	})

	t.Run("plugin bot reads its effective settings", func(t *testing.T) {
		bot := th.CreateClient()
		fp.mu.Lock()
		bot.SetToken(fp.botToken)
		fp.mu.Unlock()

		status, body := orluCall(t, bot, http.MethodGet, "/orlu-plugins/me/settings?team_id="+th.BasicTeam.Id, "")
		require.Equal(t, http.StatusOK, status, string(body))
		var got map[string]string
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, "team-secret", got["token"], "secrets come in plain text to the plugin itself")
		assert.Equal(t, "town-square", got["channel"])

		status, _ = orluCall(t, bot, http.MethodGet, "/orlu-plugins/me/settings?team_id="+outsideTeam.Id, "")
		assert.Equal(t, http.StatusForbidden, status)
		status, _ = orluCall(t, bot, http.MethodGet, "/orlu-plugins/me/settings", "")
		assert.Equal(t, http.StatusBadRequest, status, "team_id is required")
		status, _ = orluCall(t, teamAdmin, http.MethodGet, "/orlu-plugins/me/settings?team_id="+th.BasicTeam.Id, "")
		assert.Equal(t, http.StatusForbidden, status, "not a plugin bot")
	})

	t.Run("team plugin list", func(t *testing.T) {
		status, body := orluCall(t, teamAdmin, http.MethodGet, "/teams/"+th.BasicTeam.Id+"/orlu-plugins", "")
		require.Equal(t, http.StatusOK, status, string(body))
		var list []map[string]any
		require.NoError(t, json.Unmarshal(body, &list))
		require.Len(t, list, 1)
		keys := []string{}
		for k := range list[0] {
			keys = append(keys, k)
		}
		assert.ElementsMatch(t, []string{"id", "name", "icon_url", "status", "settings"}, keys)
		assert.Equal(t, plugin.Id, list[0]["id"])
		assert.Equal(t, "Test Plugin", list[0]["name"])
		assert.Equal(t, "https://example.com/icon.png", list[0]["icon_url"])
		assert.Equal(t, model.OrluPluginStatusEnabled, list[0]["status"])
		assert.Len(t, list[0]["settings"], 2)

		status, body = orluCall(t, admin, http.MethodGet, "/teams/"+outsideTeam.Id+"/orlu-plugins", "")
		require.Equal(t, http.StatusOK, status)
		assert.JSONEq(t, "[]", string(body))

		status, _ = orluCall(t, teamAdmin, http.MethodGet, "/teams/"+otherTeam.Id+"/orlu-plugins", "")
		assert.Equal(t, http.StatusForbidden, status)
	})

	t.Run("set teams", func(t *testing.T) {
		status, _ := orluCall(t, admin, http.MethodPut, base+"/teams", `{"team_ids":["`+model.NewId()+`"]}`)
		assert.Equal(t, http.StatusBadRequest, status)
		status, body := orluCall(t, admin, http.MethodPut, base+"/teams", `{"team_ids":["`+th.BasicTeam.Id+`"]}`)
		require.Equal(t, http.StatusOK, status, string(body))
		ids, appErr := th.App.GetOrluPluginTeamIDs(th.Context, plugin.Id)
		require.Nil(t, appErr)
		assert.Equal(t, []string{th.BasicTeam.Id}, ids)
	})

	t.Run("refresh needs approval for more access", func(t *testing.T) {
		fp.set(func(fp *fakeOrluPlugin) {
			fp.manifest.Version = "2.0.0"
			fp.manifest.Permissions = append(fp.manifest.Permissions, model.OrluPluginPermReadChannelEvents)
		})
		status, body := orluCall(t, admin, http.MethodPost, base+"/refresh", "")
		require.Equal(t, http.StatusOK, status, string(body))
		var got struct {
			NeedsApproval bool                      `json:"needs_approval"`
			Manifest      *model.OrluPluginManifest `json:"manifest"`
			Plugin        *model.OrluPlugin         `json:"plugin"`
		}
		require.NoError(t, json.Unmarshal(body, &got))
		assert.True(t, got.NeedsApproval)
		require.NotNil(t, got.Manifest)
		assert.Equal(t, "2.0.0", got.Manifest.Version)
		assert.Nil(t, got.Plugin)
		assert.Contains(t, string(body), `"plugin":null`)

		status, body = orluCall(t, admin, http.MethodPost, base+"/refresh?approve=true", "")
		require.Equal(t, http.StatusOK, status, string(body))
		got.Plugin = nil
		require.NoError(t, json.Unmarshal(body, &got))
		assert.False(t, got.NeedsApproval)
		require.NotNil(t, got.Plugin)
		assert.Equal(t, "2.0.0", got.Plugin.Manifest.Version)
		assert.NotContains(t, string(body), stored.Secret)
	})

	t.Run("disable, enable, reconnect, delete", func(t *testing.T) {
		status, body := orluCall(t, admin, http.MethodPost, base+"/disable", "")
		require.Equal(t, http.StatusOK, status, string(body))
		var p model.OrluPlugin
		require.NoError(t, json.Unmarshal(body, &p))
		assert.Equal(t, model.OrluPluginStatusDisabled, p.Status)

		status, body = orluCall(t, admin, http.MethodPost, base+"/enable", "")
		require.Equal(t, http.StatusOK, status, string(body))
		require.NoError(t, json.Unmarshal(body, &p))
		assert.Equal(t, model.OrluPluginStatusEnabled, p.Status)

		status, body = orluCall(t, admin, http.MethodPost, base+"/reconnect", "")
		require.Equal(t, http.StatusOK, status, string(body))
		assert.NotContains(t, string(body), stored.Secret)

		status, _ = orluCall(t, admin, http.MethodDelete, base, "")
		require.Equal(t, http.StatusOK, status)
		status, _ = orluCall(t, admin, http.MethodGet, base, "")
		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("install whose callback fails still returns the plugin", func(t *testing.T) {
		fp2 := newFakeOrluPlugin(t)
		fp2.installStatus = http.StatusInternalServerError
		status, body := orluCall(t, admin, http.MethodPost, "/orlu-plugins", `{"manifest_url":"`+fp2.manifestURL()+`","team_ids":["`+th.BasicTeam.Id+`"]}`)
		require.Equal(t, http.StatusCreated, status, string(body))
		var p model.OrluPlugin
		require.NoError(t, json.Unmarshal(body, &p))
		assert.Equal(t, model.OrluPluginStatusConnectFailed, p.Status)
		assert.NotEmpty(t, p.Id)
	})
}
