// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/i18n"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

const (
	orluPluginDeliveryBatch     = 20
	orluPluginDeliveryMaxBatch  = 5
	orluPluginDeliveryInterval  = 5 * time.Second
	orluPluginDeliveryRetention = 7 * 24 * time.Hour
	orluPluginUnresponsiveAfter = 24 * time.Hour
)

// orluPluginActive reports whether the plugin takes events and commands: connect_failed plugins have no secret yet and disabled ones are off.
func orluPluginActive(p *model.OrluPlugin) bool {
	return p.Status == model.OrluPluginStatusEnabled || p.Status == model.OrluPluginStatusUnresponsive
}

// emitOrluPluginEvent queues ev for its subscribers in the background, so the action that caused it is never slowed or failed.
func (a *App) emitOrluPluginEvent(rctx request.CTX, ev *model.OrluPluginEvent) {
	a.Srv().Go(func() {
		if err := a.enqueueOrluPluginEvent(rctx, ev, ""); err != nil {
			rctx.Logger().Warn("Failed to queue plugin event", mlog.String("event_type", ev.Type), mlog.Err(err))
		}
	})
}

// emitOrluPluginSettingsChanged tells one plugin that its server defaults (empty teamID) or a team's settings changed.
func (a *App) emitOrluPluginSettingsChanged(rctx request.CTX, pluginID, teamID string, keys []string) {
	ev := &model.OrluPluginEvent{Type: model.OrluPluginEventSettingsChanged, TeamId: teamID, Data: map[string]any{"keys": keys}}
	a.Srv().Go(func() {
		if err := a.enqueueOrluPluginEvent(rctx, ev, pluginID); err != nil {
			rctx.Logger().Warn("Failed to queue plugin event", mlog.String("plugin_id", pluginID), mlog.String("event_type", ev.Type), mlog.Err(err))
		}
	})
}

// enqueueOrluPluginEvent queues one delivery per subscribed plugin, or only for onlyPluginID when it is set.
func (a *App) enqueueOrluPluginEvent(rctx request.CTX, ev *model.OrluPluginEvent, onlyPluginID string) error {
	// shortcut: one plugin-table read per event, cache the plugin list if post volume makes it show up
	plugins, err := a.Srv().Store().OrluPlugin().GetAll(rctx)
	if err != nil {
		return err
	}

	var targets []*model.OrluPlugin
	for _, p := range plugins {
		if (onlyPluginID != "" && p.Id != onlyPluginID) || !orluPluginActive(p) {
			continue
		}
		// settings_changed goes out whether or not the manifest lists it.
		if ev.Type == model.OrluPluginEventSettingsChanged {
			targets = append(targets, p)
			continue
		}
		if !slices.Contains(p.Manifest.Events, ev.Type) {
			continue
		}
		if perm := model.OrluPluginEventPermission[ev.Type]; perm != "" && !slices.Contains(p.Manifest.Permissions, perm) {
			continue
		}
		if ev.Type == model.OrluPluginEventBotAddedToChannel {
			if p.BotUserId == ev.UserId {
				targets = append(targets, p)
			}
			continue
		}
		// The bot's own actions are skipped so a plugin never reacts to itself in a loop.
		if p.BotUserId == ev.UserId {
			continue
		}
		if _, err := a.Srv().Store().Channel().GetMember(rctx, ev.ChannelId, p.BotUserId); err != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
				return err
			}
			continue
		}
		targets = append(targets, p)
	}
	if len(targets) == 0 {
		return nil
	}

	if ev.Id == "" {
		ev.Id = model.NewId()
	}
	if ev.CreatedAt == 0 {
		ev.CreatedAt = model.GetMillis()
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	ds := make([]*model.OrluPluginDelivery, 0, len(targets))
	for _, p := range targets {
		ds = append(ds, &model.OrluPluginDelivery{PluginId: p.Id, Payload: string(payload), NextAttemptAt: ev.CreatedAt})
	}
	return a.Srv().Store().OrluPlugin().EnqueueDeliveries(rctx, ds)
}

