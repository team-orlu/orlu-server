// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/public/model"
)

// The delivery tests are not parallel: processOrluPluginDeliveries claims every due row in the shared database.

// installOrluEventTestPlugin installs tp into team with the given permissions and events.
func installOrluEventTestPlugin(t *testing.T, th *TestHelper, tp *orluTestPlugin, teamID string, perms, events []string) *model.OrluPlugin {
	t.Helper()
	tp.set(func(tp *orluTestPlugin) {
		tp.manifest.Permissions = perms
		tp.manifest.Events = events
	})
	p, appErr := th.App.InstallOrluPlugin(th.Context, tp.manifestURL(), []string{teamID}, model.NewId())
	require.Nil(t, appErr)
	require.Equal(t, model.OrluPluginStatusEnabled, p.Status)
	return p
}

type orluTestDeliveryRow struct {
	Attempts      int
	NextAttemptAt int64
	Status        string
}

func orluTestDeliveries(t *testing.T, th *TestHelper, pluginID, eventID string) []orluTestDeliveryRow {
	t.Helper()
	var rows []orluTestDeliveryRow
	require.NoError(t, th.SQLStore.GetMaster().Select(&rows,
		"SELECT attempts AS Attempts, nextattemptat AS NextAttemptAt, status AS Status FROM orlupluginDeliveries WHERE pluginid=$1 AND payload->>'id'=$2", pluginID, eventID))
	return rows
}

func (tp *orluTestPlugin) eventRequests(eventID string) []orluTestEventRequest {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	var out []orluTestEventRequest
	for _, e := range tp.events {
		var ev model.OrluPluginEvent
		if json.Unmarshal(e.body, &ev) == nil && ev.Id == eventID {
			out = append(out, e)
		}
	}
	return out
}

func orluTestPostEvent(channel *model.Channel, userID string) *model.OrluPluginEvent {
	return &model.OrluPluginEvent{
		Id:        model.NewId(),
		Type:      model.OrluPluginEventPostCreated,
		TeamId:    channel.TeamId,
		ChannelId: channel.Id,
		UserId:    userID,
		Data:      map[string]any{"post": &model.Post{Id: model.NewId(), ChannelId: channel.Id, UserId: userID, Message: "hello"}},
	}
}

// clearOrluPluginQueue drops pending rows left by earlier tests, so a test's own rows are claimed in its first batch.
func clearOrluPluginQueue(t *testing.T, th *TestHelper) {
	t.Helper()
	_, err := th.SQLStore.GetMaster().Exec("DELETE FROM orlupluginDeliveries WHERE status='pending'")
	require.NoError(t, err)
}

func orluTestPendingCount(t *testing.T, th *TestHelper, pluginID string) int {
	t.Helper()
	var n int
	require.NoError(t, th.SQLStore.GetMaster().Get(&n, "SELECT count(*) FROM orlupluginDeliveries WHERE pluginid=$1 AND status='pending'", pluginID))
	return n
}

// waitOrluTestDeliveries waits until no delivery is in flight on th's server.
func waitOrluTestDeliveries(t *testing.T, th *TestHelper) {
	t.Helper()
	require.Eventually(t, func() bool { return th.App.Srv().orluPluginDeliveries.busy() == 0 }, 10*time.Second, 5*time.Millisecond)
}

// runOrluTestDeliveries runs one worker pass and waits for the deliveries it started.
func runOrluTestDeliveries(t *testing.T, th *TestHelper, now int64) int {
	t.Helper()
	n := th.App.processOrluPluginDeliveries(th.Context, now)
	waitOrluTestDeliveries(t, th)
	return n
}

func addOrluTestBotToChannel(t *testing.T, th *TestHelper, p *model.OrluPlugin, channel *model.Channel) {
	t.Helper()
	_, appErr := th.App.AddChannelMember(th.Context, p.BotUserId, channel, ChannelMemberOpts{})
	require.Nil(t, appErr)
}

