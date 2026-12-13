# 슬래시 명령어, 버튼, 대화상자

## 봇 토큰으로 REST API 쓰기

플러그인은 install 요청으로 받은 봇 토큰으로 orlu REST API를 부릅니다.

```
POST {server_url}/api/v4/posts
Authorization: Bearer {bot_access_token}
Content-Type: application/json

{"channel_id": "...", "message": "안녕하세요"}
```

API 명세는 저장소의 `api/v4/source/` 아래 YAML 파일에 있습니다(`posts.yaml`, `bots.yaml`, `actions.yaml`, `commands.yaml` 등). 플러그인 봇은 일반 봇 계정과 같은 권한을 가지므로, 봇이 멤버로 들어간 채널에만 메시지를 쓸 수 있습니다. 봇이 속한 팀의 공개 채널은 들어가 있지 않아도 읽을 수 있습니다.

## 슬래시 명령어

### 등록

매니페스트 `slash_commands`에 적습니다.

```json
{"trigger": "github", "description": "GitHub 연동", "hint": "subscribe owner/repo", "autocomplete": true}
```

- 트리거가 기본 명령어나 다른 플러그인의 트리거와 겹치면 설치와 새로고침을 거부합니다.
- 봇이 속한 팀에서만 쓸 수 있습니다. 다른 팀에서는 자동완성에 나오지 않고, 실행하면 사용자에게만 "이 팀에는 설치되지 않은 플러그인입니다."라는 임시 메시지를 보여 줍니다. 플러그인에는 요청이 가지 않습니다.
- 그 팀에 같은 트리거의 팀 커스텀 슬래시 명령어가 있으면 팀 명령어가 먼저 실행되고 플러그인 명령어는 가려집니다. 자동완성에서도 팀 명령어만 나옵니다.

### 요청

사용자가 `/github subscribe owner/repo`를 실행하면 `POST {root_url}/orlu/commands`로 JSON이 갑니다. 서명 헤더가 붙습니다.

```json
{
  "command": "/github",
  "text": "subscribe owner/repo",
  "user_id": "...",
  "channel_id": "...",
  "team_id": "...",
  "root_id": "",
  "trigger_id": "...",
  "bot_in_channel": true
}
```

| 필드 | 설명 |
|---|---|
| `command` | 슬래시와 트리거 |
| `text` | 트리거 뒤에 입력한 내용 |
| `user_id`, `channel_id`, `team_id` | 실행한 사용자, 실행한 채널, 그 채널의 팀 |
| `root_id` | 스레드 안에서 실행했다면 스레드 루트 메시지 id |
| `trigger_id` | 대화상자를 열 때 쓰는 값 (아래 참고) |
| `bot_in_channel` | 플러그인 봇이 그 채널의 멤버인지 여부 |

폼 인코딩이 아니라 JSON입니다. 플러그인은 요청을 받으면 서명부터 검증하세요.

### 응답

2xx로 응답하면 성공입니다. `Content-Type: application/json`이면 JSON으로, 아니면 본문 전체를 텍스트 응답으로 읽습니다. 본문은 1MB까지 읽습니다. 2xx가 아니면 사용자에게 명령어 실행 오류가 보입니다.

```json
{
  "response_type": "in_channel",
  "text": "구독했습니다.",
  "attachments": [],
  "props": {}
}
```

