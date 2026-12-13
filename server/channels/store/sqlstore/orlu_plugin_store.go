// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/lib/pq"

	"github.com/team-orlu/orlu-server/server/channels/store"
	"github.com/team-orlu/orlu-server/server/public/model"
	"github.com/team-orlu/orlu-server/server/public/shared/request"
)

type SqlOrluPluginStore struct{ *SqlStore }

const (
	orluPluginFields   = "id,manifestid,manifesturl,manifest,status,secret,botuserid,creatorid,createat,updateat,failingsince"
	orluDeliveryFields = "id,pluginid,payload,attempts,nextattemptat,status,createat,updateat"
)

// orluPluginRow maps the columns explicitly so the Manifest alone goes into the jsonb column.
type orluPluginRow struct {
	Id           string
	ManifestId   string
	ManifestURL  string
	Manifest     []byte
	Status       string
	Secret       string
	BotUserId    string
	CreatorId    string
	CreateAt     int64
	UpdateAt     int64
	FailingSince int64
}

func (r *orluPluginRow) toModel() (*model.OrluPlugin, error) {
	p := &model.OrluPlugin{Id: r.Id, ManifestId: r.ManifestId, ManifestURL: r.ManifestURL, Status: r.Status, Secret: r.Secret, BotUserId: r.BotUserId,
		CreatorId: r.CreatorId, CreateAt: r.CreateAt, UpdateAt: r.UpdateAt, FailingSince: r.FailingSince}
	if err := json.Unmarshal(r.Manifest, &p.Manifest); err != nil {
		return nil, err
	}
	return p, nil
}

func orluPluginConflict(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return store.NewErrConflict("OrluPlugin", err, "")
	}
	return err
}

func (s *SqlOrluPluginStore) getOne(rctx request.CTX, where string, arg string) (*model.OrluPlugin, error) {
	var row orluPluginRow
	if err := s.GetMaster().DB().GetContext(rctx.Context(), &row, "SELECT "+orluPluginFields+" FROM orluplugins WHERE "+where+"=$1", arg); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("OrluPlugin", arg)
		}
		return nil, err
	}
	return row.toModel()
}

func (s *SqlOrluPluginStore) Save(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, error) {
	if p.Id == "" {
		p.Id = model.NewId()
	}
	if p.CreateAt == 0 {
		p.CreateAt = model.GetMillis()
	}
	p.UpdateAt = p.CreateAt
	manifest, err := json.Marshal(p.Manifest)
	if err != nil {
		return nil, err
	}
	_, err = s.GetMaster().DB().ExecContext(rctx.Context(),
		"INSERT INTO orluplugins("+orluPluginFields+") VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)",
		p.Id, p.ManifestId, p.ManifestURL, manifest, p.Status, p.Secret, p.BotUserId, p.CreatorId, p.CreateAt, p.UpdateAt, p.FailingSince)
	if err != nil {
		return nil, orluPluginConflict(err)
	}
	return p, nil
}

