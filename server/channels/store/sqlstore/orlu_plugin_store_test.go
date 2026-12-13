// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

func TestOrluPluginStore(t *testing.T) {
	ss := openDeletionJobStore(t, deletionJobTestDB(t))
	ps := ss.OrluPlugin()
	r := request.TestContext(t)

	newPlugin := func() *model.OrluPlugin {
		mid := "com.test" + model.NewId()[:8] + ".plugin"
		p, err := ps.Save(r, &model.OrluPlugin{
			ManifestId:  mid,
			ManifestURL: "https://example.com/manifest.json",
			Manifest:    model.OrluPluginManifest{Id: mid, Name: "Test", Version: "1.0.0", RootURL: "https://example.com", Permissions: []string{}, Events: []string{"settings_changed"}},
			Status:      model.OrluPluginStatusEnabled,
			Secret:      "s3cret",
			BotUserId:   model.NewId(),
			CreatorId:   model.NewId(),
		})
		require.NoError(t, err)
		return p
	}
	isNotFound := func(err error) bool { var nf *store.ErrNotFound; return errors.As(err, &nf) }
	deliveries := func(pluginID string, nexts ...int64) []*model.OrluPluginDelivery {
		var ds []*model.OrluPluginDelivery
		for _, n := range nexts {
			ds = append(ds, &model.OrluPluginDelivery{PluginId: pluginID, Payload: `{"type":"post_created"}`, NextAttemptAt: n})
		}
		return ds
	}

	t.Run("SaveGetAndConflict", func(t *testing.T) {
		p := newPlugin()
		require.NotEmpty(t, p.Id)
		require.NotZero(t, p.CreateAt)

		for name, got := range map[string]func() (*model.OrluPlugin, error){
			"Get":             func() (*model.OrluPlugin, error) { return ps.Get(r, p.Id) },
			"GetByManifestId": func() (*model.OrluPlugin, error) { return ps.GetByManifestId(r, p.ManifestId) },
			"GetByBotUserId":  func() (*model.OrluPlugin, error) { return ps.GetByBotUserId(r, p.BotUserId) },
		} {
			g, err := got()
			require.NoError(t, err, name)
			require.Equal(t, p.Id, g.Id, name)
			require.Equal(t, "s3cret", g.Secret, name)
			require.Equal(t, p.Manifest, g.Manifest, name)
			require.Equal(t, "https://example.com/manifest.json", g.ManifestURL, name)
		}

		dup := *p
		dup.Id = ""
		dup.BotUserId = model.NewId()
		_, err := ps.Save(r, &dup)
		var c *store.ErrConflict
		require.True(t, errors.As(err, &c), "%v", err)

		_, err = ps.Get(r, model.NewId())
		require.True(t, isNotFound(err))

		all, err := ps.GetAll(r)
		require.NoError(t, err)
		found := false
		for _, a := range all {
			found = found || a.Id == p.Id
		}
		require.True(t, found)
	})

	t.Run("Update", func(t *testing.T) {
		p := newPlugin()
		p.Status = model.OrluPluginStatusUnresponsive
		p.FailingSince = 42
		p.Manifest.Version = "2.0.0"
		u, err := ps.Update(r, p)
		require.NoError(t, err)
		g, err := ps.Get(r, p.Id)
		require.NoError(t, err)
		require.Equal(t, model.OrluPluginStatusUnresponsive, g.Status)
		require.EqualValues(t, 42, g.FailingSince)
		require.Equal(t, "2.0.0", g.Manifest.Version)
		require.Equal(t, u.UpdateAt, g.UpdateAt)

		_, err = ps.Update(r, &model.OrluPlugin{Id: model.NewId(), ManifestId: "x.y", BotUserId: model.NewId()})
		require.True(t, isNotFound(err))
	})

	t.Run("Settings", func(t *testing.T) {
		p := newPlugin()
		team := model.NewId()
		require.NoError(t, ps.SetSettings(r, p.Id, "", map[string]string{"a": "server", "b": "1"}, nil))
		require.NoError(t, ps.SetSettings(r, p.Id, team, map[string]string{"a": "team"}, nil))

		srv, err := ps.GetSettings(r, p.Id, "")
		require.NoError(t, err)
		require.Equal(t, map[string]string{"a": "server", "b": "1"}, srv)
		tm, err := ps.GetSettings(r, p.Id, team)
		require.NoError(t, err)
		require.Equal(t, map[string]string{"a": "team"}, tm)

		require.NoError(t, ps.SetSettings(r, p.Id, "", map[string]string{"a": "server2"}, []string{"b"}))
		srv, err = ps.GetSettings(r, p.Id, "")
		require.NoError(t, err)
		require.Equal(t, map[string]string{"a": "server2"}, srv)

		deleted, err := ps.DeleteSettingsKeys(r, p.Id, []string{"a", "missing"})
		require.NoError(t, err)
		require.Equal(t, map[string][]string{"": {"a"}, team: {"a"}}, deleted)
		srv, err = ps.GetSettings(r, p.Id, "")
		require.NoError(t, err)
		require.Empty(t, srv)

		deleted, err = ps.DeleteSettingsKeys(r, p.Id, []string{"a"})
		require.NoError(t, err)
		require.Empty(t, deleted)
	})

	t.Run("DeliveryLifecycle", func(t *testing.T) {
		p := newPlugin()
		require.NoError(t, ps.EnqueueDeliveries(r, deliveries(p.Id, 1, 2, 1<<50)))

		claimed, err := ps.ClaimDueDeliveries(r, 100, 10, 30000)
		require.NoError(t, err)
		require.Len(t, claimed, 2)
		again, err := ps.ClaimDueDeliveries(r, 100, 10, 30000)
		require.NoError(t, err)
		require.Empty(t, again)

		require.NoError(t, ps.MarkDelivered(r, claimed[0].Id, 200))
		require.NoError(t, ps.MarkFailed(r, claimed[1].Id, 200))
		d, f, err := ps.CountDeliveries(r, p.Id, 0)
		require.NoError(t, err)
		require.EqualValues(t, 1, d)
		require.EqualValues(t, 1, f)
		d, f, err = ps.CountDeliveries(r, p.Id, 201)
		require.NoError(t, err)
		require.EqualValues(t, 0, d+f)

		require.NoError(t, ps.EnqueueDeliveries(r, deliveries(p.Id, 5)))
		retry, err := ps.ClaimDueDeliveries(r, 100, 10, 30000)
		require.NoError(t, err)
		require.Len(t, retry, 1)
		require.NoError(t, ps.ScheduleRetry(r, retry[0].Id, 1, 150))
		due, err := ps.ClaimDueDeliveries(r, 150, 10, 30000)
		require.NoError(t, err)
		require.Len(t, due, 1)
		require.Equal(t, 1, due[0].Attempts)
	})

	t.Run("DeletePendingAndCleanup", func(t *testing.T) {
		p := newPlugin()
		require.NoError(t, ps.EnqueueDeliveries(r, deliveries(p.Id, 1, 2, 1<<50)))
		claimed, err := ps.ClaimDueDeliveries(r, 100, 1, 0)
		require.NoError(t, err)
		require.Len(t, claimed, 1)
		require.NoError(t, ps.MarkDelivered(r, claimed[0].Id, 10))

		require.NoError(t, ps.DeletePendingDeliveries(r, p.Id))
		left, err := ps.ClaimDueDeliveries(r, 1<<60, 10, 0)
		require.NoError(t, err)
		for _, l := range left {
			require.NotEqual(t, p.Id, l.PluginId)
		}
		d, _, err := ps.CountDeliveries(r, p.Id, 0)
		require.NoError(t, err)
		require.EqualValues(t, 1, d, "delivered row survives DeletePendingDeliveries")

		n, err := ps.CleanupDeliveries(r, 5)
		require.NoError(t, err)
		require.Zero(t, n)
		n, err = ps.CleanupDeliveries(r, 11)
		require.NoError(t, err)
		require.GreaterOrEqual(t, n, int64(1))
		d, _, err = ps.CountDeliveries(r, p.Id, 0)
		require.NoError(t, err)
		require.Zero(t, d)
	})

	t.Run("FailStaleDeliveries", func(t *testing.T) {
		dead, recent, healthy := newPlugin(), newPlugin(), newPlugin()
		for _, p := range []*model.OrluPlugin{dead, recent, healthy} {
			require.NoError(t, ps.EnqueueDeliveries(r, deliveries(p.Id, 1, 2)))
		}
		cutoff := model.GetMillis() + 1000
		_, err := ps.RecordDeliveryFailure(r, dead.Id, 1, 0)
		require.NoError(t, err)
		_, err = ps.RecordDeliveryFailure(r, recent.Id, cutoff+1, 0)
		require.NoError(t, err)

		n, err := ps.FailStaleDeliveries(r, cutoff-2000)
		require.NoError(t, err)
		require.Zero(t, n, "rows queued after the cutoff stay, even for a dead plugin")

		n, err = ps.FailStaleDeliveries(r, cutoff)
		require.NoError(t, err)
		require.EqualValues(t, 2, n)
		_, failed, err := ps.CountDeliveries(r, dead.Id, 0)
		require.NoError(t, err)
		require.EqualValues(t, 2, failed)
		for _, p := range []*model.OrluPlugin{recent, healthy} {
			_, failed, err := ps.CountDeliveries(r, p.Id, 0)
			require.NoError(t, err)
			require.Zero(t, failed, "a plugin failing only since the cutoff, or not at all, keeps its queue")
		}
		require.NoError(t, ps.DeletePendingDeliveries(r, recent.Id))
		require.NoError(t, ps.DeletePendingDeliveries(r, healthy.Id))
	})

	t.Run("ClaimSharesBatchAcrossPlugins", func(t *testing.T) {
		count := func(ds []*model.OrluPluginDelivery, pluginID string) int {
			n := 0
			for _, d := range ds {
				if d.PluginId == pluginID {
					n++
				}
			}
			return n
		}
		enqueue := func(busy, quiet *model.OrluPlugin) {
			busyAt := make([]int64, 30)
			for i := range busyAt {
				busyAt[i] = int64(10 + i)
			}
			require.NoError(t, ps.EnqueueDeliveries(r, deliveries(busy.Id, busyAt...)))
			// Due later than every busy row, so ordering by due time alone would leave them out.
			require.NoError(t, ps.EnqueueDeliveries(r, deliveries(quiet.Id, 50, 51, 52)))
		}

		t.Run("a busy plugin leaves room for others", func(t *testing.T) {
			busy, quiet := newPlugin(), newPlugin()
			enqueue(busy, quiet)
			claimed, err := ps.ClaimDueDeliveries(r, 1000, 10, 30000)
			require.NoError(t, err)
			require.Equal(t, 3, count(claimed, quiet.Id))
			require.Equal(t, 7, count(claimed, busy.Id))
			require.NoError(t, ps.DeletePendingDeliveries(r, busy.Id))
			require.NoError(t, ps.DeletePendingDeliveries(r, quiet.Id))
		})

		t.Run("a busy plugin alone fills the batch", func(t *testing.T) {
			busy := newPlugin()
			require.NoError(t, ps.EnqueueDeliveries(r, deliveries(busy.Id, 10, 11, 12, 13, 14)))
			claimed, err := ps.ClaimDueDeliveries(r, 1000, 4, 30000)
			require.NoError(t, err)
			require.Equal(t, 4, count(claimed, busy.Id))
			require.NoError(t, ps.DeletePendingDeliveries(r, busy.Id))
		})

		t.Run("a failing plugin gets one row per claim", func(t *testing.T) {
			busy, quiet := newPlugin(), newPlugin()
			enqueue(busy, quiet)
			_, err := ps.RecordDeliveryFailure(r, busy.Id, 1000, 0)
			require.NoError(t, err)
			claimed, err := ps.ClaimDueDeliveries(r, 1000, 10, 30000)
			require.NoError(t, err)
			require.Equal(t, 1, count(claimed, busy.Id))
			require.Equal(t, 3, count(claimed, quiet.Id))
			again, err := ps.ClaimDueDeliveries(r, 1000, 10, 30000)
			require.NoError(t, err)
			require.Equal(t, 1, count(again, busy.Id))
			require.NoError(t, ps.DeletePendingDeliveries(r, busy.Id))
			require.NoError(t, ps.DeletePendingDeliveries(r, quiet.Id))
		})
	})

	t.Run("DeliveryHealth", func(t *testing.T) {
		p := newPlugin()
		get := func() *model.OrluPlugin {
			g, err := ps.Get(r, p.Id)
			require.NoError(t, err)
			return g
		}

		became, err := ps.RecordDeliveryFailure(r, p.Id, 1000, 0)
		require.NoError(t, err)
		require.False(t, became)
		require.EqualValues(t, 1000, get().FailingSince)

		became, err = ps.RecordDeliveryFailure(r, p.Id, 2000, 999)
		require.NoError(t, err)
		require.False(t, became, "streak started after the cutoff")
		require.EqualValues(t, 1000, get().FailingSince, "a running streak keeps its start")

		became, err = ps.RecordDeliveryFailure(r, p.Id, 3000, 1000)
		require.NoError(t, err)
		require.True(t, became)
		require.Equal(t, model.OrluPluginStatusUnresponsive, get().Status)
		became, err = ps.RecordDeliveryFailure(r, p.Id, 4000, 1000)
		require.NoError(t, err)
		require.False(t, became, "only the first switch reports")

		require.NoError(t, ps.RecordDeliverySuccess(r, p.Id))
		g := get()
		require.Equal(t, model.OrluPluginStatusEnabled, g.Status)
		require.Zero(t, g.FailingSince)

		g.Status = model.OrluPluginStatusDisabled
		_, err = ps.Update(r, g)
		require.NoError(t, err)
		became, err = ps.RecordDeliveryFailure(r, p.Id, 5000, 1<<50)
		require.NoError(t, err)
		require.False(t, became)
		require.NoError(t, ps.RecordDeliverySuccess(r, p.Id))
		g = get()
		require.Equal(t, model.OrluPluginStatusDisabled, g.Status, "a disabled plugin stays disabled")
		require.Zero(t, g.FailingSince)
	})

	t.Run("Dialogs", func(t *testing.T) {
		p := newPlugin()
		dlg := &model.OrluPluginDialog{Id: model.NewId(), PluginId: p.Id, URL: "https://example.com/dialog", ExpireAt: 1000}
		require.NoError(t, ps.SaveDialog(r, dlg))
		g, err := ps.GetDialog(r, dlg.Id, 999)
		require.NoError(t, err)
		require.Equal(t, dlg, g)
		_, err = ps.GetDialog(r, dlg.Id, 1000)
		require.True(t, isNotFound(err))
	})

	t.Run("DeleteExpiredDialogs", func(t *testing.T) {
		p := newPlugin()
		expired := &model.OrluPluginDialog{PluginId: p.Id, URL: "u", ExpireAt: 2000}
		live := &model.OrluPluginDialog{PluginId: p.Id, URL: "u", ExpireAt: 2001}
		require.NoError(t, ps.SaveDialog(r, expired))
		require.NoError(t, ps.SaveDialog(r, live))

		n, err := ps.DeleteExpiredDialogs(r, 2000)
		require.NoError(t, err)
		require.GreaterOrEqual(t, n, int64(1))
		var left int
		require.NoError(t, ss.GetMaster().DB().Get(&left, "SELECT count(*) FROM OrluPluginDialogs WHERE Id=$1", expired.Id))
		require.Zero(t, left)
		g, err := ps.GetDialog(r, live.Id, 2000)
		require.NoError(t, err)
		require.Equal(t, live.Id, g.Id)
	})

	t.Run("DeleteCascades", func(t *testing.T) {
		p := newPlugin()
		require.NoError(t, ps.SetSettings(r, p.Id, "", map[string]string{"a": "1"}, nil))
		require.NoError(t, ps.EnqueueDeliveries(r, deliveries(p.Id, 1)))
		dlg := &model.OrluPluginDialog{Id: model.NewId(), PluginId: p.Id, URL: "u", ExpireAt: 1 << 50}
		require.NoError(t, ps.SaveDialog(r, dlg))

		require.NoError(t, ps.Delete(r, p.Id))

		_, err := ps.Get(r, p.Id)
		require.True(t, isNotFound(err))
		s, err := ps.GetSettings(r, p.Id, "")
		require.NoError(t, err)
		require.Empty(t, s)
		_, err = ps.GetDialog(r, dlg.Id, 0)
		require.True(t, isNotFound(err))
		var n int
		require.NoError(t, ss.GetMaster().DB().Get(&n, "SELECT count(*) FROM OrluPluginDeliveries WHERE PluginId=$1", p.Id))
		require.Zero(t, n)
	})
}
