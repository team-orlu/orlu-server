# orlu 플러그인 개발 시작하기

orlu 플러그인은 개발자가 직접 운영하는 HTTP 서버입니다. orlu 서버 안에서 코드가 돌지 않습니다. orlu는 플러그인 서버의 고정 경로로 요청을 보내고, 플러그인은 봇 토큰으로 orlu REST API를 불러 메시지를 씁니다.

플러그인은 다음 일을 합니다.

- 슬래시 명령어를 등록하고, 사용자가 실행하면 응답합니다.
- 메시지, 반응, 채널 입장과 퇴장 이벤트를 받습니다.
- 메시지에 버튼을 달고 대화상자를 열어 사용자와 주고받습니다.
- 팀마다 다른 설정을 읽습니다.

화면을 확장하는 기능(사이드바 패널, 메시지 메뉴, 채널 헤더 버튼)은 없습니다. 플러그인은 메시지 카드, 버튼, 대화상자로만 화면에 나타납니다.

## 문서 목록

| 문서 | 내용 |
|---|---|
| [requests.md](requests.md) | orlu가 보내는 요청의 서명 검증(Go, TypeScript 예제), install 요청 확인 절차 |
| [events.md](events.md) | 이벤트 종류와 본문, 재시도, 중복 처리 |
| [commands-and-actions.md](commands-and-actions.md) | 슬래시 명령어, 버튼, 대화상자, 봇 토큰으로 REST API 쓰기 |
| [settings.md](settings.md) | 팀별 설정 정의와 읽는 법 |

## 만드는 순서

1. 플러그인 서버를 만듭니다. 다음 네 경로를 받아야 합니다.

   | 경로 | 용도 |
   |---|---|
   | `POST {root_url}/orlu/install` | 설치할 때 봇 토큰과 서명 비밀키를 받습니다 |
   | `POST {root_url}/orlu/uninstall` | 삭제할 때 알림을 받습니다 |
   | `POST {root_url}/orlu/events` | 이벤트를 받습니다 |
   | `POST {root_url}/orlu/commands` | 슬래시 명령어 실행을 받습니다 |

2. 매니페스트 JSON을 URL 하나로 열어 둡니다.
3. 시스템 관리자가 시스템 콘솔 > 연동 > 플러그인에서 매니페스트 URL로 설치합니다.
4. 사용자가 채널에서 `/invite @봇이름`으로 봇을 채널에 초대합니다. 봇이 들어간 채널의 이벤트만 플러그인에 갑니다.

## 매니페스트

```json
{
  "id": "com.example.github",
  "name": "GitHub",
  "version": "1.0.0",
  "description": "저장소 활동을 채널로 알려줍니다",
  "icon_url": "https://example.com/icon.png",
  "homepage_url": "https://example.com",
  "root_url": "https://github-plugin.example.com",
  "permissions": ["post_messages", "read_channel_events"],
  "slash_commands": [
    {"trigger": "github", "description": "GitHub 연동", "hint": "subscribe owner/repo", "autocomplete": true}
  ],
  "events": ["post_created", "bot_added_to_channel"],
  "settings": [
    {"key": "default_org", "type": "text", "label": "기본 GitHub 조직"},
    {"key": "notify_pushes", "type": "bool", "label": "푸시 알림", "default": false},
    {"key": "github_token", "type": "secret", "label": "GitHub 토큰"}
  ]
}
```

### 필드

| 필드 | 필수 | 규칙 |
|---|---|---|
| `id` | 예 | 역도메인 형식 (`^[a-z0-9]+(\.[a-z0-9-]+)+$`). 한 서버에 같은 `id`는 하나만 설치됩니다 |
| `name` | 예 | 설치 화면과 봇 표시 이름에 쓰입니다 |
| `version` | 예 | 비어 있지 않은 문자열 |
| `description` | 아니요 | |
| `icon_url`, `homepage_url` | 아니요 | `http` 또는 `https` 주소 |
| `root_url` | 예 | 플러그인 서버 주소. 아래 규칙 참고 |
| `permissions` | 아니요 | 아래 권한 표에 있는 값만 쓸 수 있습니다 |
| `slash_commands` | 아니요 | `trigger`는 영소문자, 숫자, `_`, `-` 1~64자이고 한 매니페스트 안에서 겹치면 안 됩니다 |
| `events` | 아니요 | 아래 이벤트 표에 있는 값만 쓸 수 있고, 권한이 필요한 이벤트는 그 권한도 `permissions`에 있어야 합니다 |
| `settings` | 아니요 | 팀별 설정 정의. [settings.md](settings.md) 참고 |

