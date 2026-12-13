// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package model

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	OrluPluginStatusEnabled       = "enabled"
	OrluPluginStatusDisabled      = "disabled"
	OrluPluginStatusConnectFailed = "connect_failed"
	OrluPluginStatusUnresponsive  = "unresponsive"

	OrluPluginEventPostCreated       = "post_created"
	OrluPluginEventReactionAdded     = "reaction_added"
	OrluPluginEventUserJoinedChannel = "user_joined_channel"
	OrluPluginEventUserLeftChannel   = "user_left_channel"
	OrluPluginEventBotAddedToChannel = "bot_added_to_channel"
	OrluPluginEventSettingsChanged   = "settings_changed"

	OrluPluginPermPostMessages         = "post_messages"
	OrluPluginPermReadChannelEvents    = "read_channel_events"
	OrluPluginPermReadMembershipEvents = "read_membership_events"

	OrluPluginDeliveryStatusPending   = "pending"
	OrluPluginDeliveryStatusDelivered = "delivered"
	OrluPluginDeliveryStatusFailed    = "failed"

	OrluPluginDialogURLPrefix = "orlu-plugin-dialog://"
)

// OrluPluginEventPermission maps each event to the permission needed to subscribe to it.
// An empty string means no permission is needed.
var OrluPluginEventPermission = map[string]string{
	OrluPluginEventPostCreated:       OrluPluginPermReadChannelEvents,
	OrluPluginEventReactionAdded:     OrluPluginPermReadChannelEvents,
	OrluPluginEventUserJoinedChannel: OrluPluginPermReadMembershipEvents,
	OrluPluginEventUserLeftChannel:   OrluPluginPermReadMembershipEvents,
	OrluPluginEventBotAddedToChannel: "",
	OrluPluginEventSettingsChanged:   "",
}

var OrluPluginRetrySchedule = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