func TestOrluPluginEventsMembership(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})

	withBot := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, withBot)
	withoutBot := th.CreateChannel(t, th.BasicTeam)

	in := orluTestPostEvent(withBot, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, in, ""))
	rows := orluTestDeliveries(t, th, p.Id, in.Id)
	require.Len(t, rows, 1)
	assert.Equal(t, model.OrluPluginDeliveryStatusPending, rows[0].Status)
	assert.Zero(t, rows[0].Attempts)

	out := orluTestPostEvent(withoutBot, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, out, ""))
	assert.Empty(t, orluTestDeliveries(t, th, p.Id, out.Id))

	t.Run("connect_failed and disabled plugins get nothing", func(t *testing.T) {
		for _, status := range []string{model.OrluPluginStatusConnectFailed, model.OrluPluginStatusDisabled} {
			stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
			require.Nil(t, appErr)
			stored.Status = status
			_, appErr = th.App.updateOrluPlugin(th.Context, stored)
			require.Nil(t, appErr)

			ev := orluTestPostEvent(withBot, th.BasicUser.Id)
			require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
			assert.Empty(t, orluTestDeliveries(t, th, p.Id, ev.Id), status)
		}
	})
}

func TestOrluPluginEventsPermission(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated, model.OrluPluginEventBotAddedToChannel})
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)

	// A valid manifest cannot list post_created without the permission, so drop it from the stored record.
	stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	stored.Manifest.Permissions = []string{}
	_, appErr = th.App.updateOrluPlugin(th.Context, stored)
	require.Nil(t, appErr)

	post := orluTestPostEvent(channel, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, post, ""))
	assert.Empty(t, orluTestDeliveries(t, th, p.Id, post.Id))

	added := &model.OrluPluginEvent{Id: model.NewId(), Type: model.OrluPluginEventBotAddedToChannel, TeamId: channel.TeamId, ChannelId: channel.Id, UserId: p.BotUserId}
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, added, ""))
	assert.Len(t, orluTestDeliveries(t, th, p.Id, added.Id), 1)

	t.Run("bot_added_to_channel goes only to the added bot's plugin", func(t *testing.T) {
		other := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id,
			[]string{}, []string{model.OrluPluginEventBotAddedToChannel})
		assert.Empty(t, orluTestDeliveries(t, th, other.Id, added.Id))
	})

	t.Run("bot_added_to_channel needs a subscription", func(t *testing.T) {
		unsubscribed := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id, []string{}, []string{})
		ev := &model.OrluPluginEvent{Id: model.NewId(), Type: model.OrluPluginEventBotAddedToChannel, TeamId: channel.TeamId, ChannelId: channel.Id, UserId: unsubscribed.BotUserId}
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
		assert.Empty(t, orluTestDeliveries(t, th, unsubscribed.Id, ev.Id))
	})

	t.Run("settings_changed always goes to the affected plugin only", func(t *testing.T) {
		other := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id, []string{}, []string{})
		ev := &model.OrluPluginEvent{Id: model.NewId(), Type: model.OrluPluginEventSettingsChanged, TeamId: th.BasicTeam.Id, Data: map[string]any{"keys": []string{"repo"}}}
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, p.Id))
		assert.Len(t, orluTestDeliveries(t, th, p.Id, ev.Id), 1, "p does not list settings_changed but must get it")
		assert.Empty(t, orluTestDeliveries(t, th, other.Id, ev.Id))
	})
}

func TestOrluPluginEventsSkipOwnPosts(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)

	own := orluTestPostEvent(channel, p.BotUserId)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, own, ""))
	assert.Empty(t, orluTestDeliveries(t, th, p.Id, own.Id))
}

