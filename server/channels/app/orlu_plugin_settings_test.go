// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

// installOrluSettingsTestPlugin installs a plugin with text, bool, select and secret settings into a new team.
func installOrluSettingsTestPlugin(t *testing.T, th *TestHelper) (*orluTestPlugin, *model.OrluPlugin, *model.Team) {
	t.Helper()
	team := th.CreateTeam(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	tp.set(func(tp *orluTestPlugin) {
		tp.manifest.Settings = []model.OrluPluginSettingDef{
			{Key: "org", Type: "text", Label: "Org", Default: "acme"},
			{Key: "notify", Type: "bool", Label: "Notify", Default: false},
			{Key: "color", Type: "select", Label: "Color", Options: []model.OrluPluginSettingOption{{Value: "red"}, {Value: "blue"}}},
			{Key: "token", Type: "secret", Label: "Token"},
		}
	})
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{team.Id}, model.NewId())
	require.Nil(t, appErr)
	return tp, p, team
}

func orluSettingsPatch(kv ...any) map[string]*string {
	patch := map[string]*string{}
	for i := 0; i < len(kv); i += 2 {
		if kv[i+1] == nil {
			patch[kv[i].(string)] = nil
		} else {
			patch[kv[i].(string)] = model.NewPointer(kv[i+1].(string))
		}
	}
	return patch
}

func requireOrluEffective(t *testing.T, th *TestHelper, pluginID, teamID string, want map[string]string) {
	t.Helper()
	got, appErr := th.App.GetEffectiveOrluPluginSettings(th.Context, pluginID, teamID)
	require.Nil(t, appErr)
	assert.Equal(t, want, got)
}

func TestOrluPluginSettingsLayers(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	_, p, team := installOrluSettingsTestPlugin(t, th)

	requireOrluEffective(t, th, p.Id, team.Id, map[string]string{"org": "acme", "notify": "false"})

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, "", orluSettingsPatch("org", "server", "color", "red")))
	requireOrluEffective(t, th, p.Id, team.Id, map[string]string{"org": "server", "notify": "false", "color": "red"})

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("org", "team", "notify", "true")))
	requireOrluEffective(t, th, p.Id, team.Id, map[string]string{"org": "team", "notify": "true", "color": "red"})
	requireOrluEffective(t, th, p.Id, "", map[string]string{"org": "server", "notify": "false", "color": "red"})

	view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, map[string]any{"org": "team", "notify": "true"}, view, "the view shows only the team's own values")

	// A missing key keeps its value; nil deletes it.
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("org", nil)))
	requireOrluEffective(t, th, p.Id, team.Id, map[string]string{"org": "server", "notify": "true", "color": "red"})

	t.Run("team the bot is not in", func(t *testing.T) {
		other := th.CreateTeam(t)
		appErr := th.App.UpdateOrluPluginSettings(th.Context, p.Id, other.Id, orluSettingsPatch("org", "x"))
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "app.orlu_plugin.settings.team_not_added.app_error", appErr.Id)

		_, appErr = th.App.GetOrluPluginSettingsView(th.Context, p.Id, other.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		_, appErr = th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, other.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("team the bot left", func(t *testing.T) {
		other := th.CreateTeam(t)
		require.Nil(t, th.App.SetOrluPluginTeams(th.Context, p.Id, []string{other.Id}))
		_, appErr := th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, team.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.orlu_plugin.settings.team_not_added.app_error", appErr.Id)
	})
}

func TestOrluPluginSettingsSecretMasked(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	_, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "s3cr3t")))

	view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, map[string]any{"token": map[string]any{"configured": true}}, view)
	eff, appErr := th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, "s3cr3t", eff["token"])

	// An empty secret deletes it.
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "")))
	view, appErr = th.App.GetOrluPluginSettingsView(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Empty(t, view)
}

