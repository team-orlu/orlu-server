// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package model

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validOrluPluginManifest() *OrluPluginManifest {
	return &OrluPluginManifest{
		Id:          "com.example.github",
		Name:        "GitHub",
		Version:     "1.0.0",
		Description: "저장소 활동을 채널로 알려줍니다",
		RootURL:     "https://github-plugin.example.com",
		Permissions: []string{OrluPluginPermPostMessages, OrluPluginPermReadChannelEvents},
		SlashCommands: []OrluPluginCommand{
			{Trigger: "github", Description: "GitHub 연동", Hint: "subscribe owner/repo", Autocomplete: true},
		},
		Events: []string{OrluPluginEventPostCreated, OrluPluginEventBotAddedToChannel},
		Settings: []OrluPluginSettingDef{
			{Key: "default_org", Type: "text", Label: "기본 GitHub 조직"},
			{Key: "notify_pushes", Type: "bool", Label: "푸시 알림", Default: false},
			{Key: "github_token", Type: "secret", Label: "GitHub 토큰"},
		},
	}
}

func TestOrluPluginManifestIsValid(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(m *OrluPluginManifest)
		allowHTTP bool
		wantErr   bool
	}{
		{"valid", func(m *OrluPluginManifest) {}, false, false},
		{"id not reverse domain", func(m *OrluPluginManifest) { m.Id = "github" }, false, true},
		{"empty name", func(m *OrluPluginManifest) { m.Name = "" }, false, true},
		{"empty version", func(m *OrluPluginManifest) { m.Version = "" }, false, true},
		{"http root url rejected", func(m *OrluPluginManifest) { m.RootURL = "http://localhost:8080" }, false, true},
		{"http root url allowed", func(m *OrluPluginManifest) { m.RootURL = "http://localhost:8080" }, true, false},
		{"relative root url", func(m *OrluPluginManifest) { m.RootURL = "/orlu" }, true, true},
		{"root url with query", func(m *OrluPluginManifest) { m.RootURL = "https://example.com?a=b" }, false, true},
		{"root url with fragment", func(m *OrluPluginManifest) { m.RootURL = "https://example.com#x" }, false, true},
		{"root url with userinfo", func(m *OrluPluginManifest) { m.RootURL = "https://user:pw@example.com" }, false, true},
		{"root url with trailing slash", func(m *OrluPluginManifest) { m.RootURL = "https://example.com/" }, false, true},
		{"root url with path is fine", func(m *OrluPluginManifest) { m.RootURL = "https://example.com/plugin" }, false, false},
		{"ftp root url", func(m *OrluPluginManifest) { m.RootURL = "ftp://example.com" }, true, true},
		{"empty trigger", func(m *OrluPluginManifest) { m.SlashCommands[0].Trigger = "" }, false, true},
		{"trigger with space", func(m *OrluPluginManifest) { m.SlashCommands[0].Trigger = "git hub" }, false, true},
		{"trigger with slash", func(m *OrluPluginManifest) { m.SlashCommands[0].Trigger = "/github" }, false, true},
		{"duplicate trigger", func(m *OrluPluginManifest) {
			m.SlashCommands = append(m.SlashCommands, OrluPluginCommand{Trigger: "github"})
		}, false, true},
		{"event without permission", func(m *OrluPluginManifest) { m.Permissions = []string{OrluPluginPermPostMessages} }, false, true},
		{"unknown event", func(m *OrluPluginManifest) { m.Events = []string{"nope"} }, false, true},
		{"unknown permission", func(m *OrluPluginManifest) { m.Permissions = append(m.Permissions, "nope") }, false, true},
		{"unknown setting type", func(m *OrluPluginManifest) { m.Settings[0].Type = "number" }, false, true},
		{"duplicate setting key", func(m *OrluPluginManifest) { m.Settings[1].Key = "default_org" }, false, true},
		{"empty setting key", func(m *OrluPluginManifest) { m.Settings[0].Key = "" }, false, true},
		{"select without options", func(m *OrluPluginManifest) { m.Settings[0].Type = "select" }, false, true},
		{"no settings is fine", func(m *OrluPluginManifest) { m.Settings = nil }, false, false},
		{"icon url https", func(m *OrluPluginManifest) { m.IconURL = "https://example.com/icon.png" }, false, false},
		{"icon url http", func(m *OrluPluginManifest) { m.IconURL = "http://example.com/icon.png" }, false, false},
		{"icon url javascript", func(m *OrluPluginManifest) { m.IconURL = "javascript:alert(1)" }, false, true},
		{"icon url relative", func(m *OrluPluginManifest) { m.IconURL = "/icon.png" }, false, true},
		{"homepage url https", func(m *OrluPluginManifest) { m.HomepageURL = "https://example.com" }, false, false},
		{"homepage url data", func(m *OrluPluginManifest) { m.HomepageURL = "data:text/html,<b>x</b>" }, false, true},
		{"homepage url no host", func(m *OrluPluginManifest) { m.HomepageURL = "https://" }, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := validOrluPluginManifest()
			tc.mutate(m)
			err := m.IsValid(tc.allowHTTP)
			if tc.wantErr {
				require.NotNil(t, err)
				assert.Equal(t, 400, err.StatusCode)
			} else {
				require.Nil(t, err)
			}
		})
	}
}