// TestOrluPluginEventsHooks checks that the real actions queue their events.
func TestOrluPluginEventsHooks(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents, model.OrluPluginPermReadMembershipEvents},
		[]string{model.OrluPluginEventPostCreated, model.OrluPluginEventReactionAdded, model.OrluPluginEventUserJoinedChannel,
			model.OrluPluginEventUserLeftChannel, model.OrluPluginEventBotAddedToChannel})
	channel := th.CreateChannel(t, th.BasicTeam)

	queued := func(eventType string) []model.OrluPluginEvent {
		var payloads []string
		require.NoError(t, th.SQLStore.GetMaster().Select(&payloads,
			"SELECT payload::text FROM orlupluginDeliveries WHERE pluginid=$1 AND payload->>'type'=$2 AND payload->>'channel_id'=$3", p.Id, eventType, channel.Id))
		evs := make([]model.OrluPluginEvent, len(payloads))
		for i, s := range payloads {
			require.NoError(t, json.Unmarshal([]byte(s), &evs[i]))
		}
		return evs
	}
	waitQueued := func(eventType string) model.OrluPluginEvent {
		t.Helper()
		var evs []model.OrluPluginEvent
		require.Eventually(t, func() bool { evs = queued(eventType); return len(evs) > 0 }, 5*time.Second, 20*time.Millisecond, eventType)
		require.Len(t, evs, 1, eventType)
		return evs[0]
	}

	addOrluTestBotToChannel(t, th, p, channel)
	ev := waitQueued(model.OrluPluginEventBotAddedToChannel)
	assert.Equal(t, p.BotUserId, ev.UserId)
	assert.Equal(t, th.BasicTeam.Id, ev.TeamId)

	th.AddUserToChannel(t, th.BasicUser2, channel)
	ev = waitQueued(model.OrluPluginEventUserJoinedChannel)
	assert.Equal(t, th.BasicUser2.Id, ev.UserId)
	assert.Equal(t, th.BasicUser2.Id, ev.Data["user_id"])

	post := th.CreateMessagePost(t, channel, "hello plugin")
	ev = waitQueued(model.OrluPluginEventPostCreated)
	assert.Equal(t, post.UserId, ev.UserId)
	assert.Equal(t, post.Id, ev.Data["post"].(map[string]any)["id"])
	assert.NotZero(t, ev.CreatedAt)
	assert.NotEmpty(t, ev.Id)

	_, appErr := th.App.SaveReactionForPost(th.Context, &model.Reaction{UserId: th.BasicUser.Id, PostId: post.Id, EmojiName: "smile"})
	require.Nil(t, appErr)
	ev = waitQueued(model.OrluPluginEventReactionAdded)
	assert.Equal(t, "smile", ev.Data["reaction"].(map[string]any)["emoji_name"])

	require.Nil(t, th.App.RemoveUserFromChannel(th.Context, th.BasicUser2.Id, th.BasicUser.Id, channel))
	ev = waitQueued(model.OrluPluginEventUserLeftChannel)
	assert.Equal(t, th.BasicUser2.Id, ev.UserId)

	// The bot's own post and the join/leave system messages are not post_created events.
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{ChannelId: channel.Id, UserId: p.BotUserId, Message: "from the bot"}, channel, model.CreatePostFlags{TriggerWebhooks: true})
	require.Nil(t, appErr)
	marker := th.CreateMessagePost(t, channel, "marker")
	require.Eventually(t, func() bool {
		for _, e := range queued(model.OrluPluginEventPostCreated) {
			if e.Data["post"].(map[string]any)["id"] == marker.Id {
				return true
			}
		}
		return false
	}, 5*time.Second, 20*time.Millisecond)
	assert.Len(t, queued(model.OrluPluginEventPostCreated), 2, "only the two user posts")
}

