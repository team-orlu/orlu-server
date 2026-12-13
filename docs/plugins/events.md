# 이벤트

orlu는 이벤트가 생기면 구독한 플러그인의 `POST {root_url}/orlu/events`로 JSON을 보냅니다. 요청에는 서명이 붙으므로 [requests.md](requests.md)대로 검증하세요.

## 이벤트 종류

| 이벤트 | 발생 시점 | 필요한 권한 | `data` |
|---|---|---|---|
| `post_created` | 봇이 들어간 채널에 새 메시지 | `read_channel_events` | `post` |
| `reaction_added` | 봇이 들어간 채널의 메시지에 반응 | `read_channel_events` | `reaction` |
| `user_joined_channel` | 봇이 들어간 채널에 누가 입장 | `read_membership_events` | `user_id` |
| `user_left_channel` | 봇이 들어간 채널에서 누가 퇴장 | `read_membership_events` | `user_id` |
| `bot_added_to_channel` | 이 플러그인의 봇이 채널에 추가됨 | 없음 | `user_id` (봇의 id) |
| `settings_changed` | 서버 기본값이나 팀 설정이 바뀜 | 없음 | `keys` |

`settings_changed`를 뺀 이벤트는 매니페스트 `events`에 적은 것만 받습니다. `settings_changed`는 적지 않아도 항상 갑니다. [settings.md](settings.md)를 보세요.

## 본문 형식

```json
{
  "id": "1f3mrqjk8pnepbw6mfs3d7w7ca",
  "type": "post_created",
  "created_at": 1765600000000,
  "team_id": "ou6rmb8uc7g4zfzgjw3ocn4smo",
  "channel_id": "xz1ipzimmpf83j8mb6eegoahqe",
  "user_id": "q6x5w1ab3tbf5nmq4huq3b8h3o",
  "data": {
    "post": {"id": "...", "channel_id": "...", "user_id": "...", "message": "안녕하세요", "...": "REST API의 Post 형식"}
  }
}
```

| 필드 | 설명 |
|---|---|
| `id` | 이벤트 고유 id. 같은 이벤트를 다시 보낼 때도 같은 값입니다 |
| `type` | 위 표의 이벤트 이름 |
| `created_at` | 이벤트가 생긴 시각(유닉스 밀리초) |
| `team_id` | 채널이 속한 팀. 개인 메시지와 그룹 메시지, 서버 기본 설정이 바뀐 `settings_changed`에서는 필드가 없습니다 |
| `channel_id` | 이벤트가 생긴 채널. `settings_changed`에는 없습니다 |
| `user_id` | 행동한 사용자. `settings_changed`에는 없습니다 |
| `data` | 이벤트별 내용 |

`data`의 내용은 다음과 같습니다.

- `post_created`: `post`는 REST API의 Post 객체와 같은 형식입니다.
- `reaction_added`: `reaction`은 REST API의 Reaction 객체(`user_id`, `post_id`, `emoji_name`, `create_at`)입니다.
- `user_joined_channel`, `user_left_channel`: `user_id`는 입장하거나 퇴장한 사용자입니다. 본문 최상위 `user_id`와 같습니다.
- `bot_added_to_channel`: 이 플러그인의 봇이 채널에 들어갈 때만 갑니다. 다른 플러그인의 봇이 들어갈 때는 가지 않습니다.
- `settings_changed`: `keys`는 바뀐 설정 key 목록입니다.

## 어떤 이벤트가 가나

orlu는 이벤트가 생기면 플러그인마다 다음 조건을 확인하고, 모두 맞는 플러그인에만 보냅니다.