func TestOrluPluginSettingsValidation(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	_, p, team := installOrluSettingsTestPlugin(t, th)

	for name, tc := range map[string]struct {
		patch map[string]*string
		id    string
	}{
		"bool yes":          {orluSettingsPatch("notify", "yes"), "app.orlu_plugin.settings.invalid_value.app_error"},
		"bool empty":        {orluSettingsPatch("notify", ""), "app.orlu_plugin.settings.invalid_value.app_error"},
		"select not option": {orluSettingsPatch("color", "green"), "app.orlu_plugin.settings.invalid_value.app_error"},
		"unknown key":       {orluSettingsPatch("nope", "x"), "app.orlu_plugin.settings.unknown_key.app_error"},
		"unknown key nil":   {orluSettingsPatch("nope", nil), "app.orlu_plugin.settings.unknown_key.app_error"},
		// The valid org value must not be saved when another key in the patch is bad.
		"all or nothing": {orluSettingsPatch("org", "saved?", "notify", "yes"), "app.orlu_plugin.settings.invalid_value.app_error"},
	} {
		t.Run(name, func(t *testing.T) {
			appErr := th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, tc.patch)
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
			assert.Equal(t, tc.id, appErr.Id)
		})
	}

	view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Empty(t, view)
}

func orluTestSettingsEvents(t *testing.T, th *TestHelper, pluginID string) []model.OrluPluginEvent {
	t.Helper()
	var payloads []string
	require.NoError(t, th.SQLStore.GetMaster().Select(&payloads,
		"SELECT payload FROM orlupluginDeliveries WHERE pluginid=$1 AND payload->>'type'=$2 ORDER BY createat", pluginID, model.OrluPluginEventSettingsChanged))
	evs := make([]model.OrluPluginEvent, len(payloads))
	for i, s := range payloads {
		require.NoError(t, json.Unmarshal([]byte(s), &evs[i]))
	}
	return evs
}

// Not parallel: other delivery tests clear the shared pending queue.
func TestOrluPluginSettingsChangedEvent(t *testing.T) {
	th := setupOrluPluginHTTP(t)
	_, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "s3cr3t", "org", "team-org")))
	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 1 }, 5*time.Second, 20*time.Millisecond)

	var raw string
	require.NoError(t, th.SQLStore.GetMaster().Get(&raw, "SELECT payload FROM orlupluginDeliveries WHERE pluginid=$1", p.Id))
	assert.NotContains(t, raw, "s3cr3t")
	assert.NotContains(t, raw, "team-org")
	ev := orluTestSettingsEvents(t, th, p.Id)[0]
	assert.Equal(t, team.Id, ev.TeamId)
	assert.Equal(t, map[string]any{"keys": []any{"org", "token"}}, ev.Data)

	// Saving the same values and deleting a value that is not there change nothing, so no event.
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "s3cr3t", "org", "team-org", "color", nil)))
	assert.Never(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) != 1 }, 500*time.Millisecond, 20*time.Millisecond)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, "", orluSettingsPatch("color", "blue")))
	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 2 }, 5*time.Second, 20*time.Millisecond)
	ev = orluTestSettingsEvents(t, th, p.Id)[1]
	assert.Empty(t, ev.TeamId, "server default changes carry an empty team_id")
	assert.Equal(t, map[string]any{"keys": []any{"color"}}, ev.Data)
	// A late event from the no-change step would show up here.
	assert.Never(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) != 2 }, 500*time.Millisecond, 20*time.Millisecond)
}

// Not parallel: it counts queued settings_changed rows, which other delivery tests clear.
func TestOrluPluginSettingsRetypedSecretDeleted(t *testing.T) {
	th := setupOrluPluginHTTP(t)
	tp, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, "", orluSettingsPatch("token", "server-secret", "org", "server-org")))
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "team-secret")))
	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 2 }, 5*time.Second, 20*time.Millisecond)

	tp.set(func(tp *orluTestPlugin) {
		tp.manifest.Settings[3] = model.OrluPluginSettingDef{Key: "token", Type: "text", Label: "Token", Default: "plain-default"}
	})
	_, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
	require.Nil(t, appErr)

	for _, layer := range []string{"", team.Id} {
		view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, layer)
		require.Nil(t, appErr)
		assert.NotContains(t, view, "token")
		stored, err := th.App.Srv().Store().OrluPlugin().GetSettings(th.Context, p.Id, layer)
		require.NoError(t, err)
		assert.NotContains(t, stored, "token", "the secret row is deleted")
	}
	eff, appErr := th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, "plain-default", eff["token"])
	assert.Equal(t, "server-org", eff["org"], "other keys are untouched")

	// One settings_changed per affected layer, naming only the deleted key.
	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 4 }, 5*time.Second, 20*time.Millisecond)
	teams := []string{}
	for _, ev := range orluTestSettingsEvents(t, th, p.Id)[2:] {
		assert.Equal(t, map[string]any{"keys": []any{"token"}}, ev.Data)
		teams = append(teams, ev.TeamId)
	}
	assert.ElementsMatch(t, []string{"", team.Id}, teams)
}