// Space backing channels are internal, so joining and leaving them is never announced.
func TestOrluPluginEventsSpaceMembership(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadMembershipEvents},
		[]string{model.OrluPluginEventUserJoinedChannel, model.OrluPluginEventUserLeftChannel, model.OrluPluginEventBotAddedToChannel})

	space, err := th.App.Srv().Store().Channel().Save(th.Context, &model.Channel{
		TeamId: th.BasicTeam.Id, DisplayName: "Space", Name: "space-" + model.NewId(), Type: model.ChannelTypeSpace,
	}, -1)
	require.NoError(t, err)
	addOrluTestBotToChannel(t, th, p, space)
	th.AddUserToChannel(t, th.BasicUser2, space)
	require.Nil(t, th.App.RemoveUserFromChannel(th.Context, th.BasicUser2.Id, th.BasicUser.Id, space))

	// A join in a normal channel, emitted after the space changes, marks when they would have been queued.
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)
	count := func(channelID string) int {
		var n int
		require.NoError(t, th.SQLStore.GetMaster().Get(&n, "SELECT COUNT(*) FROM orlupluginDeliveries WHERE pluginid=$1 AND payload->>'channel_id'=$2", p.Id, channelID))
		return n
	}
	require.Eventually(t, func() bool { return count(channel.Id) > 0 }, 5*time.Second, 20*time.Millisecond)
	assert.Zero(t, count(space.Id))
}

func requireOrluSignedEvent(t *testing.T, p *model.OrluPlugin, req orluTestEventRequest) {
	t.Helper()
	assert.Equal(t, p.Id, req.header.Get("X-Orlu-Plugin-Id"))
	ts, err := strconv.ParseInt(req.header.Get("X-Orlu-Request-Timestamp"), 10, 64)
	require.NoError(t, err)
	assert.Equal(t, model.SignOrluPluginRequest(p.Secret, ts, req.body), req.header.Get("X-Orlu-Signature"))
}

func TestProcessOrluPluginDeliveries(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)
	clearOrluPluginQueue(t, th)

	t.Run("2xx is delivered", func(t *testing.T) {
		ev := orluTestPostEvent(channel, th.BasicUser.Id)
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))

		assert.GreaterOrEqual(t, runOrluTestDeliveries(t, th, model.GetMillis()), 1)

		reqs := tp.eventRequests(ev.Id)
		require.Len(t, reqs, 1)
		requireOrluSignedEvent(t, p, reqs[0])
		var got model.OrluPluginEvent
		require.NoError(t, json.Unmarshal(reqs[0].body, &got))
		assert.Equal(t, model.OrluPluginEventPostCreated, got.Type)
		assert.Equal(t, channel.Id, got.ChannelId)
		assert.Equal(t, "hello", got.Data["post"].(map[string]any)["message"])

		rows := orluTestDeliveries(t, th, p.Id, ev.Id)
		require.Len(t, rows, 1)
		assert.Equal(t, model.OrluPluginDeliveryStatusDelivered, rows[0].Status)
	})

	t.Run("one run drains a bounded number of batches", func(t *testing.T) {
		clearOrluPluginQueue(t, th)
		limit := orluPluginDeliveryBatch * orluPluginDeliveryMaxBatch
		now := model.GetMillis()
		ds := make([]*model.OrluPluginDelivery, 0, limit+3)
		for range limit + 3 {
			ds = append(ds, &model.OrluPluginDelivery{PluginId: p.Id, Payload: `{"id":"` + model.NewId() + `","type":"post_created"}`, NextAttemptAt: now})
		}
		require.NoError(t, th.App.Srv().Store().OrluPlugin().EnqueueDeliveries(th.Context, ds))
		countRequests := func() int {
			tp.mu.Lock()
			defer tp.mu.Unlock()
			return len(tp.events)
		}
		before := countRequests()

		assert.Equal(t, limit, runOrluTestDeliveries(t, th, now))
		assert.Equal(t, limit, countRequests()-before)
		assert.Equal(t, 3, orluTestPendingCount(t, th, p.Id), "the rest waits for the next run")

		assert.Equal(t, 3, runOrluTestDeliveries(t, th, now))
		assert.Zero(t, orluTestPendingCount(t, th, p.Id))
	})

	t.Run("rows of a deleted plugin are dropped", func(t *testing.T) {
		gone := model.NewId()
		require.NoError(t, th.App.Srv().Store().OrluPlugin().EnqueueDeliveries(th.Context, []*model.OrluPluginDelivery{
			{PluginId: gone, Payload: `{"id":"a","type":"post_created"}`, NextAttemptAt: 1},
			{PluginId: gone, Payload: `{"id":"b","type":"post_created"}`, NextAttemptAt: 1 << 50},
		}))
		runOrluTestDeliveries(t, th, model.GetMillis())
		assert.Zero(t, orluTestPendingCount(t, th, gone))
	})

	t.Run("failures retry on the schedule, then fail", func(t *testing.T) {
		tp.set(func(tp *orluTestPlugin) { tp.eventsStatus = http.StatusInternalServerError })
		ev := orluTestPostEvent(channel, th.BasicUser.Id)
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))

		now := model.GetMillis()
		for i, wait := range model.OrluPluginRetrySchedule {
			runOrluTestDeliveries(t, th, now)
			rows := orluTestDeliveries(t, th, p.Id, ev.Id)
			require.Len(t, rows, 1)
			assert.Equal(t, model.OrluPluginDeliveryStatusPending, rows[0].Status, "attempt %d", i+1)
			assert.Equal(t, i+1, rows[0].Attempts)
			// Counted from when the attempt ended, which is now plus the request's few milliseconds.
			assert.InDelta(t, now+wait.Milliseconds(), rows[0].NextAttemptAt, 2000)
			assert.GreaterOrEqual(t, rows[0].NextAttemptAt, now+wait.Milliseconds())

			// Not due yet: nothing is sent.
			runOrluTestDeliveries(t, th, rows[0].NextAttemptAt-1)
			assert.Len(t, tp.eventRequests(ev.Id), i+1)
			now = rows[0].NextAttemptAt
		}
		runOrluTestDeliveries(t, th, now)
		rows := orluTestDeliveries(t, th, p.Id, ev.Id)
		require.Len(t, rows, 1)
		assert.Equal(t, model.OrluPluginDeliveryStatusFailed, rows[0].Status)

		reqs := tp.eventRequests(ev.Id)
		require.Len(t, reqs, len(model.OrluPluginRetrySchedule)+1)
		for _, r := range reqs {
			requireOrluSignedEvent(t, p, r)
			assert.JSONEq(t, string(reqs[0].body), string(r.body), "every attempt sends the same event")
		}
	})
}