슬래시 명령어 항목의 `description`, `hint`는 자동완성에 보이고, `autocomplete`가 `true`일 때만 자동완성 목록에 나옵니다.

`root_url` 규칙:

- `https`만 허용합니다. 시스템 설정 `ServiceSettings.EnableDeveloper`가 켜져 있으면 `http`도 허용합니다.
- 끝에 `/`를 붙이지 않습니다. 쿼리(`?`), 프래그먼트(`#`), 사용자 정보(`user:pw@`)도 쓸 수 없습니다.
- orlu는 `root_url + "/orlu/events"`처럼 문자열을 이어 붙여 요청 주소를 만듭니다.

매니페스트 응답은 64KB까지만 읽습니다. 응답이 이보다 크거나 상태 코드가 200이 아니거나 JSON이 잘못되면 설치 화면에서 거부합니다. 트리거가 기본 명령어나 다른 플러그인의 트리거와 겹쳐도 거부합니다(예: `invite`).

### 권한과 이벤트

권한은 설치 화면에서 관리자에게 보여 주고, 어떤 이벤트를 구독할 수 있는지 정하는 데만 씁니다. REST API 호출 권한을 나누지는 않습니다. 플러그인 봇은 일반 봇 계정과 같은 권한으로 API를 호출합니다.

| 권한 | 의미 |
|---|---|
| `post_messages` | 봇이 들어간 채널에 메시지를 씁니다 (관리자 안내용) |
| `read_channel_events` | 봇이 들어간 채널의 메시지와 반응 이벤트를 받습니다 |
| `read_membership_events` | 봇이 들어간 채널의 입장과 퇴장 이벤트를 받습니다 |

| 이벤트 | 필요한 권한 |
|---|---|
| `post_created`, `reaction_added` | `read_channel_events` |
| `user_joined_channel`, `user_left_channel` | `read_membership_events` |
| `bot_added_to_channel` | 없음 |
| `settings_changed` | 없음. 매니페스트에 적지 않아도 항상 갑니다 |

봇이 속한 팀의 공개 채널은 봇이 들어가 있지 않아도 REST API로 읽을 수 있습니다. 이벤트는 봇이 들어간 채널 것만 가고, API로 읽는 것은 막지 못합니다. 노출 범위는 관리자가 봇을 넣는 팀으로 정해집니다.

## 로컬 개발

개발 서버에서는 `ServiceSettings.EnableDeveloper`를 켜면 `http://localhost:3000` 같은 주소를 `root_url`과 매니페스트 URL로 쓸 수 있습니다.

orlu가 내부망 주소로 나가는 요청은 기본으로 막혀 있습니다. 플러그인 서버가 로컬이나 사설망에 있으면 `ServiceSettings.AllowedUntrustedInternalConnections`에 그 호스트를 추가해야 매니페스트를 가져오고 이벤트를 보낼 수 있습니다.

## 설치와 관리

시스템 관리자만 설치하고 관리합니다. 설치 화면은 매니페스트를 미리 보여 주고, 관리자가 봇을 넣을 팀을 한 팀 이상 고르면 설치를 시작합니다.

설치하면 orlu가 다음을 만듭니다.

