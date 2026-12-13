// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

func setupOrluPluginHTTP(t *testing.T) *TestHelper {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1"
		*cfg.ServiceSettings.EnableDeveloper = true
	})
	return th
}

func TestDoOrluPluginRequestSigns(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)

	var got *http.Request
	var gotBody []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	p := &model.OrluPlugin{Id: model.NewId(), ManifestId: "com.example.test", Secret: "s3cret"}
	body := []byte(`{"hello":"world"}`)

	t.Run("signed", func(t *testing.T) {
		resp, err := th.App.doOrluPluginRequest(th.Context, p, ts.URL+"/orlu/events", body, true)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())

		assert.Equal(t, body, gotBody)
		assert.Equal(t, http.MethodPost, got.Method)
		assert.Equal(t, p.Id, got.Header.Get("X-Orlu-Plugin-Id"), "spec 5.4: the plugin record id, not the manifest id")
		timestamp, err := strconv.ParseInt(got.Header.Get("X-Orlu-Request-Timestamp"), 10, 64)
		require.NoError(t, err)
		assert.InDelta(t, time.Now().Unix(), timestamp, 5)
		assert.Equal(t, model.SignOrluPluginRequest("s3cret", timestamp, body), got.Header.Get("X-Orlu-Signature"))
	})

	t.Run("unsigned", func(t *testing.T) {
		resp, err := th.App.doOrluPluginRequest(th.Context, p, ts.URL+"/orlu/install", body, false)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())

		assert.Empty(t, got.Header.Get("X-Orlu-Plugin-Id"))
		assert.Empty(t, got.Header.Get("X-Orlu-Request-Timestamp"))
		assert.Empty(t, got.Header.Get("X-Orlu-Signature"))
	})
}

func TestDoOrluPluginRequestTimeout(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = 1
	})

	done := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-done:
		}
	}))
	defer ts.Close()
	defer close(done)

	start := time.Now()
	resp, err := th.App.doOrluPluginRequest(th.Context, &model.OrluPlugin{ManifestId: "com.example.test", Secret: "s"}, ts.URL, []byte("{}"), true)
	if resp != nil {
		resp.Body.Close()
	}
	require.Error(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestFetchOrluPluginManifestRejects(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupOrluPluginHTTP(t)

	validManifest := &model.OrluPluginManifest{
		Id:          "com.example.test",
		Name:        "Test",
		Version:     "1.0.0",
		RootURL:     "https://plugin.example.com",
		Permissions: []string{},
		Events:      []string{},
	}
	validJSON, err := json.Marshal(validManifest)
	require.NoError(t, err)

	invalidManifest := *validManifest
	invalidManifest.Id = "nodots"
	invalidJSON, err := json.Marshal(&invalidManifest)
	require.NoError(t, err)

	var response string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, response)
	}))
	defer ts.Close()

	t.Run("valid manifest", func(t *testing.T) {
		response = string(validJSON)
		m, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.Nil(t, appErr)
		assert.Equal(t, "com.example.test", m.Id)
	})

	t.Run("lists the manifest leaves out come back as empty lists", func(t *testing.T) {
		response = `{"id":"com.example.test","name":"Test","version":"1.0.0","root_url":"https://plugin.example.com"}`
		m, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.Nil(t, appErr)
		out, err := json.Marshal(m)
		require.NoError(t, err)
		assert.Contains(t, string(out), `"permissions":[]`)
		assert.Contains(t, string(out), `"events":[]`)
		assert.Contains(t, string(out), `"slash_commands":[]`)
		assert.NotContains(t, string(out), "null")
	})

	t.Run("internal address not allowed", func(t *testing.T) {
		// A fresh server: the client would reuse a pooled connection to ts and skip the dial check.
		fresh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, string(validJSON))
		}))
		defer fresh.Close()
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.AllowedUntrustedInternalConnections = "" })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1" })
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, fresh.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("response over 64KB", func(t *testing.T) {
		// Otherwise valid JSON, padded past the limit: only the size check can reject it.
		padded := *validManifest
		padded.Description = strings.Repeat("a", 64*1024)
		paddedJSON, err := json.Marshal(&padded)
		require.NoError(t, err)
		response = string(paddedJSON)
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "larger than 64KB")
	})

	t.Run("not json", func(t *testing.T) {
		response = "<html>nope</html>"
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("invalid manifest", func(t *testing.T) {
		response = string(invalidJSON)
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("http url without developer mode", func(t *testing.T) {
		response = string(validJSON)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = true })
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, ts.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("non-200 status", func(t *testing.T) {
		bad := httptest.NewServer(http.NotFoundHandler())
		defer bad.Close()
		_, appErr := th.App.fetchOrluPluginManifest(th.Context, bad.URL)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})
}