// processOrluPluginDeliveries sends deliveries due at now, a few batches at most, and returns how many plugins accepted.
// The first batch runs at now; each later batch runs at now plus the time spent so far, so its lease and retry times
// start when it is claimed. The drain stops after orluPluginDeliveryMaxBatch batches or one worker interval, so a hung
// plugin delays the rest by one request timeout per tick and Shutdown waits at most that long. Once failing, a hung
// plugin holds one slot per batch (see ClaimDueDeliveries), so the other plugins' rows still go out every tick.
func (a *App) processOrluPluginDeliveries(rctx request.CTX, now int64) int {
	// The lease outlasts a request, so a delivery still in flight is never claimed and sent again.
	leaseMs := (time.Duration(*a.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout)*time.Second + 30*time.Second).Milliseconds()
	start := time.Now()
	var sent atomic.Int64
	for i := 0; i < orluPluginDeliveryMaxBatch && time.Since(start) < orluPluginDeliveryInterval; i++ {
		batchNow := now
		if i > 0 {
			batchNow = now + time.Since(start).Milliseconds()
		}
		ds, err := a.Srv().Store().OrluPlugin().ClaimDueDeliveries(rctx, batchNow, orluPluginDeliveryBatch, leaseMs)
		if err != nil {
			rctx.Logger().Warn("Failed to claim plugin event deliveries", mlog.Err(err))
			break
		}
		// In parallel, so a whole batch finishes within one request timeout and stays inside its lease.
		var wg sync.WaitGroup
		for _, d := range ds {
			wg.Go(func() {
				if a.deliverOrluPluginEvent(rctx, d, batchNow) {
					sent.Add(1)
				}
			})
		}
		wg.Wait()
		if len(ds) < orluPluginDeliveryBatch {
			break
		}
	}
	return int(sent.Load())
}