func TestOrluPluginDeliveriesDroppedOnDisable(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)
	clearOrluPluginQueue(t, th)

	ev := orluTestPostEvent(channel, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
	_, appErr := th.App.DisableOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)

	runOrluTestDeliveries(t, th, model.GetMillis())
	assert.Empty(t, tp.eventRequests(ev.Id))
	assert.Empty(t, orluTestDeliveries(t, th, p.Id, ev.Id))

	t.Run("a plugin that stops receiving after its event was queued", func(t *testing.T) {
		p, appErr := th.App.EnableOrluPlugin(th.Context, p.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.OrluPluginStatusEnabled, p.Status)
		ev := orluTestPostEvent(channel, th.BasicUser.Id)
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))

		// Like a disable that lands between the claim and the send: the queue still holds the row.
		p.Status = model.OrluPluginStatusConnectFailed
		_, appErr = th.App.updateOrluPlugin(th.Context, p)
		require.Nil(t, appErr)

		runOrluTestDeliveries(t, th, model.GetMillis())
		assert.Empty(t, tp.eventRequests(ev.Id))
		assert.Empty(t, orluTestDeliveries(t, th, p.Id, ev.Id))
	})
}

func TestOrluPluginUnresponsive(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	p := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})
	channel := th.CreateChannel(t, th.BasicTeam)
	addOrluTestBotToChannel(t, th, p, channel)
	clearOrluPluginQueue(t, th)

	p.FailingSince = model.GetMillis() - (25 * time.Hour).Milliseconds()
	_, appErr := th.App.updateOrluPlugin(th.Context, p)
	require.Nil(t, appErr)

	systemBot, appErr := th.App.GetSystemBot(th.Context)
	require.Nil(t, appErr)
	dm, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.SystemAdminUser.Id, systemBot.UserId)
	require.Nil(t, appErr)
	notices := func() int {
		posts, appErr := th.App.GetPosts(th.Context, dm.Id, 0, 100)
		require.Nil(t, appErr)
		n := 0
		for _, post := range posts.Posts {
			if strings.Contains(post.Message, p.ManifestId) {
				n++
			}
		}
		return n
	}

	tp.set(func(tp *orluTestPlugin) { tp.eventsStatus = http.StatusInternalServerError })
	ev := orluTestPostEvent(channel, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
	now := model.GetMillis()
	runOrluTestDeliveries(t, th, now)
	require.Len(t, tp.eventRequests(ev.Id), 1)

	got, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusUnresponsive, got.Status)
	assert.Equal(t, 1, notices())

	// Still failing: no second notice, and unresponsive plugins keep getting retries.
	nextAttempt := func() int64 { return orluTestDeliveries(t, th, p.Id, ev.Id)[0].NextAttemptAt }
	runOrluTestDeliveries(t, th, nextAttempt())
	assert.Len(t, tp.eventRequests(ev.Id), 2)
	assert.Equal(t, 1, notices())

	tp.set(func(tp *orluTestPlugin) { tp.eventsStatus = http.StatusOK })
	runOrluTestDeliveries(t, th, nextAttempt())

	got, appErr = th.App.GetOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.OrluPluginStatusEnabled, got.Status)
	assert.Zero(t, got.FailingSince)
	assert.Equal(t, 1, notices())
}