- 플러그인 상태가 `enabled` 또는 `unresponsive`입니다. 꺼졌거나 `connect_failed`인 플러그인에는 보내지 않습니다.
- 매니페스트 `events`에 그 이벤트가 있고, 필요한 권한이 `permissions`에 있습니다.
- 채널 이벤트는 그 채널에 봇이 멤버로 들어가 있습니다.
- 이벤트를 일으킨 사용자가 그 플러그인의 봇이 아닙니다. 봇이 쓴 메시지는 `post_created`를 만들지 않고, 봇이 단 반응이나 봇 자신의 입장도 그 플러그인에는 가지 않습니다. 플러그인이 자기 글에 반응해 무한히 반복하는 일을 막으려는 규칙입니다.
- `post_created`에서 다음 메시지는 제외합니다.
  - 입장 안내 같은 시스템 메시지. 채널 입장과 퇴장은 `user_joined_channel`, `user_left_channel`이 따로 알려 줍니다.
  - 읽으면 사라지는 메시지(`burn_on_read`)
  - 실행한 사용자에게만 보이는 임시 메시지. 저장되지 않는 메시지라 이벤트도 생기지 않습니다.
- 스페이스 채널(문서 공간이 쓰는 내부 채널)의 입장과 퇴장은 보내지 않습니다.

> **주의: 다른 봇의 메시지는 `post_created`로 옵니다.** 제외하는 것은 이 플러그인의 봇이 쓴 메시지뿐입니다. 다른 플러그인의 봇이 쓴 메시지도 이벤트로 옵니다. 두 플러그인이 서로의 메시지에 답하면 끝없이 주고받게 되니, 봇이 쓴 메시지(`post`의 `props.from_bot`이 `"true"`이거나 작성자가 봇 계정인 경우)에는 답하지 마세요.

이벤트를 큐에 넣는 일은 원래 요청(메시지 쓰기, 채널 추가)과 따로 비동기로 처리합니다. 플러그인이 느리거나 죽어도 메시지 전송은 느려지지 않습니다.

## 전송과 재시도

orlu는 이벤트를 DB 큐에 넣고 백그라운드 작업자가 보냅니다. 서버가 여러 대여도 한 이벤트를 한 서버만 꺼내 보냅니다.

- **성공**: 2xx 응답. 본문은 읽지 않습니다.
- **실패**: 연결 실패, 시간 초과, 2xx가 아닌 응답.
- **재시도**: 처음 한 번 보내고, 실패하면 10초, 1분, 5분, 30분, 2시간 뒤에 한 번씩 다시 보냅니다. 처음을 포함해 최대 6번입니다. 마지막 재시도까지 실패하면 그 이벤트는 `failed`로 기록하고 버립니다. 간격은 작업자 주기(5초) 정도의 오차가 있습니다.
- **보관**: 전송에 성공했거나 끝내 실패한 기록은 7일 동안 두고 하루에 한 번 지웁니다. 시스템 콘솔의 최근 24시간 전송 성공과 실패 수는 이 기록으로 셉니다.
- **끄기와 삭제**: 플러그인을 끄거나 지우면 쌓여 있던 이벤트를 보내지 않고 지웁니다. 다시 켜도 꺼져 있던 동안의 이벤트는 오지 않습니다.

플러그인은 요청을 받으면 바로 2xx로 응답하고, 처리는 백그라운드에서 하세요. 응답이 늦으면 시간 초과로 실패하고 같은 이벤트가 다시 옵니다.

### 순서와 중복

- **순서를 보장하지 않습니다.** 재시도 때문에 늦게 생긴 이벤트가 먼저 도착할 수 있습니다. 순서가 필요하면 `created_at`이나 `post`의 `create_at`을 기준으로 정렬하세요.
- **같은 이벤트가 두 번 갈 수 있습니다.** 플러그인이 2xx로 응답했는데 orlu가 그 응답을 받지 못한 경우가 그렇습니다. 이벤트 `id`를 저장해 두고 이미 처리한 `id`는 건너뛰세요. 재시도해도 `id`는 바뀌지 않습니다.

### 응답 없음 상태

같은 플러그인으로 24시간 동안 성공 없이 실패만 이어지면(전송 실패가 생길 때 판정합니다) 상태가 `unresponsive`(응답 없음)로 바뀌고, 시스템 봇이 모든 시스템 관리자에게 개인 메시지로 알립니다. 알림은 상태가 바뀔 때 한 번 갑니다.

- orlu는 플러그인을 자동으로 끄지 않습니다. `unresponsive`인 동안에도 이벤트와 슬래시 명령어를 계속 보냅니다.
- 이벤트 하나라도 전송에 성공하면 상태가 다시 `enabled`로 돌아갑니다.
