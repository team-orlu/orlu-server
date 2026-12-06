-- :orlu: 이모지 이름을 :mattermost:로 되돌린다. 원래부터 orlu였던 값과 구분할 수 없으므로 orlu는 모두 되돌린다.
UPDATE Posts
SET Message = replace(Message, ':orlu:', ':mattermost:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:orlu:%';

UPDATE Drafts
SET Message = replace(Message, ':orlu:', ':mattermost:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:orlu:%';

UPDATE ScheduledPosts
SET Message = replace(Message, ':orlu:', ':mattermost:'),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Message LIKE '%:orlu:%';

DELETE FROM Reactions m
WHERE m.EmojiName = 'mattermost'
AND EXISTS (SELECT 1 FROM Reactions o WHERE o.PostId = m.PostId AND o.UserId = m.UserId AND o.EmojiName = 'orlu');

UPDATE Posts
SET UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Id IN (SELECT PostId FROM Reactions WHERE EmojiName = 'orlu');

UPDATE Reactions
SET EmojiName = 'mattermost',
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE EmojiName = 'orlu';

UPDATE Preferences
SET Value = regexp_replace(Value, '"name"\s*:\s*"orlu"', '"name":"mattermost"', 'g')
WHERE Category = 'recent_emojis'
AND Value ~ '"name"\s*:\s*"orlu"';

UPDATE Preferences
SET Value = regexp_replace(Value, '"emoji"\s*:\s*"orlu"', '"emoji":"mattermost"', 'g')
WHERE Category = 'custom_status'
AND Value ~ '"emoji"\s*:\s*"orlu"';

UPDATE Users
SET Props = jsonb_set(Props, '{customStatus}',
        to_jsonb(regexp_replace(Props->>'customStatus', '"emoji"\s*:\s*"orlu"', '"emoji":"mattermost"', 'g'))),
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Props->>'customStatus' ~ '"emoji"\s*:\s*"orlu"';

UPDATE ChannelBookmarks
SET Emoji = 'mattermost',
    UpdateAt = (extract(epoch from now()) * 1000)::bigint
WHERE Emoji = 'orlu';
