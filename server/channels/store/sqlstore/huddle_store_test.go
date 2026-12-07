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

func TestHuddleStore(t *testing.T) {
	ss := openDeletionJobStore(t, deletionJobTestDB(t))
	hs := ss.Huddle()
	r := request.TestContext(t)
	start := func(channel string) *model.Huddle {
		h, err := hs.Start(r, &model.Huddle{ChannelId: channel, TeamId: model.NewId(), CreatorId: model.NewId(), CreateAt: 1})
		require.NoError(t, err)
		return h
	}
	join := func(h *model.Huddle, user string, seen int64) error {
		return hs.Join(r, &model.HuddleParticipant{HuddleId: h.Id, UserId: user, JoinAt: 5, LastSeenAt: seen})
	}
	isConflict := func(err error) bool { var c *store.ErrConflict; return errors.As(err, &c) }

	t.Run("StartRejectsSecondActiveHuddle", func(t *testing.T) {
		ch := model.NewId()
		h := start(ch)
		_, err := hs.Start(r, &model.Huddle{ChannelId: ch, CreatorId: model.NewId(), CreateAt: 2})
		require.True(t, isConflict(err), "%v", err)
		ok, err := hs.End(r, h.Id, 10)
		require.NoError(t, err)
		require.True(t, ok)
		start(ch)
	})

	t.Run("JoinRejectsSecondActiveHuddleForUser", func(t *testing.T) {
		a, b, u := start(model.NewId()), start(model.NewId()), model.NewId()
		require.NoError(t, join(a, u, 1))
		require.True(t, isConflict(join(b, u, 1)))
		ok, err := hs.Leave(r, a.Id, u, 9)
		require.NoError(t, err)
		require.True(t, ok)
		require.NoError(t, join(b, u, 1))
		var nf *store.ErrNotFound
		_, err = hs.GetParticipant(r, a.Id, u)
		require.True(t, errors.As(err, &nf))
	})

	t.Run("GetActiveForUserChannels", func(t *testing.T) {
		u, other := model.NewId(), model.NewId()
		mine, theirs := start(model.NewId()), start(model.NewId())
		_, err := ss.GetMaster().Exec("INSERT INTO channelmembers(channelid,userid,roles,lastviewedat,msgcount,mentioncount,notifyprops,lastupdateat,msgcountroot,mentioncountroot,urgentmentioncount) VALUES($1,$2,'',0,0,0,'{}',0,0,0,0)", mine.ChannelId, u)
		require.NoError(t, err)
		stay, gone := model.NewId(), model.NewId()
		require.NoError(t, join(mine, stay, 1))
		require.NoError(t, join(mine, gone, 1))
		require.NoError(t, join(theirs, other, 1))
		_, err = hs.Leave(r, mine.Id, gone, 9)
		require.NoError(t, err)
		got, err := hs.GetActiveForUserChannels(r, u)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, mine.Id, got[0].Huddle.Id)
		require.Len(t, got[0].Participants, 1)
		require.Equal(t, stay, got[0].Participants[0].UserId)
	})

	t.Run("GetRecentForUser", func(t *testing.T) {
		u, team := model.NewId(), model.NewId()
		member := func(ch string) {
			_, err := ss.GetMaster().Exec("INSERT INTO channelmembers(channelid,userid,roles,lastviewedat,msgcount,mentioncount,notifyprops,lastupdateat,msgcountroot,mentioncountroot,urgentmentioncount) VALUES($1,$2,'',0,0,0,'{}',0,0,0,0)", ch, u)
			require.NoError(t, err)
		}
		begin := func(teamID string, at int64) *model.Huddle {
			h, err := hs.Start(r, &model.Huddle{ChannelId: model.NewId(), TeamId: teamID, CreatorId: model.NewId(), CreateAt: at})
			require.NoError(t, err)
			return h
		}
		ended, ongoing, dm := begin(team, 10), begin(team, 20), begin("", 30)
		otherTeam, notMine := begin(model.NewId(), 40), begin(team, 50)
		for _, h := range []*model.Huddle{ended, ongoing, dm, otherTeam} {
			member(h.ChannelId)
		}
		visitor := model.NewId()
		require.NoError(t, join(ended, visitor, 1))
		_, err := hs.Leave(r, ended.Id, visitor, 15)
		require.NoError(t, err)
		_, err = hs.End(r, ended.Id, 16)
		require.NoError(t, err)

		got, err := hs.GetRecentForUser(r, u, team, 10)
		require.NoError(t, err)
		ids := make([]string, 0, len(got))
		for _, h := range got {
			ids = append(ids, h.Huddle.Id)
		}
		require.Equal(t, []string{dm.Id, ongoing.Id, ended.Id}, ids, "newest first, only this team and DMs, only my channels: %v", notMine.Id)
		require.Len(t, got[2].Participants, 1, "an ended huddle keeps the people who were in it")
		require.Equal(t, visitor, got[2].Participants[0].UserId)

		got, err = hs.GetRecentForUser(r, u, team, 1)
		require.NoError(t, err)
		require.Len(t, got, 1)
	})

	t.Run("GetStaleParticipants", func(t *testing.T) {
		h := start(model.NewId())
		stale, fresh, left := model.NewId(), model.NewId(), model.NewId()
		require.NoError(t, join(h, stale, 100))
		require.NoError(t, join(h, fresh, 300))
		require.NoError(t, join(h, left, 100))
		_, err := hs.Leave(r, h.Id, left, 150)
		require.NoError(t, err)
		mine := func() []*model.HuddleParticipant {
			all, err := hs.GetStaleParticipants(r, 200, 100)
			require.NoError(t, err)
			var got []*model.HuddleParticipant
			for _, p := range all {
				if p.HuddleId == h.Id {
					got = append(got, p)
				}
			}
			return got
		}
		got := mine()
		require.Len(t, got, 1)
		require.Equal(t, stale, got[0].UserId)
		require.NoError(t, hs.Touch(r, h.Id, stale, 400))
		require.Empty(t, mine())
	})

	t.Run("CountDistinctParticipantsIncludesLeftAndRejoined", func(t *testing.T) {
		h := start(model.NewId())
		a, b := model.NewId(), model.NewId()
		require.NoError(t, join(h, a, 1))
		_, err := hs.Leave(r, h.Id, a, 9)
		require.NoError(t, err)
		require.NoError(t, hs.Join(r, &model.HuddleParticipant{HuddleId: h.Id, UserId: a, JoinAt: 10, LastSeenAt: 10}))
		require.NoError(t, join(h, b, 1))
		n, err := hs.CountDistinctParticipants(r, h.Id)
		require.NoError(t, err)
		require.EqualValues(t, 2, n)
	})

	t.Run("SfuMidsRoundTrip", func(t *testing.T) {
		h, u := start(model.NewId()), model.NewId()
		require.NoError(t, hs.Join(r, &model.HuddleParticipant{HuddleId: h.Id, UserId: u, JoinAt: 5, LastSeenAt: 5, SfuMids: model.StringArray{"0"}}))
		p, err := hs.GetParticipant(r, h.Id, u)
		require.NoError(t, err)
		require.Equal(t, model.StringArray{"0"}, p.SfuMids)
		p.SfuMids = append(p.SfuMids, "1")
		require.NoError(t, hs.UpdateParticipant(r, p))
		p, err = hs.GetActiveParticipantForUser(r, u)
		require.NoError(t, err)
		require.Equal(t, model.StringArray{"0", "1"}, p.SfuMids)
	})

	t.Run("EndIsIdempotent", func(t *testing.T) {
		h := start(model.NewId())
		ok, err := hs.End(r, h.Id, 10)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = hs.End(r, h.Id, 11)
		require.NoError(t, err)
		require.False(t, ok)
	})
}