// newOrluHungPluginServer accepts every request and answers none until the test ends or the request is cancelled.
// It returns the server URL and the number of requests open right now.
func newOrluHungPluginServer(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	release := make(chan struct{})
	var open atomic.Int32
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.Add(1)
		defer open.Add(-1)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(hs.Close)
	t.Cleanup(func() { close(release) }) // runs first, so Close does not wait on the open requests
	return hs.URL, &open
}

// pointOrluTestPlugin sends p's requests to rootURL and sets its failing streak.
func pointOrluTestPlugin(t *testing.T, th *TestHelper, p *model.OrluPlugin, rootURL string, failingSince int64) {
	t.Helper()
	stored, appErr := th.App.GetOrluPlugin(th.Context, p.Id)
	require.Nil(t, appErr)
	stored.Manifest.RootURL = rootURL
	stored.FailingSince = failingSince
	_, appErr = th.App.updateOrluPlugin(th.Context, stored)
	require.Nil(t, appErr)
}

// orluTestTick runs one worker pass and fails if it does not return promptly.
func orluTestTick(t *testing.T, th *TestHelper, now int64) int {
	t.Helper()
	done := make(chan int, 1)
	go func() { done <- th.App.processOrluPluginDeliveries(th.Context, now) }()
	select {
	case n := <-done:
		return n
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the worker pass waited on a plugin that does not answer")
		return 0
	}
}