// deliverOrluPluginEvent sends one claimed delivery and records the outcome. It reports whether the plugin accepted it.
func (a *App) deliverOrluPluginEvent(rctx request.CTX, d *model.OrluPluginDelivery, now int64) bool {
	ps := a.Srv().Store().OrluPlugin()
	p, err := ps.Get(rctx, d.PluginId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			// Left pending: the lease expires and a later run tries again.
			rctx.Logger().Warn("Failed to load plugin for an event delivery", mlog.String("plugin_id", d.PluginId), mlog.Err(err))
			return false
		}
		// Queued after its plugin was deleted: nothing will ever take these rows.
		if err := ps.DeletePendingDeliveries(rctx, d.PluginId); err != nil {
			rctx.Logger().Warn("Failed to drop queued events of a deleted plugin", mlog.String("plugin_id", d.PluginId), mlog.Err(err))
		}
		return false
	}
	// Disabled (or lost its connection) after the event was queued: drop what is queued, as a disable does.
	if !orluPluginActive(p) {
		if err := ps.DeletePendingDeliveries(rctx, p.Id); err != nil {
			rctx.Logger().Warn("Failed to drop queued plugin events", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		return false
	}

	resp, err := a.doOrluPluginRequest(rctx, p, p.Manifest.RootURL+"/orlu/events", []byte(d.Payload), true)
	status := 0
	if err == nil {
		status = resp.StatusCode
		_ = resp.Body.Close()
	}

	if status >= 200 && status <= 299 {
		if err := ps.MarkDelivered(rctx, d.Id, now); err != nil {
			rctx.Logger().Warn("Failed to mark plugin event delivered", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		if err := ps.RecordDeliverySuccess(rctx, p.Id); err != nil {
			rctx.Logger().Warn("Failed to clear plugin failing state", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		return true
	}

	rctx.Logger().Debug("Plugin event delivery failed", mlog.String("plugin_id", p.Id), mlog.Int("status", status), mlog.Err(err))
	attempts := d.Attempts + 1
	// The first try plus one retry per schedule step.
	if attempts > len(model.OrluPluginRetrySchedule) {
		err = ps.MarkFailed(rctx, d.Id, now)
	} else {
		err = ps.ScheduleRetry(rctx, d.Id, attempts, now+model.OrluPluginRetrySchedule[attempts-1].Milliseconds())
	}
	if err != nil {
		rctx.Logger().Warn("Failed to record plugin event delivery failure", mlog.String("plugin_id", p.Id), mlog.Err(err))
	}

	became, err := ps.RecordDeliveryFailure(rctx, p.Id, now, now-orluPluginUnresponsiveAfter.Milliseconds())
	if err != nil {
		rctx.Logger().Warn("Failed to record plugin failing state", mlog.String("plugin_id", p.Id), mlog.Err(err))
	} else if became {
		rctx.Logger().Warn("Plugin marked unresponsive", mlog.String("plugin_id", p.Id), mlog.String("status", model.OrluPluginStatusUnresponsive))
		a.notifyAdminsOrluPluginUnresponsive(rctx, p)
	}
	return false
}

// notifyAdminsOrluPluginUnresponsive DMs every system admin from the system bot.
func (a *App) notifyAdminsOrluPluginUnresponsive(rctx request.CTX, p *model.OrluPlugin) {
	systemBot, appErr := a.GetSystemBot(rctx)
	if appErr != nil {
		rctx.Logger().Warn("Failed to get the system bot for an unresponsive plugin notice", mlog.String("plugin_id", p.Id), mlog.Err(appErr))
		return
	}
	admins, err := a.Srv().Store().User().GetSystemAdminProfiles()
	if err != nil {
		rctx.Logger().Warn("Failed to list system admins for an unresponsive plugin notice", mlog.String("plugin_id", p.Id), mlog.Err(err))
		return
	}
	for _, admin := range admins {
		if admin.DeleteAt > 0 || admin.IsBot {
			continue
		}
		channel, appErr := a.GetOrCreateDirectChannel(rctx, admin.Id, systemBot.UserId)
		if appErr != nil {
			rctx.Logger().Warn("Failed to open a DM for an unresponsive plugin notice", mlog.String("plugin_id", p.Id), mlog.String("user_id", admin.Id), mlog.Err(appErr))
			continue
		}
		T := i18n.GetUserTranslations(admin.Locale)
		post := &model.Post{
			ChannelId: channel.Id,
			UserId:    systemBot.UserId,
			Message:   T("app.orlu_plugin.unresponsive_notification", map[string]any{"Name": p.Manifest.Name, "Id": p.ManifestId}),
		}
		if _, _, appErr := a.CreatePost(rctx, post, channel, model.CreatePostFlags{SetOnline: true}); appErr != nil {
			rctx.Logger().Warn("Failed to send an unresponsive plugin notice", mlog.String("plugin_id", p.Id), mlog.String("user_id", admin.Id), mlog.Err(appErr))
		}
	}
}

// runOrluPluginDeliveryWorker must run synchronously during startup; Shutdown cancels the stored task.
func runOrluPluginDeliveryWorker(s *Server) {
	a := New(ServerConnector(s.Channels()))
	var lastCleanup int64
	s.orluPluginDeliveryTask = model.CreateRecurringTask("Orlu Plugin Delivery", func() {
		rctx := request.EmptyContext(s.Log())
		now := model.GetMillis()
		a.processOrluPluginDeliveries(rctx, now)
		if now-lastCleanup >= (24 * time.Hour).Milliseconds() {
			lastCleanup = now
			if _, err := s.Store().OrluPlugin().CleanupDeliveries(rctx, now-orluPluginDeliveryRetention.Milliseconds()); err != nil {
				rctx.Logger().Warn("Failed to clean up old plugin event deliveries", mlog.Err(err))
			}
			// Dialog records expire orluPluginDialogTTL after opening; drop the expired ones.
			if _, err := s.Store().OrluPlugin().DeleteExpiredDialogs(rctx, now); err != nil {
				rctx.Logger().Warn("Failed to clean up expired plugin dialogs", mlog.Err(err))
			}
		}
	}, orluPluginDeliveryInterval)
}

func (a *App) emitOrluPluginMembershipEvent(rctx request.CTX, eventType string, channel *model.Channel, userID string) {
	a.emitOrluPluginEvent(rctx, &model.OrluPluginEvent{
		Type:      eventType,
		TeamId:    channel.TeamId,
		ChannelId: channel.Id,
		UserId:    userID,
		Data:      map[string]any{"user_id": userID},
	})
}