- `response_type`은 `in_channel`(채널에 메시지로 남김)과 `ephemeral`(실행한 사용자에게만 보임)입니다. 비워 두면 `ephemeral`입니다.
- 메시지 꾸미기에는 기존 첨부(`attachments`)와 `props`의 블록 메시지(`orlu_blocks`, `orlu_blocks_actions`)를 그대로 쓸 수 있습니다. `extra_responses`로 메시지를 여러 개 보낼 수도 있습니다. 블록 형식은 `server/public/model/post_interactive_blocks.go`와 `mm_blocks_actions.go`를 보세요.
- 응답 메시지의 작성자는 `in_channel`이든 `ephemeral`이든 플러그인 봇입니다. 명령어를 실행한 사용자가 아닙니다. 그래서 응답에 단 버튼도 서명됩니다(아래 [서명되는 조건](#서명되는-조건) 참고).
- `bot_in_channel`이 `false`인 채널에서는 봇이 메시지를 쓸 수 없으므로, `in_channel` 응답도 실행한 사용자에게만 보이는 임시 메시지로 바뀝니다. 봇이 없는 채널이어도 요청은 플러그인에 갑니다. 이 값을 보고 "먼저 `/invite @봇이름`을 해 주세요"라고 안내하세요.

### 오래 걸리는 일

응답을 기다리는 시간은 `OutgoingIntegrationRequestsTimeout`(기본 30초)입니다. 그보다 오래 걸리는 일은 바로 빈 응답(`204` 또는 `{}`)을 보내 아무것도 보여 주지 않고 끝낸 뒤에, 작업이 끝나면 봇 토큰으로 `POST /api/v4/posts`를 불러 결과를 쓰세요.

## 버튼

메시지의 첨부나 블록에 버튼을 달고, 사용자가 누르면 orlu가 버튼에 지정한 URL로 요청을 보냅니다. 첨부 형식은 다음과 같습니다.

```json
{
  "channel_id": "...",
  "message": "",
  "props": {
    "attachments": [{
      "text": "PR #12를 병합할까요?",
      "actions": [{
        "id": "merge",
        "name": "병합",
        "type": "button",
        "integration": {
          "url": "https://github-plugin.example.com/actions/merge",
          "context": {"pr": 12}
        }
      }]
    }]
  }
}
```

요청 본문은 다음과 같습니다.

```json
{
  "user_id": "...",
  "user_name": "...",
  "channel_id": "...",
  "channel_name": "...",
  "team_id": "...",
  "team_domain": "...",
  "post_id": "...",
  "trigger_id": "...",
  "type": "",
  "data_source": "",
  "context": {"pr": 12}
}
```

플러그인은 `200`으로 응답해야 합니다. 다른 상태 코드는 사용자에게 오류로 보입니다. 응답 본문은 `{"update": {...}, "ephemeral_text": "..."}` 형식이고, `update`로 메시지를 바꾸거나 `ephemeral_text`로 누른 사용자에게만 안내를 보여 줄 수 있습니다.

### 서명되는 조건

버튼 요청은 다음 조건을 **모두** 만족할 때만 서명합니다.

- 버튼이 달린 메시지의 작성자가 이 플러그인의 봇입니다. 작성자가 봇인 임시 메시지도 포함합니다.
- 버튼 URL이 매니페스트 `root_url`과 같거나 `root_url + "/"`로 시작합니다.
- 플러그인 상태가 `enabled` 또는 `unresponsive`입니다.

슬래시 명령어 응답은 `ephemeral`이어도 작성자가 플러그인 봇이므로 그 안의 버튼도 서명됩니다. 버튼 응답의 `update`로 메시지를 바꿀 때 `update`에 `user_id`를 넣어도 작성자는 바뀌지 않습니다. 그래서 바뀐 메시지에 단 버튼도 계속 서명됩니다.

조건 중 하나라도 어긋나면 서명 없이 그 URL로 보냅니다. 막지 않습니다. 사용자가 직접 올린 메시지에도 버튼을 달 수 있기 때문에, 누군가 플러그인의 주소를 가리키는 버튼을 만들어 누르게 할 수 있습니다. 이 요청은 서명이 없거나 틀린 채로 도착합니다.

블록 메시지의 `orlu_blocks_actions`에서 `type`이 `external`인 항목도 같은 규칙을 따릅니다.

**플러그인은 서명이 없거나 맞지 않는 요청을 모두 거부해야 합니다.** 서명된 요청만 믿으세요. 서명이 맞는 요청이면 `user_id`는 실제로 버튼을 누른 사용자이고, 버튼은 플러그인 봇이 만든 것입니다.

## 대화상자

대화상자는 플러그인이 봇 토큰으로 `POST /api/v4/actions/dialogs/open`을 불러 엽니다. `trigger_id`는 슬래시 명령어 요청이나 버튼 요청에서 받은 값입니다.

```json
{
  "trigger_id": "...",
  "url": "https://github-plugin.example.com/dialogs/subscribe",
  "dialog": {
    "callback_id": "subscribe",
    "title": "저장소 구독",
    "submit_label": "구독",
    "elements": [
      {"display_name": "저장소", "name": "repo", "type": "text", "placeholder": "owner/repo"}
    ]
  }
}
```

`trigger_id`는 `OutgoingIntegrationRequestsTimeout`(기본 30초) 안에 써야 합니다. 요청을 받으면 바로 대화상자를 여세요.

### 제출 URL 처리

봇이 연 대화상자의 `url`이 `root_url` 아래이면, orlu는 이 URL을 서버가 만든 토큰(`orlu-plugin-dialog://...`)으로 바꿔서 클라이언트에 보냅니다. 실제 URL은 서버에 30분 동안만 보관합니다. 사용자가 제출하면 클라이언트가 보낸 URL은 무시하고 보관해 둔 URL로 요청을 보내면서 서명을 붙입니다.

- 플러그인은 요청을 서명된 제출로 받습니다. 본문은 다음과 같고 `url` 필드는 비어 있습니다.

  ```json
  {
    "type": "dialog_submission",
    "callback_id": "subscribe",
    "state": "",
    "user_id": "...",
    "channel_id": "...",
    "team_id": "...",
    "submission": {"repo": "owner/repo"},
    "cancelled": false
  }
  ```

- 응답은 `200`이고, 본문이 없거나 `{}`이면 대화상자가 닫힙니다. 오류는 `{"error": "..."}`나 `{"errors": {"repo": "..."}}`로 돌려줍니다.
- 30분이 지났거나 그 사이 플러그인이 꺼지거나 `root_url`이 바뀌었으면 제출이 `400`으로 실패합니다.
- 봇이 아닌 사용자가 열었거나 `url`이 `root_url` 밖이면 토큰으로 바꾸지 않고 서명도 하지 않습니다.

### 알려진 제한

이 버전은 다음 URL을 토큰으로 바꾸지도, 서명하지도 않습니다. 클라이언트가 보낸 URL 그대로 서명 없이 요청이 갑니다.

- 동적 선택(`data_source: "dynamic"`)의 `data_source_url`
- 필드 새로고침에 쓰는 대화상자의 `source_url`
- 대화상자 요소의 `action_button.url`

이 URL로 오는 요청은 누가 보냈는지 알 수 없습니다. 서명이 없는 요청이 들어왔다고 해서 거부하면 이 기능이 동작하지 않으니, 이 주소는 서명 검증을 하는 경로와 분리하고 다음 원칙을 지키세요.

- 비밀값이나 사용자 정보를 응답에 담지 않습니다. 선택지에 보여 줄 공개 가능한 값만 돌려줍니다.
- 상태를 바꾸는 일은 하지 않습니다. 그런 일은 서명된 제출 요청에서 처리합니다.