var (
	orluPluginIdRegex      = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9-]+)+$`)
	orluPluginTriggerRegex = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
)

var orluPluginPermissions = []string{OrluPluginPermPostMessages, OrluPluginPermReadChannelEvents, OrluPluginPermReadMembershipEvents}

var orluPluginSettingTypes = []string{"text", "bool", "select", "secret"}

type OrluPluginCommand struct {
	Trigger      string `json:"trigger"`
	Description  string `json:"description"`
	Hint         string `json:"hint"`
	Autocomplete bool   `json:"autocomplete"`
}

type OrluPluginSettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type OrluPluginSettingDef struct {
	Key      string                    `json:"key"`
	Type     string                    `json:"type"`
	Label    string                    `json:"label"`
	HelpText string                    `json:"help_text,omitempty"`
	Default  any                       `json:"default,omitempty"`
	Options  []OrluPluginSettingOption `json:"options,omitempty"`
}

type OrluPluginManifest struct {
	Id            string                 `json:"id"`
	Name          string                 `json:"name"`
	Version       string                 `json:"version"`
	Description   string                 `json:"description"`
	IconURL       string                 `json:"icon_url,omitempty"`
	HomepageURL   string                 `json:"homepage_url,omitempty"`
	RootURL       string                 `json:"root_url"`
	Permissions   []string               `json:"permissions"`
	SlashCommands []OrluPluginCommand    `json:"slash_commands"`
	Events        []string               `json:"events"`
	Settings      []OrluPluginSettingDef `json:"settings,omitempty"`
}

// Normalize turns lists a plugin left out of its manifest into empty lists, so they serialize as [] and not null.
func (m *OrluPluginManifest) Normalize() {
	if m.Permissions == nil {
		m.Permissions = []string{}
	}
	if m.Events == nil {
		m.Events = []string{}
	}
	if m.SlashCommands == nil {
		m.SlashCommands = []OrluPluginCommand{}
	}
	if m.Settings == nil {
		m.Settings = []OrluPluginSettingDef{}
	}
}

func (m *OrluPluginManifest) IsValid(allowHTTP bool) *AppError {
	if !orluPluginIdRegex.MatchString(m.Id) {
		return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.id.app_error", nil, "id="+m.Id, http.StatusBadRequest)
	}
	if m.Name == "" {
		return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.name.app_error", nil, "", http.StatusBadRequest)
	}
	if m.Version == "" {
		return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.version.app_error", nil, "", http.StatusBadRequest)
	}

	u, err := url.Parse(m.RootURL)
	if err != nil || u.Host == "" || !(u.Scheme == "https" || (allowHTTP && u.Scheme == "http")) {
		return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.root_url.app_error", nil, "root_url="+m.RootURL, http.StatusBadRequest)
	}
	// Later code builds URLs as root_url + "/orlu/...", so the root must stay plain.
	if u.User != nil || strings.ContainsAny(m.RootURL, "?#") || strings.HasSuffix(m.RootURL, "/") {
		return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.root_url_format.app_error", nil, "root_url="+m.RootURL, http.StatusBadRequest)
	}

	// Shown as links in the console, so only plain web URLs are allowed.
	for _, link := range []string{m.IconURL, m.HomepageURL} {
		if link == "" {
			continue
		}
		if lu, err := url.Parse(link); err != nil || lu.Host == "" || (lu.Scheme != "https" && lu.Scheme != "http") {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.link_url.app_error", nil, "url="+link, http.StatusBadRequest)
		}
	}

	for _, p := range m.Permissions {
		if !slices.Contains(orluPluginPermissions, p) {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.permissions.app_error", nil, "permission="+p, http.StatusBadRequest)
		}
	}

	for _, e := range m.Events {
		perm, ok := OrluPluginEventPermission[e]
		if !ok {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.events.app_error", nil, "event="+e, http.StatusBadRequest)
		}
		if perm != "" && !slices.Contains(m.Permissions, perm) {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.events.app_error", nil, fmt.Sprintf("event=%s requires permission=%s", e, perm), http.StatusBadRequest)
		}
	}

	triggers := map[string]bool{}
	for _, c := range m.SlashCommands {
		if !orluPluginTriggerRegex.MatchString(c.Trigger) || triggers[c.Trigger] {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.trigger.app_error", nil, "trigger="+c.Trigger, http.StatusBadRequest)
		}
		triggers[c.Trigger] = true
	}

	keys := map[string]bool{}
	for _, s := range m.Settings {
		if s.Key == "" || keys[s.Key] || !slices.Contains(orluPluginSettingTypes, s.Type) || !s.validOptionsAndDefault() {
			return NewAppError("OrluPluginManifest.IsValid", "model.orlu_plugin.is_valid.settings.app_error", nil, "key="+s.Key, http.StatusBadRequest)
		}
		keys[s.Key] = true
	}

	return nil
}

// validOptionsAndDefault checks that a select has distinct options and that the default fits the type.
func (d *OrluPluginSettingDef) validOptionsAndDefault() bool {
	if d.Type == "select" {
		if len(d.Options) == 0 {
			return false
		}
		seen := map[string]bool{}
		for _, o := range d.Options {
			if seen[o.Value] {
				return false
			}
			seen[o.Value] = true
		}
	}
	if d.Default == nil {
		return true
	}
	v, ok := d.DefaultValue()
	_, isBool := d.Default.(bool)
	return ok && d.Type != "secret" && (!isBool || d.Type == "bool") && d.ValidateValue(v) == nil
}

// DefaultValue returns the manifest default in stored form ("true"/"false" for a JSON bool); ok is false when there is none.
func (d *OrluPluginSettingDef) DefaultValue() (string, bool) {
	switch v := d.Default.(type) {
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// ValidateValue checks a stored string value against the setting's type.
func (d *OrluPluginSettingDef) ValidateValue(v string) error {
	switch d.Type {
	case "bool":
		if v != "true" && v != "false" {
			return fmt.Errorf("setting %q must be \"true\" or \"false\"", d.Key)
		}
	case "select":
		if !slices.ContainsFunc(d.Options, func(o OrluPluginSettingOption) bool { return o.Value == v }) {
			return fmt.Errorf("setting %q: %q is not one of the options", d.Key, v)
		}
	}
	return nil
}

// ExpandsAccess reports whether newer asks for a permission or event that m does not have.
func (m *OrluPluginManifest) ExpandsAccess(newer *OrluPluginManifest) bool {
	for _, p := range newer.Permissions {
		if !slices.Contains(m.Permissions, p) {
			return true
		}
	}
	for _, e := range newer.Events {
		if !slices.Contains(m.Events, e) {
			return true
		}
	}
	return false
}

type OrluPlugin struct {
	Id           string             `json:"id"`
	ManifestId   string             `json:"manifest_id"`
	ManifestURL  string             `json:"manifest_url"`
	Manifest     OrluPluginManifest `json:"manifest"`
	Status       string             `json:"status"`
	Secret       string             `json:"-"`
	BotUserId    string             `json:"bot_user_id"`
	CreatorId    string             `json:"creator_id"`
	CreateAt     int64              `json:"create_at"`
	UpdateAt     int64              `json:"update_at"`
	FailingSince int64              `json:"failing_since"`
}

func (p *OrluPlugin) Sanitize() {
	p.Secret = ""
}

type OrluPluginEvent struct {
	Id        string         `json:"id"`
	Type      string         `json:"type"`
	CreatedAt int64          `json:"created_at"`
	TeamId    string         `json:"team_id,omitempty"`
	ChannelId string         `json:"channel_id,omitempty"`
	UserId    string         `json:"user_id,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
}

type OrluPluginDelivery struct {
	Id            string `json:"id"`
	PluginId      string `json:"plugin_id"`
	Payload       string `json:"payload"`
	Attempts      int    `json:"attempts"`
	NextAttemptAt int64  `json:"next_attempt_at"`
	Status        string `json:"status"`
	CreateAt      int64  `json:"create_at"`
	UpdateAt      int64  `json:"update_at"`
}

type OrluPluginDialog struct {
	Id       string `json:"id"`
	PluginId string `json:"plugin_id"`
	URL      string `json:"url"`
	ExpireAt int64  `json:"expire_at"`
}

type OrluPluginInstallPayload struct {
	PluginId       string `json:"plugin_id"`
	BotUserId      string `json:"bot_user_id"`
	BotAccessToken string `json:"bot_access_token"`
	Secret         string `json:"secret"`
	ServerURL      string `json:"server_url"`
}

// SignOrluPluginRequest returns "v1=" + hex(HMAC-SHA256(secret, "v1:{timestamp}:{body}")).
func SignOrluPluginRequest(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v1:" + strconv.FormatInt(timestamp, 10) + ":"))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}
