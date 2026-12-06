-- 기본 제공 이모지 :mattermost:의 이름이 :orlu:로 바뀌었다. 이미 저장된 메시지, 임시글, 예약글, 반응, 최근 사용 이모지,
-- 사용자 상태와 채널 북마크의 이모지 이름도 같이 바꾼다. 바뀐 행은 UpdateAt을 올려 앱이 다시 받아 가게 하고,
-- 게시물의 EditAt은 그대로 둬서 '수정됨' 표시가 붙지 않게 한다.
UPDATE Posts
SET Message = replace(Message, ':mattermost:', ':orlu:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:mattermost:%';

UPDATE Drafts
SET Message = replace(Message, ':mattermost:', ':orlu:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:mattermost:%';

UPDATE ScheduledPosts
SET Message = replace(Message, ':mattermost:', ':orlu:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:mattermost:%';

-- 반응은 (PostId, UserId, EmojiName)이 기본 키다. 같은 사람이 같은 글에 orlu 반응을 이미 남겼다면 겹치지 않게
-- 지워진 orlu 행을 먼저 치우고, 그래도 살아 있는 orlu 행과 겹치는 mattermost 행은 중복이므로 지운다.
DELETE FROM Reactions o
WHERE o.EmojiName = 'orlu' AND o.DeleteAt <> 0
AND EXISTS (SELECT 1 FROM Reactions m WHERE m.PostId = o.PostId AND m.UserId = o.UserId AND m.EmojiName = 'mattermost');

DELETE FROM Reactions m
WHERE m.EmojiName = 'mattermost'
AND EXISTS (SELECT 1 FROM Reactions o WHERE o.PostId = m.PostId AND o.UserId = m.UserId AND o.EmojiName = 'orlu');

UPDATE Posts
SET UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Id IN (SELECT PostId FROM Reactions WHERE EmojiName = 'mattermost');

UPDATE Reactions
SET EmojiName = 'orlu',
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE EmojiName = 'mattermost';

UPDATE Preferences
SET Value = regexp_replace(Value, '"name"\s*:\s*"mattermost"', '"name":"orlu"', 'g')
WHERE Category = 'recent_emojis'
AND Value ~ '"name"\s*:\s*"mattermost"';

UPDATE Preferences
SET Value = regexp_replace(Value, '"emoji"\s*:\s*"mattermost"', '"emoji":"orlu"', 'g')
WHERE Category = 'custom_status'
AND Value ~ '"emoji"\s*:\s*"mattermost"';

-- customStatus는 Props 안에 JSON 문자열로 들어 있다.
UPDATE Users
SET Props = jsonb_set(Props, '{customStatus}',
        to_jsonb(regexp_replace(Props->>'customStatus', '"emoji"\s*:\s*"mattermost"', '"emoji":"orlu"', 'g'))),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Props->>'customStatus' ~ '"emoji"\s*:\s*"mattermost"';

UPDATE ChannelBookmarks
SET Emoji = 'orlu',
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Emoji = 'mattermost';