- 플러그인 레코드. 레코드 id는 매니페스트 `id`와 다른 값입니다. 요청 헤더 `X-Orlu-Plugin-Id`와 install 요청의 `plugin_id`에 이 레코드 id가 들어갑니다.
- 플러그인 봇 계정. 사용자 이름은 매니페스트 `id`의 `.`을 `-`로 바꾼 값입니다(`com-example-github`). 이미 쓰는 이름이면 `-2`, `-3`을 붙입니다. 표시 이름은 매니페스트 `name`입니다.
- 고른 팀마다 봇의 팀 멤버십.
- 봇 액세스 토큰과 서명 비밀키(32바이트 무작위, 16진수 문자열).

그다음 `POST {root_url}/orlu/install`로 이 값들을 보냅니다. 요청 본문과 확인 방법은 [requests.md](requests.md)에 있습니다.

### 상태

| 상태 | 화면 표시 | 의미 |
|---|---|---|
| `enabled` | 켜짐 | 정상입니다 |
| `disabled` | 꺼짐 | 관리자가 껐습니다. 이벤트와 명령어를 보내지 않습니다 |
| `connect_failed` | 설치됨, 연결 안 됨 | install 요청이 2xx로 끝나지 않았습니다 |
| `unresponsive` | 응답 없음 | 24시간 동안 이벤트를 받지 못했습니다 |

install 요청이 실패해도 설치를 되돌리지 않습니다. 봇과 레코드는 남고 상태만 `connect_failed`가 됩니다. 이 상태에서는 봇 토큰을 폐기해 두고, 이벤트와 명령어도 보내지 않습니다. 플러그인 서버를 띄운 뒤 관리자가 "다시 연결"을 누르면 install 요청을 다시 보냅니다.

### 관리자 동작

| 동작 | 결과 |
|---|---|
| 끄기 | 봇을 비활성화해 토큰을 막고, 쌓여 있던 이벤트를 버립니다 |
| 켜기 | 봇을 다시 활성화합니다. 꺼져 있던 동안의 이벤트는 보내지 않습니다. 마지막 install 요청이 실패한 플러그인은 봇에 토큰이 없으므로 `connect_failed`로 돌아옵니다. 이때는 다시 연결하세요 |
| 다시 연결 | 봇 토큰을 새로 발급해 install 요청을 다시 보냅니다. 이전 토큰은 폐기하고 서명 비밀키는 그대로입니다. 꺼진 플러그인은 먼저 켜야 합니다 |
| 매니페스트 새로고침 | 설치할 때 쓴 URL에서 매니페스트를 다시 가져옵니다 |
| 팀 추가와 제거 | 봇이 속한 팀을 바꿉니다. 팀에서 빼면 그 팀 모든 채널에서 봇이 나갑니다 |
| 삭제 | 끄고, `POST {root_url}/orlu/uninstall`을 한 번 보내고(실패해도 진행), 봇 토큰을 폐기하고, 레코드를 지웁니다. 봇이 쓴 메시지는 남습니다 |

삭제한 플러그인을 다시 설치하면 봇 계정을 새로 만듭니다. 이전 봇은 비활성화된 채 이름을 그대로 차지하므로 새 봇의 사용자 이름에는 보통 `-2` 같은 번호가 붙습니다. 이전 봇이 들어가 있던 채널에는 새 봇을 다시 넣어야 합니다.

매니페스트를 새로고침할 때 규칙은 다음과 같습니다.

- `id`가 바뀌면 거부합니다.
- 권한이나 이벤트가 늘었거나 `root_url`이 바뀌면 관리자가 다시 승인해야 적용됩니다. 승인하지 않으면 아무것도 바뀌지 않습니다.
- `root_url`을 바꾸면 새 주소는 서명 비밀키와 봇 토큰을 아직 받지 못한 상태입니다. 관리자가 "다시 연결"을 눌러야 새 주소로 install 요청이 갑니다.
- 설정 정의가 바뀌었을 때의 처리는 [settings.md](settings.md)에 있습니다.

새 팀이 생겨도 봇은 자동으로 들어가지 않습니다. 관리자가 플러그인 상세 화면에서 팀을 더합니다. 플러그인 슬래시 명령어는 봇이 속한 팀에서만 쓸 수 있습니다.
