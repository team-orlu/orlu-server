// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/i18n"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

// orluTestPlugin is an httptest server playing the plugin: it serves the manifest and records install calls.
type orluTestPlugin struct {
	mu             sync.Mutex
	server         *httptest.Server
	manifest       model.OrluPluginManifest
	installStatus  int
	installs       []model.OrluPluginInstallPayload
	installHeaders []http.Header
	uninstalls     int
	eventsStatus   int
	events         []orluTestEventRequest
	commandStatus  int
	commandReply   string
	commands       []orluTestEventRequest
	actions        []orluTestEventRequest
	actionReply    string
}

type orluTestEventRequest struct {
	body   []byte
	header http.Header
}

func newOrluTestPlugin(t *testing.T, id string, triggers ...string) *orluTestPlugin {
	tp := &orluTestPlugin{installStatus: http.StatusOK, eventsStatus: http.StatusOK, commandStatus: http.StatusOK, commandReply: "{}", actionReply: "{}"}
	tp.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tp.mu.Lock()
		defer tp.mu.Unlock()
		switch r.URL.Path {
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(tp.manifest)
		case "/orlu/install":
			var payload model.OrluPluginInstallPayload
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &payload)
			tp.installs = append(tp.installs, payload)
			tp.installHeaders = append(tp.installHeaders, r.Header.Clone())
			w.WriteHeader(tp.installStatus)
		case "/orlu/uninstall":
			tp.uninstalls++
			w.WriteHeader(http.StatusInternalServerError)
		case "/orlu/events":
			body, _ := io.ReadAll(r.Body)
			tp.events = append(tp.events, orluTestEventRequest{body: body, header: r.Header.Clone()})
			w.WriteHeader(tp.eventsStatus)
		case "/orlu/commands":
			body, _ := io.ReadAll(r.Body)
			tp.commands = append(tp.commands, orluTestEventRequest{body: body, header: r.Header.Clone()})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tp.commandStatus)
			_, _ = io.WriteString(w, tp.commandReply)
		case "/actions":
			body, _ := io.ReadAll(r.Body)
			tp.actions = append(tp.actions, orluTestEventRequest{body: body, header: r.Header.Clone()})
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, tp.actionReply)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(tp.server.Close)

	commands := []model.OrluPluginCommand{}
	for _, trig := range triggers {
		commands = append(commands, model.OrluPluginCommand{Trigger: trig})
	}
	tp.manifest = model.OrluPluginManifest{
		Id:            id,
		Name:          "Test Plugin",
		Version:       "1.0.0",
		RootURL:       tp.server.URL,
		Permissions:   []string{model.OrluPluginPermPostMessages},
		SlashCommands: commands,
		Events:        []string{model.OrluPluginEventBotAddedToChannel},
	}
	return tp
}

func (tp *orluTestPlugin) manifestURL() string { return tp.server.URL + "/manifest.json" }

func (tp *orluTestPlugin) lastInstall() model.OrluPluginInstallPayload {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return tp.installs[len(tp.installs)-1]
}

func (tp *orluTestPlugin) set(f func(tp *orluTestPlugin)) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	f(tp)
}

func orluTestPluginID() string { return "com.test" + model.NewId()[:10] + ".plugin" }

func requireOrluPluginTeams(t *testing.T, th *TestHelper, id string, want ...string) {
	t.Helper()
	got, appErr := th.App.GetOrluPluginTeamIDs(th.Context, id)
	require.Nil(t, appErr)
	assert.ElementsMatch(t, want, got)
}

func TestInstallOrluPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	teamA := th.CreateTeam(t)
	th.CreateTeam(t) // the bot must stay out of teams it was not given

	tp := newOrluTestPlugin(t, orluTestPluginID(), "orlutest"+model.NewId()[:6])
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{teamA.Id}, model.NewId())
	require.Nil(t, appErr)

	assert.Equal(t, model.OrluPluginStatusEnabled, p.Status)
	assert.Equal(t, tp.manifestURL(), p.ManifestURL)
	assert.Len(t, p.Secret, 64)

	bot, appErr := th.App.GetBot(th.Context, p.BotUserId, false)
	require.Nil(t, appErr)
	assert.Equal(t, tp.manifest.Id, bot.OwnerId)
	assert.False(t, bot.HasUserOwner())
	assert.Equal(t, "Test Plugin", bot.DisplayName)
	requireOrluPluginTeams(t, th, p.Id, teamA.Id)

	install := tp.lastInstall()
	assert.Equal(t, p.Id, install.PluginId)
	assert.Equal(t, p.BotUserId, install.BotUserId)
	assert.Equal(t, p.Secret, install.Secret)
	assert.Empty(t, tp.installHeaders[0].Get("X-Orlu-Signature"))

	session, appErr := th.App.GetSession(install.BotAccessToken)
	require.Nil(t, appErr, "install token must authenticate as the bot")
	assert.Equal(t, p.BotUserId, session.UserId)

	got, appErr := th.App.GetOrluPluginForBot(th.Context, p.BotUserId)
	require.Nil(t, appErr)
	assert.Equal(t, p.Id, got.Id)
	got, appErr = th.App.GetOrluPluginForBot(th.Context, model.NewId())
	require.Nil(t, appErr)
	assert.Nil(t, got)

	t.Run("no teams", func(t *testing.T) {
		tp := newOrluTestPlugin(t, orluTestPluginID())
		_, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), nil, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})
}

func TestInstallOrluPluginCallbackFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	tp.installStatus = http.StatusInternalServerError

	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusConnectFailed, p.Status)
	firstToken := tp.lastInstall().BotAccessToken

	tp.set(func(tp *orluTestPlugin) { tp.installStatus = http.StatusOK })
	p, appErr = th.App.ReconnectOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusEnabled, p.Status)

	stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusEnabled, stored.Status)

	// Reconnect issues a fresh token and revokes the one sent with the failed install.
	_, appErr = th.App.GetSession(firstToken)
	assert.NotNil(t, appErr)
	_, appErr = th.App.GetSession(tp.lastInstall().BotAccessToken)
	assert.Nil(t, appErr)
}

type orluTestBuiltinCommand struct{ trigger string }

func (c *orluTestBuiltinCommand) GetTrigger() string { return c.trigger }
func (c *orluTestBuiltinCommand) GetCommand(a *App, T i18n.TranslateFunc) *model.Command {
	return &model.Command{Trigger: c.trigger}
}
func (c *orluTestBuiltinCommand) DoCommand(a *App, rctx request.CTX, args *model.CommandArgs, message string) *model.CommandResponse {
	return &model.CommandResponse{}
}

// Not parallel: it registers a built-in command, and the registry is a plain global map.
func TestInstallOrluPluginTriggerConflict(t *testing.T) {
	// The real /invite lives in the slashcommands package, which the app tests do not link.
	if GetCommandProvider("invite") == nil {
		RegisterCommandProvider(&orluTestBuiltinCommand{trigger: "invite"})
	}

	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	before, appErr := th.App.GetOrluPlugins(th.Context)
	require.Nil(t, appErr)

	t.Run("built-in command", func(t *testing.T) {
		tp := newOrluTestPlugin(t, orluTestPluginID(), "invite")
		_, appErr := th.App.PreviewOrluPlugin(th.Context, tp.manifestURL())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.orlu_plugin.trigger_taken.app_error", appErr.Id)

		_, appErr = th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.orlu_plugin.trigger_taken.app_error", appErr.Id)
	})

	trigger := "orlutest" + model.NewId()[:6]
	first := newOrluTestPlugin(t, orluTestPluginID(), trigger)
	installed, appErr := th.App.InstallOrluPlugin(th.Context, first.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)

	t.Run("other plugin", func(t *testing.T) {
		tp := newOrluTestPlugin(t, orluTestPluginID(), trigger)
		_, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.orlu_plugin.trigger_taken.app_error", appErr.Id)
		assert.Empty(t, tp.installs)
	})

	after, appErr := th.App.GetOrluPlugins(th.Context)
	require.Nil(t, appErr)
	assert.Len(t, after, len(before)+1, "only the first plugin is installed")
	assert.True(t, th.App.orluPluginCommandTriggerTaken(th.Context, trigger, ""))
	assert.False(t, th.App.orluPluginCommandTriggerTaken(th.Context, trigger, installed.Id), "a plugin does not conflict with itself")
}

