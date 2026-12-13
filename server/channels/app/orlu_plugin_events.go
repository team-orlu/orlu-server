// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/i18n"
	"github.com/team-orlu/orlu-server/server/public/shared/mlog"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

const (
	orluPluginDeliveryBatch    = 20
	orluPluginDeliveryMaxBatch = 5
	// orluPluginDeliveryWorkers caps the deliveries in flight on one server. It equals the most one tick could start
	// before (Batch x MaxBatch), so fast plugins keep that throughput; the requests mostly wait on the network and hold
	// a database connection only for their short store calls.
	orluPluginDeliveryWorkers   = orluPluginDeliveryBatch * orluPluginDeliveryMaxBatch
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

// orluPluginDeliveryPool counts this server's in-flight deliveries, in all and per plugin.
type orluPluginDeliveryPool struct {
	mu       sync.Mutex
	total    int
	byPlugin map[string]int
}

// reserve takes up to n free slots and returns how many it took.
func (p *orluPluginDeliveryPool) reserve(n int) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n = min(n, orluPluginDeliveryWorkers-p.total)
	p.total += n
	return n
}

func (p *orluPluginDeliveryPool) release(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total -= n
}

func (p *orluPluginDeliveryPool) busy() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.total
}

// startRequest records a request to the plugin, or refuses when the plugin is failing and already has one open here.
func (p *orluPluginDeliveryPool) startRequest(pluginID string, failing bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if failing && p.byPlugin[pluginID] > 0 {
		return false
	}
	if p.byPlugin == nil {
		p.byPlugin = map[string]int{}
	}
	p.byPlugin[pluginID]++
	return true
}

func (p *orluPluginDeliveryPool) endRequest(pluginID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byPlugin[pluginID]--; p.byPlugin[pluginID] <= 0 {
		delete(p.byPlugin, pluginID)
	}
}

// processOrluPluginDeliveries claims due deliveries for the free slots of this server's pool, starts each one in its
// own goroutine and returns how many it started, without waiting for any of them. A plugin that never answers holds
// only the slots of its own open requests, so the other plugins' events keep going out every tick.
// The first claim runs at now and each later one at now plus the time spent so far; each delivery records its outcome
// at now plus the time elapsed since the pass began, which is the wall time in production.
// The goroutines run under Srv().Go, so Shutdown cancels their requests and waits for them before closing the store.
func (a *App) processOrluPluginDeliveries(rctx request.CTX, now int64) int {
	// The lease outlasts a request, so a delivery still in flight is never claimed and sent again, here or on another node.
	leaseMs := (time.Duration(*a.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout)*time.Second + 30*time.Second).Milliseconds()
	pool := &a.Srv().orluPluginDeliveries
	start := time.Now()
	clock := func() int64 { return now + time.Since(start).Milliseconds() }
	started := 0
	for i := range orluPluginDeliveryMaxBatch {
		free := pool.reserve(orluPluginDeliveryBatch)
		if free == 0 {
			break
		}
		claimAt := now
		if i > 0 {
			claimAt = clock()
		}
		ds, err := a.Srv().Store().OrluPlugin().ClaimDueDeliveries(rctx, claimAt, free, leaseMs)
		pool.release(free - len(ds))
		if err != nil {
			rctx.Logger().Warn("Failed to claim plugin event deliveries", mlog.Err(err))
			break
		}
		for _, d := range ds {
			a.Srv().Go(func() {
				defer pool.release(1)
				a.deliverOrluPluginEvent(rctx, d, clock)
			})
		}
		started += len(ds)
		if len(ds) < free {
			break
		}
	}
	return started
}

// deliverOrluPluginEvent sends one claimed delivery and records the outcome at clock().
func (a *App) deliverOrluPluginEvent(rctx request.CTX, d *model.OrluPluginDelivery, clock func() int64) {
	ps := a.Srv().Store().OrluPlugin()
	p, err := ps.Get(rctx, d.PluginId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			// Left pending: the lease expires and a later run tries again.
			rctx.Logger().Warn("Failed to load plugin for an event delivery", mlog.String("plugin_id", d.PluginId), mlog.Err(err))
			return
		}
		// Queued after its plugin was deleted: nothing will ever take these rows.
		if err := ps.DeletePendingDeliveries(rctx, d.PluginId); err != nil {
			rctx.Logger().Warn("Failed to drop queued events of a deleted plugin", mlog.String("plugin_id", d.PluginId), mlog.Err(err))
		}
		return
	}
	// Disabled (or lost its connection) after the event was queued: drop what is queued, as a disable does.
	if !orluPluginActive(p) {
		if err := ps.DeletePendingDeliveries(rctx, p.Id); err != nil {
			rctx.Logger().Warn("Failed to drop queued plugin events", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		return
	}
	// A failing plugin gets one request at a time per server, so a hung one cannot fill the pool claim by claim.
	// The row goes back to the queue as it was, without using up an attempt.
	pool := &a.Srv().orluPluginDeliveries
	if !pool.startRequest(p.Id, p.FailingSince > 0) {
		if err := ps.ScheduleRetry(rctx, d.Id, d.Attempts, clock()); err != nil {
			rctx.Logger().Warn("Failed to requeue a plugin event delivery", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		return
	}
	defer pool.endRequest(p.Id)

	resp, err := a.doOrluPluginRequest(rctx, p, p.Manifest.RootURL+"/orlu/events", []byte(d.Payload), true)
	status := 0
	if err == nil {
		status = resp.StatusCode
		_ = resp.Body.Close()
	} else if a.Srv().Platform().GoContext().Err() != nil {
		// Cancelled by Shutdown, not the plugin's fault: the lease expires and a later run sends it again.
		return
	}
	now := clock()

	if status >= 200 && status <= 299 {
		if err := ps.MarkDelivered(rctx, d.Id, now); err != nil {
			rctx.Logger().Warn("Failed to mark plugin event delivered", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		if err := ps.RecordDeliverySuccess(rctx, p.Id); err != nil {
			rctx.Logger().Warn("Failed to clear plugin failing state", mlog.String("plugin_id", p.Id), mlog.Err(err))
		}
		return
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
			a.cleanupOrluPluginDeliveries(rctx, now)
		}
	}, orluPluginDeliveryInterval)
}

// cleanupOrluPluginDeliveries is the worker's daily cleanup.
func (a *App) cleanupOrluPluginDeliveries(rctx request.CTX, now int64) {
	ps := a.Srv().Store().OrluPlugin()
	// A plugin failing for longer than the unresponsive threshold gives up its events older than that, so a dead
	// plugin's queue holds at most about two days of events (the threshold plus one day until this runs again).
	if _, err := ps.FailStaleDeliveries(rctx, now-orluPluginUnresponsiveAfter.Milliseconds()); err != nil {
		rctx.Logger().Warn("Failed to give up stale plugin event deliveries", mlog.Err(err))
	}
	if _, err := ps.CleanupDeliveries(rctx, now-orluPluginDeliveryRetention.Milliseconds()); err != nil {
		rctx.Logger().Warn("Failed to clean up old plugin event deliveries", mlog.Err(err))
	}
	// Dialog records expire orluPluginDialogTTL after opening; drop the expired ones.
	if _, err := ps.DeleteExpiredDialogs(rctx, now); err != nil {
		rctx.Logger().Warn("Failed to clean up expired plugin dialogs", mlog.Err(err))
	}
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