// Not parallel: it counts queued settings_changed rows, which other delivery tests clear.
func TestOrluPluginSettingsRemovedSecretDeleted(t *testing.T) {
	th := setupOrluPluginHTTP(t)
	tp, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, "", orluSettingsPatch("token", "server-secret", "org", "server-org")))
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("token", "team-secret", "color", "red")))
	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 2 }, 5*time.Second, 20*time.Millisecond)

	refresh := func(f func(tp *orluTestPlugin)) {
		tp.set(f)
		_, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
		require.Nil(t, appErr)
	}
	refresh(func(tp *orluTestPlugin) { tp.manifest.Settings = tp.manifest.Settings[:2] }) // drops color and token

	for _, layer := range []string{"", team.Id} {
		stored, err := th.App.Srv().Store().OrluPlugin().GetSettings(th.Context, p.Id, layer)
		require.NoError(t, err)
		assert.NotContains(t, stored, "token", "a removed secret's row is deleted")
	}
	stored, err := th.App.Srv().Store().OrluPlugin().GetSettings(th.Context, p.Id, team.Id)
	require.NoError(t, err)
	assert.Equal(t, "red", stored["color"], "a removed non-secret key keeps its row")

	require.Eventually(t, func() bool { return len(orluTestSettingsEvents(t, th, p.Id)) == 4 }, 5*time.Second, 20*time.Millisecond)
	teams := []string{}
	for _, ev := range orluTestSettingsEvents(t, th, p.Id)[2:] {
		assert.Equal(t, map[string]any{"keys": []any{"token"}}, ev.Data)
		teams = append(teams, ev.TeamId)
	}
	assert.ElementsMatch(t, []string{"", team.Id}, teams)

	// Added back as plain text, the key must not show the old secret.
	refresh(func(tp *orluTestPlugin) {
		tp.manifest.Settings = append(tp.manifest.Settings, model.OrluPluginSettingDef{Key: "token", Type: "text", Label: "Token"})
	})
	for _, layer := range []string{"", team.Id} {
		view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, layer)
		require.Nil(t, appErr)
		assert.NotContains(t, view, "token")
	}
}

func TestOrluPluginSettingsInvalidStoredValueSkipped(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	tp, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, "", orluSettingsPatch("color", "red")))
	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("color", "blue")))

	refresh := func(def model.OrluPluginSettingDef) {
		tp.set(func(tp *orluTestPlugin) { tp.manifest.Settings[2] = def })
		_, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
		require.Nil(t, appErr)
	}

	// The team's blue is gone from the options, so the server's red applies.
	refresh(model.OrluPluginSettingDef{Key: "color", Type: "select", Label: "Color", Options: []model.OrluPluginSettingOption{{Value: "red"}, {Value: "green"}}})
	eff, appErr := th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, "red", eff["color"])

	// Neither stored value fits now, so the manifest default applies.
	refresh(model.OrluPluginSettingDef{Key: "color", Type: "select", Label: "Color", Default: "green", Options: []model.OrluPluginSettingOption{{Value: "green"}}})
	eff, appErr = th.App.GetEffectiveOrluPluginSettings(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, "green", eff["color"])
}

func TestOrluPluginSettingsRemovedKeyHidden(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	tp, p, team := installOrluSettingsTestPlugin(t, th)

	require.Nil(t, th.App.UpdateOrluPluginSettings(th.Context, p.Id, team.Id, orluSettingsPatch("org", "team-org", "color", "red")))

	tp.set(func(tp *orluTestPlugin) {
		tp.manifest.Settings = tp.manifest.Settings[:2] // drops color and token
	})
	_, _, appErr := th.App.RefreshOrluPlugin(th.Context, p.Id, false)
	require.Nil(t, appErr)

	view, appErr := th.App.GetOrluPluginSettingsView(th.Context, p.Id, team.Id)
	require.Nil(t, appErr)
	assert.Equal(t, map[string]any{"org": "team-org"}, view)
	requireOrluEffective(t, th, p.Id, team.Id, map[string]string{"org": "team-org", "notify": "false"})

	stored, err := th.App.Srv().Store().OrluPlugin().GetSettings(th.Context, p.Id, team.Id)
	require.NoError(t, err)
	assert.Equal(t, "red", stored["color"], "the row stays in the database")
}