func TestInstallOrluPluginDuplicate(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	_, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)

	_, appErr = th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	assert.Len(t, tp.installs, 1)
}

func TestDisableEnableOrluPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)

	require.NoError(t, th.App.Srv().Store().OrluPlugin().EnqueueDeliveries(th.Context, []*model.OrluPluginDelivery{{PluginId: p.Id, Payload: "{}"}}))

	p, appErr = th.App.DisableOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusDisabled, p.Status)
	bot, appErr := th.App.GetBot(th.Context, p.BotUserId, true)
	require.Nil(t, appErr)
	assert.NotZero(t, bot.DeleteAt)
	_, appErr = th.App.GetSession(tp.lastInstall().BotAccessToken)
	assert.NotNil(t, appErr, "a disabled bot's token must not authenticate")

	due, err := th.App.Srv().Store().OrluPlugin().ClaimDueDeliveries(th.Context, model.GetMillis()+1000, 100, 1000)
	require.NoError(t, err)
	for _, d := range due {
		assert.NotEqual(t, p.Id, d.PluginId, "pending deliveries are dropped on disable")
	}

	_, appErr = th.App.ReconnectOrluPlugin(th.Context, p.Id)
	require.NotNil(t, appErr, "a disabled plugin must be enabled before it is reconnected")
	assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)

	p, appErr = th.App.EnableOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusEnabled, p.Status)
	bot, appErr = th.App.GetBot(th.Context, p.BotUserId, false)
	require.Nil(t, appErr)
	assert.Zero(t, bot.DeleteAt)
	_, appErr = th.App.GetSession(tp.lastInstall().BotAccessToken)
	assert.Nil(t, appErr, "the plugin's token works again after enable")

	_, appErr = th.App.EnableOrluPlugin(th.Context, p.Id)
	require.NotNil(t, appErr, "only a disabled plugin can be enabled")
	assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
}

func TestDisableEnableOrluPluginNeverConnected(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	tp.installStatus = http.StatusInternalServerError
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)
	require.Equal(t, model.OrluPluginStatusConnectFailed, p.Status)
	_, appErr = th.App.GetSession(tp.lastInstall().BotAccessToken)
	assert.NotNil(t, appErr, "the token from a failed install call is revoked")

	_, appErr = th.App.DisableOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)

	p, appErr = th.App.EnableOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusConnectFailed, p.Status, "enable must not skip the install callback")
	bot, appErr := th.App.GetBot(th.Context, p.BotUserId, false)
	require.Nil(t, appErr)
	assert.Zero(t, bot.DeleteAt)

	tp.set(func(tp *orluTestPlugin) { tp.installStatus = http.StatusOK })
	p, appErr = th.App.ReconnectOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusEnabled, p.Status)
}

func TestDeleteOrluPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)

	// The test plugin answers uninstall with 500; delete goes ahead anyway.
	require.Nil(t, th.App.DeleteOrluPlugin(th.Context, p.Id))
	assert.Equal(t, 1, tp.uninstalls)

	_, appErr = th.App.GetOrluPlugin(th.Context, p.Id)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

	bot, appErr := th.App.GetBot(th.Context, p.BotUserId, true)
	require.Nil(t, appErr)
	assert.NotZero(t, bot.DeleteAt)

	tokens, err := th.App.Srv().Store().UserAccessToken().GetByUser(p.BotUserId, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, tokens)
}