// A plugin that takes the connection and never answers must not hold up the other plugins' events.
func TestOrluPluginDeliveriesHungPlugin(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	perms, events := []string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated}
	channel := th.CreateChannel(t, th.BasicTeam)
	tp := newOrluTestPlugin(t, orluTestPluginID())
	healthy := installOrluEventTestPlugin(t, th, tp, th.BasicTeam.Id, perms, events)
	addOrluTestBotToChannel(t, th, healthy, channel)
	hung := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id, perms, events)
	addOrluTestBotToChannel(t, th, hung, channel)

	hungURL, open := newOrluHungPluginServer(t)
	pointOrluTestPlugin(t, th, hung, hungURL, model.GetMillis()-time.Minute.Milliseconds())
	clearOrluPluginQueue(t, th)

	for i := range 3 {
		ev := orluTestPostEvent(channel, th.BasicUser.Id)
		require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
		orluTestTick(t, th, model.GetMillis())
		require.Eventually(t, func() bool { return len(tp.eventRequests(ev.Id)) == 1 }, 5*time.Second, 10*time.Millisecond, "event %d", i)
	}
	require.Eventually(t, func() bool { return open.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	assert.Never(t, func() bool { return open.Load() > 1 }, 300*time.Millisecond, 10*time.Millisecond,
		"a failing plugin has one request in flight per server")
	assert.Equal(t, 3, orluTestPendingCount(t, th, hung.Id), "its other events wait in the queue")
}

func TestOrluPluginDeliveriesPoolBound(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	p := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id,
		[]string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated})
	hungURL, open := newOrluHungPluginServer(t)
	// Not failing, so nothing but the pool limits how many of its requests are open at once.
	pointOrluTestPlugin(t, th, p, hungURL, 0)
	clearOrluPluginQueue(t, th)

	now := model.GetMillis()
	ds := make([]*model.OrluPluginDelivery, 0, orluPluginDeliveryWorkers+5)
	for range orluPluginDeliveryWorkers + 5 {
		ds = append(ds, &model.OrluPluginDelivery{PluginId: p.Id, Payload: `{"id":"` + model.NewId() + `","type":"post_created"}`, NextAttemptAt: now})
	}
	require.NoError(t, th.App.Srv().Store().OrluPlugin().EnqueueDeliveries(th.Context, ds))

	assert.Equal(t, orluPluginDeliveryWorkers, orluTestTick(t, th, now))
	require.Eventually(t, func() bool { return open.Load() == orluPluginDeliveryWorkers }, 10*time.Second, 10*time.Millisecond)
	assert.Zero(t, orluTestTick(t, th, now), "a full pool claims nothing")
	assert.Never(t, func() bool { return open.Load() > orluPluginDeliveryWorkers }, 300*time.Millisecond, 10*time.Millisecond)
	assert.Equal(t, orluPluginDeliveryWorkers+5, orluTestPendingCount(t, th, p.Id), "the rest stays queued")
}

// A plugin failing for over a day stops piling up events: the daily cleanup gives up its old queued ones.
func TestOrluPluginDeliveriesStaleBacklog(t *testing.T) {
	th := setupOrluPluginHTTP(t).InitBasic(t)
	perms, events := []string{model.OrluPluginPermReadChannelEvents}, []string{model.OrluPluginEventPostCreated}
	channel := th.CreateChannel(t, th.BasicTeam)
	healthy := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id, perms, events)
	addOrluTestBotToChannel(t, th, healthy, channel)
	dead := installOrluEventTestPlugin(t, th, newOrluTestPlugin(t, orluTestPluginID()), th.BasicTeam.Id, perms, events)
	addOrluTestBotToChannel(t, th, dead, channel)
	clearOrluPluginQueue(t, th)

	ev := orluTestPostEvent(channel, th.BasicUser.Id)
	require.NoError(t, th.App.enqueueOrluPluginEvent(th.Context, ev, ""))
	dead.FailingSince = model.GetMillis()
	_, appErr := th.App.updateOrluPlugin(th.Context, dead)
	require.Nil(t, appErr)

	// Not yet a day of failing: everything stays queued.
	th.App.cleanupOrluPluginDeliveries(th.Context, model.GetMillis()+time.Hour.Milliseconds())
	assert.Equal(t, 1, orluTestPendingCount(t, th, dead.Id))

	th.App.cleanupOrluPluginDeliveries(th.Context, model.GetMillis()+(25*time.Hour).Milliseconds())
	rows := orluTestDeliveries(t, th, dead.Id, ev.Id)
	require.Len(t, rows, 1)
	assert.Equal(t, model.OrluPluginDeliveryStatusFailed, rows[0].Status)
	assert.Equal(t, 1, orluTestPendingCount(t, th, healthy.Id), "a healthy plugin's queue is untouched")
}