func TestOrluPluginManifestIsValidSettings(t *testing.T) {
	sel := func(opts ...string) OrluPluginSettingDef {
		d := OrluPluginSettingDef{Key: "color", Type: "select", Label: "Color"}
		for _, o := range opts {
			d.Options = append(d.Options, OrluPluginSettingOption{Value: o, Label: o})
		}
		return d
	}
	withDefault := func(d OrluPluginSettingDef, v any) OrluPluginSettingDef { d.Default = v; return d }
	tests := []struct {
		name    string
		setting OrluPluginSettingDef
		valid   bool
	}{
		{"bool default bool", OrluPluginSettingDef{Key: "b", Type: "bool", Default: true}, true},
		{"bool default string", OrluPluginSettingDef{Key: "b", Type: "bool", Default: "false"}, true},
		{"bool default yes", OrluPluginSettingDef{Key: "b", Type: "bool", Default: "yes"}, false},
		{"bool default number", OrluPluginSettingDef{Key: "b", Type: "bool", Default: float64(1)}, false},
		{"text default string", OrluPluginSettingDef{Key: "t", Type: "text", Default: "acme"}, true},
		{"text default bool", OrluPluginSettingDef{Key: "t", Type: "text", Default: true}, false},
		{"select default option", withDefault(sel("red", "blue"), "blue"), true},
		{"select default not option", withDefault(sel("red", "blue"), "green"), false},
		{"select duplicate options", sel("red", "red"), false},
		{"secret default", OrluPluginSettingDef{Key: "s", Type: "secret", Default: "x"}, false},
		{"secret no default", OrluPluginSettingDef{Key: "s", Type: "secret"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := validOrluPluginManifest()
			m.Settings = []OrluPluginSettingDef{tc.setting}
			err := m.IsValid(false)
			if tc.valid {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			assert.Equal(t, "model.orlu_plugin.is_valid.settings.app_error", err.Id)
		})
	}
}

func TestOrluPluginSettingDefDefaultValue(t *testing.T) {
	for _, tc := range []struct {
		def  any
		want string
		ok   bool
	}{{nil, "", false}, {false, "false", true}, {"acme", "acme", true}} {
		v, ok := (&OrluPluginSettingDef{Default: tc.def}).DefaultValue()
		assert.Equal(t, tc.want, v)
		assert.Equal(t, tc.ok, ok)
	}

	// A default read back from JSON keeps working.
	var d OrluPluginSettingDef
	require.NoError(t, json.Unmarshal([]byte(`{"key":"b","type":"bool","default":false}`), &d))
	v, ok := d.DefaultValue()
	assert.True(t, ok)
	assert.Equal(t, "false", v)
}

func TestOrluPluginSettingDefValidateValue(t *testing.T) {
	boolDef := &OrluPluginSettingDef{Key: "b", Type: "bool"}
	assert.NoError(t, boolDef.ValidateValue("true"))
	assert.NoError(t, boolDef.ValidateValue("false"))
	assert.Error(t, boolDef.ValidateValue("yes"))

	selDef := &OrluPluginSettingDef{Key: "s", Type: "select", Options: []OrluPluginSettingOption{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}}
	assert.NoError(t, selDef.ValidateValue("a"))
	assert.Error(t, selDef.ValidateValue("c"))

	assert.NoError(t, (&OrluPluginSettingDef{Key: "t", Type: "text"}).ValidateValue("아무 값"))
	assert.NoError(t, (&OrluPluginSettingDef{Key: "k", Type: "secret"}).ValidateValue("x"))
}

func TestOrluPluginManifestExpandsAccess(t *testing.T) {
	old := validOrluPluginManifest()

	t.Run("permission added", func(t *testing.T) {
		n := validOrluPluginManifest()
		n.Permissions = append(n.Permissions, OrluPluginPermReadMembershipEvents)
		assert.True(t, old.ExpandsAccess(n))
	})
	t.Run("event added", func(t *testing.T) {
		n := validOrluPluginManifest()
		n.Events = append(n.Events, OrluPluginEventReactionAdded)
		assert.True(t, old.ExpandsAccess(n))
	})
	t.Run("only commands changed", func(t *testing.T) {
		n := validOrluPluginManifest()
		n.SlashCommands = []OrluPluginCommand{{Trigger: "gh"}}
		assert.False(t, old.ExpandsAccess(n))
	})
	t.Run("access reduced", func(t *testing.T) {
		n := validOrluPluginManifest()
		n.Events = n.Events[:1]
		assert.False(t, old.ExpandsAccess(n))
	})
}

func TestOrluPluginSanitize(t *testing.T) {
	p := &OrluPlugin{Id: NewId(), Secret: "s3cret"}
	p.Sanitize()
	assert.Empty(t, p.Secret)
}

func TestOrluPluginSecretNotInJSON(t *testing.T) {
	data, err := json.Marshal(&OrluPlugin{Id: NewId(), Secret: "s3cret"})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "s3cret")
}

func TestSignOrluPluginRequest(t *testing.T) {
	const ts = int64(1765600000)
	sig := SignOrluPluginRequest("secret", ts, []byte("{}"))

	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte("v1:1765600000:{}"))
	assert.Equal(t, "v1="+hex.EncodeToString(mac.Sum(nil)), sig)

	assert.Equal(t, sig, SignOrluPluginRequest("secret", ts, []byte("{}")))
	assert.NotEqual(t, sig, SignOrluPluginRequest("secret", ts, []byte("{ }")))
	assert.NotEqual(t, sig, SignOrluPluginRequest("other", ts, []byte("{}")))
	assert.NotEqual(t, sig, SignOrluPluginRequest("secret", ts+1, []byte("{}")))
}

func TestOrluPluginManifestNormalize(t *testing.T) {
	m := &OrluPluginManifest{Id: "com.example.test"}
	m.Normalize()
	out, err := json.Marshal(m)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"permissions":[]`)
	assert.Contains(t, string(out), `"events":[]`)
	assert.Contains(t, string(out), `"slash_commands":[]`)
	assert.NotContains(t, string(out), "null")
}