func TestDeleteOrluPluginBotGone(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)
	require.NoError(t, th.App.Srv().Store().OrluPlugin().SetSettings(th.Context, p.Id, "", map[string]string{"x": "y"}, nil))

	// An admin removed the bot for good before the plugin was deleted.
	require.Nil(t, th.App.PermanentDeleteBot(th.Context, p.BotUserId))

	require.Nil(t, th.App.DeleteOrluPlugin(th.Context, p.Id))
	_, appErr = th.App.GetOrluPlugin(th.Context, p.Id)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
	stored, err := th.App.Srv().Store().OrluPlugin().GetSettings(th.Context, p.Id, "")
	require.NoError(t, err)
	assert.Empty(t, stored)
}

func TestRefreshOrluPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	team := th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID(), "orlutest"+model.NewId()[:6])
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)

	t.Run("commands only", func(t *testing.T) {
		newTrigger := "orlutest" + model.NewId()[:6]
		tp.set(func(tp *orluTestPlugin) {
			tp.manifest.SlashCommands = []model.OrluPluginCommand{{Trigger: newTrigger}}
		})
		got, m, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
		require.Nil(t, appErr)
		assert.Equal(t, newTrigger, m.SlashCommands[0].Trigger)
		assert.Equal(t, newTrigger, got.Manifest.SlashCommands[0].Trigger)
	})

	t.Run("more permissions", func(t *testing.T) {
		tp.set(func(tp *orluTestPlugin) {
			tp.manifest.Version = "2.0.0"
			tp.manifest.Permissions = append(tp.manifest.Permissions, model.OrluPluginPermReadChannelEvents)
			tp.manifest.Events = append(tp.manifest.Events, model.OrluPluginEventPostCreated)
		})

		_, m, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Equal(t, "app.orlu_plugin.refresh.needs_approval", appErr.Id)
		require.NotNil(t, m)
		assert.Equal(t, "2.0.0", m.Version)
		stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "1.0.0", stored.Manifest.Version, "nothing changes without approval")

		got, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, true)
		require.Nil(t, appErr)
		assert.Equal(t, "2.0.0", got.Manifest.Version)
		stored, appErr = th.App.GetOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		assert.Contains(t, stored.Manifest.Events, model.OrluPluginEventPostCreated)
	})

	t.Run("root url changed", func(t *testing.T) {
		newRoot := tp.server.URL + "/v2"
		tp.set(func(tp *orluTestPlugin) { tp.manifest.RootURL = newRoot })

		_, m, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.orlu_plugin.refresh.needs_approval", appErr.Id)
		assert.Equal(t, newRoot, m.RootURL)
		stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		assert.Equal(t, tp.server.URL, stored.Manifest.RootURL, "requests keep going to the approved root until approval")

		got, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, true)
		require.Nil(t, appErr)
		assert.Equal(t, newRoot, got.Manifest.RootURL)
	})

	t.Run("manifest id changed", func(t *testing.T) {
		tp.set(func(tp *orluTestPlugin) { tp.manifest.Id = orluTestPluginID() })
		_, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})
}

func TestSetOrluPluginTeams(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	teamA, teamB, teamC := th.CreateTeam(t), th.CreateTeam(t), th.CreateTeam(t)

	tp := newOrluTestPlugin(t, orluTestPluginID())
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{teamA.Id, teamB.Id}, model.NewId())
	require.Nil(t, appErr)
	requireOrluPluginTeams(t, th, p.Id, teamA.Id, teamB.Id)

	require.Nil(t, th.App.SetOrluPluginTeams(th.Context, p.Id, []string{teamB.Id, teamC.Id}))
	requireOrluPluginTeams(t, th, p.Id, teamB.Id, teamC.Id)

	appErr = th.App.SetOrluPluginTeams(th.Context, p.Id, []string{})
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	requireOrluPluginTeams(t, th, p.Id, teamB.Id, teamC.Id)
}