func (s *SqlOrluPluginStore) Update(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, error) {
	manifest, err := json.Marshal(p.Manifest)
	if err != nil {
		return nil, err
	}
	p.UpdateAt = model.GetMillis()
	res, err := s.GetMaster().DB().ExecContext(rctx.Context(),
		"UPDATE orluplugins SET manifestid=$2,manifest=$3,status=$4,secret=$5,botuserid=$6,updateat=$7,failingsince=$8,manifesturl=$9 WHERE id=$1",
		p.Id, p.ManifestId, manifest, p.Status, p.Secret, p.BotUserId, p.UpdateAt, p.FailingSince, p.ManifestURL)
	if err != nil {
		return nil, orluPluginConflict(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, store.NewErrNotFound("OrluPlugin", p.Id)
	}
	return p, nil
}

func (s *SqlOrluPluginStore) Get(rctx request.CTX, id string) (*model.OrluPlugin, error) {
	return s.getOne(rctx, "id", id)
}

func (s *SqlOrluPluginStore) GetByManifestId(rctx request.CTX, manifestID string) (*model.OrluPlugin, error) {
	return s.getOne(rctx, "manifestid", manifestID)
}

func (s *SqlOrluPluginStore) GetByBotUserId(rctx request.CTX, botUserID string) (*model.OrluPlugin, error) {
	return s.getOne(rctx, "botuserid", botUserID)
}

func (s *SqlOrluPluginStore) GetAll(rctx request.CTX) ([]*model.OrluPlugin, error) {
	var rows []orluPluginRow
	if err := s.GetMaster().DB().SelectContext(rctx.Context(), &rows, "SELECT "+orluPluginFields+" FROM orluplugins ORDER BY createat, id"); err != nil {
		return nil, err
	}
	out := make([]*model.OrluPlugin, 0, len(rows))
	for i := range rows {
		p, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *SqlOrluPluginStore) Delete(rctx request.CTX, id string) error {
	tx, err := s.GetMaster().DB().BeginTxx(rctx.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, t := range []string{"orlupluginsettings", "orlupluginDeliveries", "orlupluginDialogs"} {
		if _, err := tx.ExecContext(rctx.Context(), "DELETE FROM "+t+" WHERE pluginid=$1", id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(rctx.Context(), "DELETE FROM orluplugins WHERE id=$1", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.NewErrNotFound("OrluPlugin", id)
	}
	return tx.Commit()
}

func (s *SqlOrluPluginStore) GetSettings(rctx request.CTX, pluginID, teamID string) (map[string]string, error) {
	var rows []struct{ Key, Value string }
	if err := s.GetMaster().DB().SelectContext(rctx.Context(), &rows, "SELECT key, value FROM orlupluginsettings WHERE pluginid=$1 AND teamid=$2", pluginID, teamID); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Key] = row.Value
	}
	return out, nil
}

func (s *SqlOrluPluginStore) SetSettings(rctx request.CTX, pluginID, teamID string, set map[string]string, remove []string) error {
	tx, err := s.GetMaster().DB().BeginTxx(rctx.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for k, v := range set {
		if _, err := tx.ExecContext(rctx.Context(),
			"INSERT INTO orlupluginsettings(pluginid,teamid,key,value) VALUES($1,$2,$3,$4) ON CONFLICT (pluginid,teamid,key) DO UPDATE SET value=EXCLUDED.value",
			pluginID, teamID, k, v); err != nil {
			return err
		}
	}
	if len(remove) > 0 {
		if _, err := tx.ExecContext(rctx.Context(), "DELETE FROM orlupluginsettings WHERE pluginid=$1 AND teamid=$2 AND key=ANY($3)", pluginID, teamID, pq.Array(remove)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SqlOrluPluginStore) DeleteSettingsKeys(rctx request.CTX, pluginID string, keys []string) (map[string][]string, error) {
	var rows []struct{ TeamId, Key string }
	if err := s.GetMaster().DB().SelectContext(rctx.Context(), &rows,
		"DELETE FROM orlupluginsettings WHERE pluginid=$1 AND key=ANY($2) RETURNING teamid, key", pluginID, pq.Array(keys)); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, row := range rows {
		out[row.TeamId] = append(out[row.TeamId], row.Key)
	}
	return out, nil
}

func (s *SqlOrluPluginStore) EnqueueDeliveries(rctx request.CTX, ds []*model.OrluPluginDelivery) error {
	if len(ds) == 0 {
		return nil
	}
	tx, err := s.GetMaster().DB().BeginTxx(rctx.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	now := model.GetMillis()
	for _, d := range ds {
		if d.Id == "" {
			d.Id = model.NewId()
		}
		d.Status = model.OrluPluginDeliveryStatusPending
		d.CreateAt, d.UpdateAt = now, now
		if _, err := tx.ExecContext(rctx.Context(), "INSERT INTO orlupluginDeliveries("+orluDeliveryFields+") VALUES($1,$2,$3,$4,$5,$6,$7,$8)",
			d.Id, d.PluginId, d.Payload, d.Attempts, d.NextAttemptAt, d.Status, d.CreateAt, d.UpdateAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClaimDueDeliveries picks and leases in one statement; SKIP LOCKED lets concurrent workers claim disjoint rows.
// The batch is shared round-robin: every plugin's oldest due row comes before any plugin's second, so one plugin's
// backlog cannot crowd out the others. A failing plugin gets one row per claim, so its slow requests take one slot.
// The window function ranks candidates in a CTE because Postgres refuses FOR UPDATE beside one; the locking
// select checks status and due time again, so a row another worker leased meanwhile is not taken twice.
func (s *SqlOrluPluginStore) ClaimDueDeliveries(rctx request.CTX, now int64, limit int, leaseMs int64) ([]*model.OrluPluginDelivery, error) {
	var ds []*model.OrluPluginDelivery
	err := s.GetMaster().DB().SelectContext(rctx.Context(), &ds,
		"WITH ranked AS ("+
			"SELECT d.id, ROW_NUMBER() OVER (PARTITION BY d.pluginid ORDER BY d.nextattemptat, d.id) AS rn, COALESCE(p.failingsince, 0) AS failingsince "+
			"FROM orlupluginDeliveries d LEFT JOIN orluplugins p ON p.id=d.pluginid "+
			"WHERE d.status='pending' AND d.nextattemptat<=$2"+
			") "+
			"UPDATE orlupluginDeliveries SET nextattemptat=$1 WHERE id IN ("+
			"SELECT d.id FROM orlupluginDeliveries d JOIN ranked c ON c.id=d.id "+
			"WHERE d.status='pending' AND d.nextattemptat<=$2 AND (c.failingsince=0 OR c.rn=1) "+
			"ORDER BY c.rn, d.nextattemptat LIMIT $3 FOR UPDATE OF d SKIP LOCKED"+
			") RETURNING "+orluDeliveryFields, now+leaseMs, now, limit)
	return ds, err
}

func (s *SqlOrluPluginStore) finish(rctx request.CTX, id, status string, now int64) error {
	_, err := s.GetMaster().DB().ExecContext(rctx.Context(), "UPDATE orlupluginDeliveries SET status=$2,updateat=$3 WHERE id=$1", id, status, now)
	return err
}

func (s *SqlOrluPluginStore) MarkDelivered(rctx request.CTX, id string, now int64) error {
	return s.finish(rctx, id, model.OrluPluginDeliveryStatusDelivered, now)
}

func (s *SqlOrluPluginStore) MarkFailed(rctx request.CTX, id string, now int64) error {
	return s.finish(rctx, id, model.OrluPluginDeliveryStatusFailed, now)
}

func (s *SqlOrluPluginStore) ScheduleRetry(rctx request.CTX, id string, attempts int, nextAt int64) error {
	_, err := s.GetMaster().DB().ExecContext(rctx.Context(), "UPDATE orlupluginDeliveries SET attempts=$2,nextattemptat=$3,updateat=$4 WHERE id=$1", id, attempts, nextAt, model.GetMillis())
	return err
}

func (s *SqlOrluPluginStore) DeletePendingDeliveries(rctx request.CTX, pluginID string) error {
	_, err := s.GetMaster().DB().ExecContext(rctx.Context(), "DELETE FROM orlupluginDeliveries WHERE pluginid=$1 AND status='pending'", pluginID)
	return err
}

// RecordDeliveryFailure and RecordDeliverySuccess change only the failing state with conditional updates,
// so they never undo a concurrent disable or manifest refresh, and only one server sees the switch to unresponsive.
func (s *SqlOrluPluginStore) RecordDeliveryFailure(rctx request.CTX, id string, now, unresponsiveBefore int64) (bool, error) {
	if _, err := s.GetMaster().DB().ExecContext(rctx.Context(),
		"UPDATE orluplugins SET failingsince=$2 WHERE id=$1 AND failingsince=0 AND status IN ('enabled','unresponsive')", id, now); err != nil {
		return false, err
	}
	res, err := s.GetMaster().DB().ExecContext(rctx.Context(),
		"UPDATE orluplugins SET status='unresponsive',updateat=$2 WHERE id=$1 AND status='enabled' AND failingsince>0 AND failingsince<=$3", id, now, unresponsiveBefore)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *SqlOrluPluginStore) RecordDeliverySuccess(rctx request.CTX, id string) error {
	_, err := s.GetMaster().DB().ExecContext(rctx.Context(),
		"UPDATE orluplugins SET failingsince=0,status=CASE WHEN status='unresponsive' THEN 'enabled' ELSE status END,updateat=$2 "+
			"WHERE id=$1 AND (failingsince<>0 OR status='unresponsive')", id, model.GetMillis())
	return err
}

func (s *SqlOrluPluginStore) CleanupDeliveries(rctx request.CTX, before int64) (int64, error) {
	res, err := s.GetMaster().DB().ExecContext(rctx.Context(), "DELETE FROM orlupluginDeliveries WHERE status IN ('delivered','failed') AND updateat<$1", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *SqlOrluPluginStore) FailStaleDeliveries(rctx request.CTX, before int64) (int64, error) {
	res, err := s.GetMaster().DB().ExecContext(rctx.Context(),
		"UPDATE orlupluginDeliveries d SET status='failed',updateat=$2 FROM orluplugins p "+
			"WHERE p.id=d.pluginid AND p.failingsince>0 AND p.failingsince<$1 AND d.status='pending' AND d.createat<$1", before, model.GetMillis())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *SqlOrluPluginStore) CountDeliveries(rctx request.CTX, pluginID string, since int64) (int64, int64, error) {
	var c struct{ Delivered, Failed int64 }
	err := s.GetMaster().DB().GetContext(rctx.Context(), &c,
		"SELECT count(*) FILTER (WHERE status='delivered') AS delivered, count(*) FILTER (WHERE status='failed') AS failed FROM orlupluginDeliveries WHERE pluginid=$1 AND updateat>=$2", pluginID, since)
	return c.Delivered, c.Failed, err
}

func (s *SqlOrluPluginStore) SaveDialog(rctx request.CTX, d *model.OrluPluginDialog) error {
	if d.Id == "" {
		d.Id = model.NewId()
	}
	_, err := s.GetMaster().DB().ExecContext(rctx.Context(), "INSERT INTO orlupluginDialogs(id,pluginid,url,expireat) VALUES($1,$2,$3,$4)", d.Id, d.PluginId, d.URL, d.ExpireAt)
	return err
}

func (s *SqlOrluPluginStore) GetDialog(rctx request.CTX, id string, now int64) (*model.OrluPluginDialog, error) {
	var d model.OrluPluginDialog
	if err := s.GetMaster().DB().GetContext(rctx.Context(), &d, "SELECT id,pluginid,url,expireat FROM orlupluginDialogs WHERE id=$1 AND expireat>$2", id, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("OrluPluginDialog", id)
		}
		return nil, err
	}
	return &d, nil
}

func (s *SqlOrluPluginStore) DeleteExpiredDialogs(rctx request.CTX, before int64) (int64, error) {
	res, err := s.GetMaster().DB().ExecContext(rctx.Context(), "DELETE FROM orlupluginDialogs WHERE expireat<=$1", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
