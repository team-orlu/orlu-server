// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

const maxOrluPluginManifestSize = 64 * 1024

func (a *App) orluPluginAllowHTTP() bool {
	return *a.Config().ServiceSettings.EnableDeveloper
}

// cancelOnCloseBody keeps the request deadline alive until the caller is done reading the body.
type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}

// doOrluPluginRequest POSTs body to url. The caller closes resp.Body.
// With sign=true it adds the plugin record id, timestamp and HMAC signature headers.
func (a *App) doOrluPluginRequest(rctx request.CTX, p *model.OrluPlugin, url string, body []byte, sign bool) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(a.Srv().Platform().GoContext(), time.Duration(*a.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout)*time.Second)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	if sign {
		ts := time.Now().Unix()
		req.Header.Set("X-Orlu-Plugin-Id", p.Id)
		req.Header.Set("X-Orlu-Request-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-Orlu-Signature", model.SignOrluPluginRequest(p.Secret, ts, body))
	}

	resp, err := a.Srv().outgoingWebhookClient.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelOnCloseBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// fetchOrluPluginManifest downloads and validates a plugin manifest. Every failure is a 400.
func (a *App) fetchOrluPluginManifest(rctx request.CTX, manifestURL string) (*model.OrluPluginManifest, *model.AppError) {
	fail := func(details string, err error) *model.AppError {
		return model.NewAppError("fetchOrluPluginManifest", "app.orlu_plugin.fetch_manifest.app_error", nil, details, http.StatusBadRequest).Wrap(err)
	}

	u, err := url.Parse(manifestURL)
	if err != nil || u.Host == "" || !(u.Scheme == "https" || (a.orluPluginAllowHTTP() && u.Scheme == "http")) {
		return nil, fail("manifest url must be an absolute https URL", err)
	}

	ctx, cancel := context.WithTimeout(a.Srv().Platform().GoContext(), time.Duration(*a.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, fail("invalid manifest url", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := a.Srv().outgoingWebhookClient.Do(req)
	if err != nil {
		return nil, fail("request failed", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fail("unexpected status "+resp.Status, nil)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxOrluPluginManifestSize+1))
	if err != nil {
		return nil, fail("reading response failed", err)
	}
	if len(data) > maxOrluPluginManifestSize {
		return nil, fail("manifest is larger than 64KB", nil)
	}

	var m model.OrluPluginManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fail("manifest is not valid JSON", err)
	}
	m.Normalize()
	if appErr := m.IsValid(a.orluPluginAllowHTTP()); appErr != nil {
		return nil, appErr
	}
	return &m, nil
}
