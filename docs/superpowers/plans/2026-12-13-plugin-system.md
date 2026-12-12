# Orlu 플러그인 시스템 구현 계획 (orlu-server)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 외부 개발자가 HTTP 서버로 만든 플러그인을 시스템 관리자가 매니페스트 URL로 설치하고, 플러그인이 슬래시 명령, 이벤트, 버튼, 대화상자, 팀별 설정을 쓸 수 있게 한다.

**Architecture:** 플러그인 코드는 Orlu 밖에서 돈다. 서버는 플러그인 레코드와 전용 봇 계정을 만들고, 플러그인에 보내는 모든 요청에 HMAC 서명을 붙인다. 이벤트는 DB 큐(`OrluPluginDeliveries`)에 넣고 백그라운드 작업자가 재시도하며 보낸다. 웹앱에는 시스템 콘솔 플러그인 화면과 팀 설정 창 "플러그인" 탭을 추가한다.

**Tech Stack:** Go(server, Postgres 전용 마이그레이션, squirrel 기반 sqlstore), React/TypeScript(webapp, jest, react-intl).

**Spec:** `docs/superpowers/specs/2026-12-13-plugin-system-design.md` (실행자는 이 계획과 함께 반드시 읽는다)

**범위 밖:** GitHub 플러그인(`orlu-plugin-github` 저장소)은 이 계획이 끝난 뒤 별도 계획으로 만든다. 설계 문서 6장.

## Global Constraints

- 브랜치: `feat/orlu-plugin-system`. 커밋 메시지는 Conventional Commits, type/scope는 영어, 요약은 한국어(예: `feat(plugins): 플러그인 저장소 추가`).
- 테이블 이름: `OrluPlugins`, `OrluPluginSettings`, `OrluPluginDeliveries`, `OrluPluginDialogs`.
- REST 경로 접두사: `/api/v4/orlu-plugins` (예전 `/plugins`와 섞지 않는다).
- 플러그인이 받는 고정 경로: `{root_url}/orlu/install`, `/orlu/uninstall`, `/orlu/events`, `/orlu/commands`.
- 서명 헤더: `X-Orlu-Plugin-Id`, `X-Orlu-Request-Timestamp`(유닉스 초), `X-Orlu-Signature` = `v1=` + hex(HMAC-SHA256(secret, "v1:{timestamp}:{body}")). install 요청에는 서명을 붙이지 않는다.
- 외부 HTTP는 `a.Srv().outgoingWebhookClient`만 쓰고, 호출마다 `OutgoingIntegrationRequestsTimeout`으로 context deadline을 건다.
- `root_url`과 매니페스트 URL은 `https`만 허용한다. `ServiceSettings.EnableDeveloper`가 켜져 있으면 `http`도 허용한다.
- 재시도 간격: 10초, 1분, 5분, 30분, 2시간(총 5회). 성공/실패한 전송 행은 7일 뒤 삭제. 24시간 연속 실패면 상태를 `unresponsive`로 바꾸고 시스템 관리자들에게 시스템 봇 DM. 자동으로 끄지 않는다.
- 봇 `OwnerId` = 매니페스트 id. `GetOrCreateSystemOwnedBot`은 쓰지 않는다.
- 서명 비밀키와 `secret` 설정값은 API 응답(설치 콜백, `/me/settings` 제외)과 로그에 내보내지 않는다.
- 서버 문자열을 추가하면 `server/i18n/en.json`에 `description`과 함께 넣고 `make i18n-extract`를 돌린다. 웹앱 문자열은 `npm run i18n-extract`를 돌리고 `docs/korean-translation-guide.md`에 따라 한국어 번역도 넣는다.
- `go mod tidy` 금지, `make modules-tidy`만 쓴다. 저장소 인터페이스를 바꾸면 `make store-layers store-mocks`를 돌린다. 마이그레이션을 추가하면 `make migrations-extract`를 돌린다.
- 서버 테스트 전에 `cd server && make start-docker`로 DB를 띄운다.

## Review Focus

1. **설치 중 플러그인 서버가 꺼져 있음**: 설치는 성공하고 상태가 `connect_failed`가 된다. 봇과 레코드는 남고 "다시 연결"로 복구된다. → Task 4 테스트 `TestInstallOrluPluginCallbackFails`.
2. **매니페스트 URL이 내부망 주소이거나 거대한 응답이거나 잘못된 JSON**: 400으로 거부하고 아무것도 만들지 않는다. 응답은 64KB까지만 읽는다. → Task 3 테스트 `TestFetchOrluPluginManifestRejects`.
3. **플러그인 봇 자신의 글**: `post_created` 이벤트를 만들지 않는다(무한 반복 방지). → Task 5 테스트 `TestOrluPluginEventsSkipOwnPosts`.
4. **기본 명령이나 다른 플러그인과 트리거가 겹침**(예: `invite`): 설치와 새로고침을 거부한다. → Task 4 테스트 `TestInstallOrluPluginTriggerConflict`.
5. **전송 대기 중에 플러그인을 끄거나 지움**: 쌓인 이벤트를 보내지 않고 지운다. → Task 5 테스트 `TestOrluPluginDeliveriesDroppedOnDisable`.

---

### Task 1: 모델과 서명 함수

**Files:**
- Create: `server/public/model/orlu_plugin.go`
- Test: `server/public/model/orlu_plugin_test.go`

**Interfaces:**
- Produces:
  - `type OrluPluginManifest struct { Id, Name, Version, Description, IconURL, HomepageURL, RootURL string; Permissions []string; SlashCommands []OrluPluginCommand; Events []string; Settings []OrluPluginSettingDef }` (JSON 키는 설계 5.1의 snake_case)
  - `type OrluPluginCommand struct { Trigger, Description, Hint string; Autocomplete bool }`
  - `type OrluPluginSettingDef struct { Key, Type, Label, HelpText string; Default any; Options []OrluPluginSettingOption }`, `type OrluPluginSettingOption struct { Value, Label string }`
  - `func (m *OrluPluginManifest) IsValid(allowHTTP bool) *AppError`
  - `func (d *OrluPluginSettingDef) ValidateValue(v string) error` (bool은 `"true"`/`"false"`, select는 options 안의 값)
  - `func (m *OrluPluginManifest) ExpandsAccess(newer *OrluPluginManifest) bool` (권한이나 이벤트가 늘었으면 true)
  - `type OrluPlugin struct { Id, ManifestId string; Manifest OrluPluginManifest; Status string; Secret string; BotUserId, CreatorId string; CreateAt, UpdateAt, FailingSince int64 }` 와 `func (p *OrluPlugin) Sanitize()` (Secret 비움)
  - 상태 상수 `OrluPluginStatusEnabled = "enabled"`, `...Disabled = "disabled"`, `...ConnectFailed = "connect_failed"`, `...Unresponsive = "unresponsive"`
  - 이벤트 상수 `OrluPluginEventPostCreated = "post_created"`, `...ReactionAdded = "reaction_added"`, `...UserJoinedChannel = "user_joined_channel"`, `...UserLeftChannel = "user_left_channel"`, `...BotAddedToChannel = "bot_added_to_channel"`, `...SettingsChanged = "settings_changed"`
  - 권한 상수 `OrluPluginPermPostMessages = "post_messages"`, `...ReadChannelEvents = "read_channel_events"`, `...ReadMembershipEvents = "read_membership_events"`, `var OrluPluginEventPermission = map[string]string{...}` (설계 5.5 표. 빈 문자열이면 권한 불필요)
  - `type OrluPluginEvent struct { Id, Type string; CreatedAt int64; TeamId, ChannelId, UserId string; Data map[string]any }`
  - `type OrluPluginDelivery struct { Id, PluginId, Payload string; Attempts int; NextAttemptAt int64; Status string; CreateAt, UpdateAt int64 }`, 상태 `"pending"`, `"delivered"`, `"failed"`
  - `var OrluPluginRetrySchedule = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}`
  - `type OrluPluginDialog struct { Id, PluginId, URL string; ExpireAt int64 }`, `const OrluPluginDialogURLPrefix = "orlu-plugin-dialog://"`
  - `func SignOrluPluginRequest(secret string, timestamp int64, body []byte) string`
  - `type OrluPluginInstallPayload struct { PluginId, BotUserId, BotAccessToken, Secret, ServerURL string }`

- [ ] **Step 1: 실패하는 테스트 작성**

`TestOrluPluginManifestIsValid` (표 기반):
- 유효한 매니페스트(설계 5.1 예시) → nil
- `Id`가 역도메인 형식이 아님(`"github"`) → 에러
- `RootURL`이 `http://`이고 `allowHTTP=false` → 에러, `true` → nil
- 트리거가 비었거나 공백·슬래시 포함 → 에러, 같은 트리거 두 번 → 에러
- `Events`에 `post_created`가 있는데 `Permissions`에 `read_channel_events` 없음 → 에러
- 알 수 없는 이벤트·권한·설정 type → 에러, 설정 key 중복 → 에러, `select`인데 options 없음 → 에러

`TestOrluPluginSettingDefValidateValue`: bool `"yes"` → 에러, select 목록 밖 값 → 에러, text 아무 값 → nil.

`TestOrluPluginManifestExpandsAccess`: 권한 추가 → true, 이벤트 추가 → true, 명령만 바뀜 → false.

`TestSignOrluPluginRequest`: `SignOrluPluginRequest("secret", 1765600000, []byte("{}"))`가 `"v1="`로 시작하고, 같은 입력이면 같은 값, body 한 글자가 바뀌면 다른 값. 기대값은 테스트 안에서 `crypto/hmac`으로 직접 계산해 비교한다.

- [ ] **Step 2: 실패 확인** — `cd server/public && go test ./model -run 'TestOrluPlugin|TestSignOrluPlugin' -count=1` → FAIL(undefined)
- [ ] **Step 3: 구현** — 위 타입과 함수. `IsValid`의 id 정규식은 `^[a-z0-9]+(\.[a-z0-9-]+)+$`, 트리거는 `^[a-z0-9_-]{1,64}$`.
- [ ] **Step 4: 통과 확인** — 같은 명령 → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 모델과 요청 서명 추가`

### Task 2: 마이그레이션과 저장소

**Files:**
- Create: `server/channels/db/migrations/postgres/000256_create_orlu_plugins.up.sql`, `.down.sql`
- Create: `server/channels/store/sqlstore/orlu_plugin_store.go`
- Modify: `server/channels/store/store.go` (`OrluPlugin() OrluPluginStore` 추가), `server/channels/store/sqlstore/store.go`
- Regenerate: `make store-layers store-mocks migrations-extract`
- Test: `server/channels/store/sqlstore/orlu_plugin_store_test.go` (`huddle_store_test.go`처럼 `openDeletionJobStore(t, deletionJobTestDB(t))` 사용)

**Interfaces:**
- Consumes: Task 1 타입
- Produces (모든 메서드 첫 인자는 `rctx request.CTX`):
  ```go
  type OrluPluginStore interface {
      Save(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, error)
      Update(rctx request.CTX, p *model.OrluPlugin) (*model.OrluPlugin, error)
      Get(rctx request.CTX, id string) (*model.OrluPlugin, error)
      GetByManifestId(rctx request.CTX, manifestID string) (*model.OrluPlugin, error)
      GetByBotUserId(rctx request.CTX, botUserID string) (*model.OrluPlugin, error)
      GetAll(rctx request.CTX) ([]*model.OrluPlugin, error)
      Delete(rctx request.CTX, id string) error // 설정, 전송, 대화상자 행도 함께 삭제
      GetSettings(rctx request.CTX, pluginID, teamID string) (map[string]string, error) // teamID "" = 서버 기본값
      SetSettings(rctx request.CTX, pluginID, teamID string, set map[string]string, remove []string) error
      EnqueueDeliveries(rctx request.CTX, ds []*model.OrluPluginDelivery) error
      ClaimDueDeliveries(rctx request.CTX, now int64, limit int, leaseMs int64) ([]*model.OrluPluginDelivery, error)
      MarkDelivered(rctx request.CTX, id string, now int64) error
      ScheduleRetry(rctx request.CTX, id string, attempts int, nextAt int64) error
      MarkFailed(rctx request.CTX, id string, now int64) error
      DeletePendingDeliveries(rctx request.CTX, pluginID string) error
      CleanupDeliveries(rctx request.CTX, before int64) (int64, error)
      CountDeliveries(rctx request.CTX, pluginID string, since int64) (delivered int64, failed int64, err error)
      SaveDialog(rctx request.CTX, d *model.OrluPluginDialog) error
      GetDialog(rctx request.CTX, id string, now int64) (*model.OrluPluginDialog, error) // 만료되면 store.ErrNotFound
  }
  ```
  없으면 `store.NewErrNotFound`, `ManifestId` 중복 저장은 `store.ErrConflict`.

- [ ] **Step 1: 마이그레이션 작성.** `OrluPlugins(Id PK, ManifestId UNIQUE, Manifest jsonb, Status, Secret, BotUserId UNIQUE, CreatorId, CreateAt, UpdateAt, FailingSince bigint default 0)`, `OrluPluginSettings(PluginId, TeamId default '', Key, Value text, PK(PluginId, TeamId, Key))`, `OrluPluginDeliveries(Id PK, PluginId, Payload jsonb, Attempts int, NextAttemptAt bigint, Status, CreateAt, UpdateAt)` + 부분 인덱스 `(NextAttemptAt) WHERE Status='pending'`, `OrluPluginDialogs(Id PK, PluginId, URL, ExpireAt)`. down은 네 테이블 DROP. `000254_create_huddles.up.sql` 형식을 따른다.
- [ ] **Step 2: 실패하는 테스트 작성.** `TestOrluPluginStore` 하위 테스트:
  - Save→Get→GetByManifestId→GetByBotUserId 왕복, 같은 ManifestId 두 번 Save → `ErrConflict`
  - SetSettings로 서버 기본값과 팀 값을 따로 저장하고 GetSettings가 각자 돌려줌, `remove`로 지운 키는 사라짐
  - Enqueue 3건(NextAttemptAt: 과거, 과거, 미래) → `ClaimDueDeliveries(now, 10, 30000)`가 2건, 곧바로 다시 부르면 0건(lease로 NextAttemptAt이 밀림)
  - MarkDelivered/MarkFailed 후 `CountDeliveries`가 (1, 1)
  - `DeletePendingDeliveries` 후 pending 0건, `CleanupDeliveries(before)`는 delivered/failed만 지움
  - `GetDialog`는 만료 전 값, 만료 뒤 `ErrNotFound`
  - `Delete`가 설정·전송·대화상자 행까지 지움
- [ ] **Step 3: 실패 확인** — `cd server && go test ./channels/store/sqlstore -run TestOrluPluginStore -count=1` → FAIL
- [ ] **Step 4: 구현.** `ClaimDueDeliveries`는 트랜잭션 안에서 `SELECT ... WHERE Status='pending' AND NextAttemptAt <= now ORDER BY NextAttemptAt LIMIT limit FOR UPDATE SKIP LOCKED` 후 같은 행의 `NextAttemptAt = now + leaseMs`로 갱신해서 돌려준다. `Manifest`는 jsonb로 직렬화.
- [ ] **Step 5: 생성 파일 갱신** — `cd server && make store-layers store-mocks migrations-extract`
- [ ] **Step 6: 통과 확인** — Step 3 명령 → PASS
- [ ] **Step 7: 커밋** — `feat(plugins): 플러그인 테이블과 저장소 추가`

### Task 3: 플러그인 HTTP 요청과 매니페스트 가져오기

**Files:**
- Create: `server/channels/app/orlu_plugin_http.go`
- Test: `server/channels/app/orlu_plugin_http_test.go`

**Interfaces:**
- Consumes: `model.SignOrluPluginRequest`, `model.OrluPluginManifest.IsValid`
- Produces:
  - `func (a *App) fetchOrluPluginManifest(rctx request.CTX, manifestURL string) (*model.OrluPluginManifest, *model.AppError)`
  - `func (a *App) doOrluPluginRequest(rctx request.CTX, p *model.OrluPlugin, url string, body []byte, sign bool) (*http.Response, error)` (호출자가 Body를 닫는다)
  - `func (a *App) orluPluginAllowHTTP() bool` (`*Config().ServiceSettings.EnableDeveloper`)

- [ ] **Step 1: 실패하는 테스트 작성** (`httptest.NewServer` 사용, 테스트에서는 `AllowedUntrustedInternalConnections`에 `127.0.0.1` 추가, `EnableDeveloper=true`):
  - `TestDoOrluPluginRequestSigns`: 받은 요청의 세 헤더가 있고, `X-Orlu-Signature`가 같은 secret/timestamp/body로 계산한 값과 같다. `sign=false`면 서명 헤더가 없다.
  - `TestDoOrluPluginRequestTimeout`: `OutgoingIntegrationRequestsTimeout=1`, 서버가 2초 대기 → 에러.
  - `TestFetchOrluPluginManifestRejects`(Review Focus 2): ① `AllowedUntrustedInternalConnections`를 비운 상태의 127.0.0.1 URL → 에러 ② 64KB를 넘는 응답 → 에러 ③ JSON 아님 → 에러 ④ `IsValid` 실패 매니페스트 → 에러 ⑤ `EnableDeveloper=false`일 때 `http://` URL → 에러.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run 'TestDoOrluPluginRequest|TestFetchOrluPluginManifest' -count=1` → FAIL
- [ ] **Step 3: 구현.** 응답은 `io.LimitReader(body, 64*1024+1)`로 읽고 넘으면 에러. 타임아웃은 `doOutgoingWebhookRequest`(`webhook.go`)와 같은 방식.
- [ ] **Step 4: 통과 확인** → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 서명된 플러그인 요청과 매니페스트 가져오기 추가`

### Task 4: 설치, 켜기/끄기, 삭제, 새로고침, 팀 지정

**Files:**
- Create: `server/channels/app/orlu_plugin.go`
- Modify: `server/i18n/en.json`
- Test: `server/channels/app/orlu_plugin_test.go`

**Interfaces:**
- Consumes: Task 2 저장소, Task 3 함수
- Produces:
  - `func (a *App) PreviewOrluPlugin(rctx request.CTX, manifestURL string) (*model.OrluPluginManifest, *model.AppError)` (가져오기 + 트리거 충돌 검사)
  - `func (a *App) InstallOrluPlugin(rctx request.CTX, manifestURL string, teamIDs []string, creatorID string) (*model.OrluPlugin, *model.AppError)`
  - `func (a *App) GetOrluPlugin(rctx request.CTX, id string) (*model.OrluPlugin, *model.AppError)`, `GetOrluPlugins(rctx) ([]*model.OrluPlugin, *model.AppError)`
  - `func (a *App) GetOrluPluginForBot(rctx request.CTX, botUserID string) (*model.OrluPlugin, *model.AppError)` (없으면 nil, nil)
  - `func (a *App) EnableOrluPlugin(rctx, id string) (*model.OrluPlugin, *model.AppError)`, `DisableOrluPlugin(...)`
  - `func (a *App) ReconnectOrluPlugin(rctx, id string) (*model.OrluPlugin, *model.AppError)`
  - `func (a *App) RefreshOrluPlugin(rctx request.CTX, id string, approved bool) (*model.OrluPlugin, *model.OrluPluginManifest, *model.AppError)` (권한·이벤트가 늘었고 `approved=false`면 새 매니페스트와 409 `app.orlu_plugin.refresh.needs_approval`)
  - `func (a *App) DeleteOrluPlugin(rctx request.CTX, id string) *model.AppError`
  - `func (a *App) GetOrluPluginTeamIDs(rctx request.CTX, id string) ([]string, *model.AppError)` (봇의 팀 멤버십에서 읽음)
  - `func (a *App) SetOrluPluginTeams(rctx request.CTX, id string, teamIDs []string) *model.AppError` (빈 목록이면 400)
  - `func (a *App) orluPluginCommandTriggerTaken(rctx request.CTX, trigger, exceptPluginID string) bool`

- [ ] **Step 1: 실패하는 테스트 작성** (플러그인 역할을 하는 `httptest` 서버가 매니페스트와 `/orlu/install` 응답):
  - `TestInstallOrluPlugin`: 설치 후 상태 `enabled`, 봇 `OwnerId == manifest.Id`, 봇이 지정한 팀에만 속함, install 요청 본문의 `BotAccessToken`으로 `GET /users/me`가 되는 토큰이 발급됨, install 요청에는 `X-Orlu-Signature` 없음.
  - `TestInstallOrluPluginCallbackFails`(Review Focus 1): install 경로가 500 → 설치는 성공, 상태 `connect_failed`. 그 뒤 서버를 정상으로 바꾸고 `ReconnectOrluPlugin` → `enabled`.
  - `TestInstallOrluPluginTriggerConflict`(Review Focus 4): 트리거 `invite` → 에러, 다른 플러그인이 쓰는 트리거 → 에러. 아무것도 만들지 않음.
  - `TestInstallOrluPluginDuplicate`: 같은 매니페스트 id 두 번 → 에러.
  - `TestDisableEnableOrluPlugin`: 끄면 봇 비활성(`DeleteAt != 0`), 켜면 복구.
  - `TestDeleteOrluPlugin`: `/orlu/uninstall`이 한 번 호출되고(실패해도 진행), 레코드 삭제, 봇 비활성, 봇 토큰 폐기.
  - `TestRefreshOrluPlugin`: 권한이 늘어난 매니페스트 → `approved=false`면 409, `true`면 반영. 명령만 바뀌면 바로 반영.
  - `TestSetOrluPluginTeams`: [A,B] → [B,C]로 바꾸면 봇이 A에서 빠지고 C에 들어감. 빈 목록 → 400.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run 'TestInstallOrluPlugin|TestDisableEnableOrluPlugin|TestDeleteOrluPlugin|TestRefreshOrluPlugin|TestSetOrluPluginTeams' -count=1` → FAIL
- [ ] **Step 3: 구현.** 봇 username은 매니페스트 id의 `.`을 `-`로 바꾼 값(겹치면 숫자 접미사), `CreateBot`으로 만든다. 토큰은 `CreateUserAccessToken`. 기본 명령 트리거 목록은 `ListAutocompleteCommands`가 쓰는 내장 명령 등록부에서 가져온다. 팀 추가/제거는 `AddTeamMember`/`RemoveUserFromTeam`. 끄기/삭제 때 `DeletePendingDeliveries`를 부른다.
- [ ] **Step 4: 통과 확인** → PASS. `make i18n-extract`.
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 설치와 관리 로직 추가`

### Task 5: 이벤트 큐와 전송 작업자

**Files:**
- Create: `server/channels/app/orlu_plugin_events.go`
- Modify: `server/channels/app/post.go`(`handleWebhookEvents` 호출 옆), `reaction.go`(`SaveReactionForPost`), `channel.go`(`AddChannelMember`, 채널 퇴장 처리), `server.go`(`runJobs`에 `runOrluPluginDeliveryWorker(s)`)
- Test: `server/channels/app/orlu_plugin_events_test.go`

**Interfaces:**
- Consumes: Task 2 저장소, Task 3 `doOrluPluginRequest`, Task 4 `GetOrluPlugins`
- Produces:
  - `func (a *App) emitOrluPluginEvent(rctx request.CTX, ev *model.OrluPluginEvent)` (비동기: `a.Srv().Go` 안에서 구독자 판단과 큐 삽입. `settings_changed`는 채널 없이 해당 플러그인에만)
  - `func (a *App) emitOrluPluginSettingsChanged(rctx request.CTX, pluginID, teamID string, keys []string)`
  - `func (a *App) processOrluPluginDeliveries(rctx request.CTX, now int64) int` (보낸 건수)
  - `func runOrluPluginDeliveryWorker(s *Server)` (`runHuddleSweeper` 형식, 5초 주기, 하루 한 번 `CleanupDeliveries(now-7d)`)

- [ ] **Step 1: 실패하는 테스트 작성** (테스트에서 `emitOrluPluginEvent`의 비동기 부분은 동기 호출 가능한 내부 함수 `enqueueOrluPluginEvent`로 검증):
  - `TestOrluPluginEventsMembership`: 봇이 들어간 채널의 새 글 → 큐 1건, 봇이 없는 채널 → 0건.
  - `TestOrluPluginEventsPermission`: `read_channel_events` 없는 플러그인은 `post_created`를 못 받음. `bot_added_to_channel`은 권한 없이 받음.
  - `TestOrluPluginEventsSkipOwnPosts`(Review Focus 3): 봇 자신의 글 → 0건.
  - `TestProcessOrluPluginDeliveries`: 플러그인 서버가 200 → delivered. 500 → `Attempts=1`, `NextAttemptAt = now + 10s`. 5회 실패 → failed. 본문 서명 검증 통과, 본문의 `id`가 매번 같음.
  - `TestOrluPluginDeliveriesDroppedOnDisable`(Review Focus 5): 큐에 쌓인 상태로 `DisableOrluPlugin` → 처리해도 요청 0회.
  - `TestOrluPluginUnresponsive`: `FailingSince`가 24시간 이전인 플러그인이 또 실패 → 상태 `unresponsive`, 시스템 관리자에게 DM 1건. 그 뒤 성공 → `FailingSince=0`, 상태 `enabled`.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run 'TestOrluPluginEvents|TestProcessOrluPluginDeliveries|TestOrluPluginDeliveriesDropped|TestOrluPluginUnresponsive' -count=1` → FAIL
- [ ] **Step 3: 구현.** 이벤트 `Data`는 `post_created`면 `{"post": post}`(기존 REST Post 형식), 반응이면 `{"reaction": reaction}`, 멤버십이면 `{"user_id": ...}`. 구독자 판단은 상태 `enabled`/`unresponsive`, 구독 이벤트, 권한, 봇 채널 멤버십. 기존 동작을 막지 않도록 연결 지점에서는 `emitOrluPluginEvent`만 부르고 에러를 무시한다.
- [ ] **Step 4: 통과 확인** → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 이벤트 큐와 재시도 전송 추가`

### Task 6: 슬래시 명령 라우팅

**Files:**
- Create: `server/channels/app/orlu_plugin_commands.go`
- Modify: `server/channels/app/command.go` (`ExecuteCommand`에서 `tryExecuteCustomCommand`보다 먼저 플러그인 명령 시도, `ListAutocompleteCommands`에 플러그인 명령 추가)
- Test: `server/channels/app/orlu_plugin_commands_test.go`

**Interfaces:**
- Consumes: Task 3, Task 4 (`GetOrluPluginTeamIDs`)
- Produces:
  - `func (a *App) tryExecuteOrluPluginCommand(rctx request.CTX, args *model.CommandArgs, trigger, message string) (*model.Command, *model.CommandResponse, *model.AppError)` (해당 플러그인이 없으면 `nil, nil, nil`)
  - `func (a *App) orluPluginAutocompleteCommands(rctx request.CTX, teamID string) []*model.Command`

- [ ] **Step 1: 실패하는 테스트 작성:**
  - `TestOrluPluginCommandRouting`: `/github list` 실행 → 플러그인의 `/orlu/commands`가 서명된 JSON(command, text, user_id, channel_id, team_id, trigger_id, `bot_in_channel`)을 받음. `in_channel` 응답 글의 `UserId`가 플러그인 봇.
  - `TestOrluPluginCommandBotNotInChannel`: 봇이 없는 채널 → 요청 본문 `bot_in_channel=false`, `in_channel` 응답이 임시 메시지로 바뀜(채널에 글이 생기지 않음).
  - `TestOrluPluginCommandOtherTeam`: 봇이 속하지 않은 팀에서 실행 → 플러그인 요청 0회, "이 팀에는 설치되지 않은 플러그인입니다" 임시 메시지. 자동완성 목록에도 없음.
  - `TestOrluPluginCommandDisabled`: 꺼진 플러그인 명령은 알 수 없는 명령과 같은 결과.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run TestOrluPluginCommand -count=1` → FAIL
- [ ] **Step 3: 구현.** 응답 처리는 기존 `HandleCommandResponse`를 재사용하되, 글 작성자를 봇으로 바꾸는 부분만 `prepareCommandResponsePost`에 조건을 더한다. 대기 시간은 `OutgoingIntegrationRequestsTimeout`.
- [ ] **Step 4: 통과 확인** → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 슬래시 명령 라우팅 추가`

### Task 7: 버튼과 대화상자 서명

**Files:**
- Modify: `server/channels/app/integration_action.go` (`DoPostActionWithCookie`/`DoActionRequest`, `OpenInteractiveDialog`, `SubmitInteractiveDialog`, `LookupInteractiveDialog`, `ExecuteDialogAction`)
- Test: `server/channels/app/orlu_plugin_actions_test.go`

**Interfaces:**
- Consumes: Task 2 `SaveDialog`/`GetDialog`, Task 3 `doOrluPluginRequest`, Task 4 `GetOrluPluginForBot`
- Produces:
  - `func (a *App) orluPluginForAction(rctx request.CTX, postAuthorID, url string) *model.OrluPlugin` (작성자가 플러그인 봇이고 URL이 그 `root_url`로 시작할 때만)
  - `func (a *App) resolveOrluPluginDialogURL(rctx request.CTX, url string) (realURL string, p *model.OrluPlugin, appErr *model.AppError)` (접두사 없으면 그대로 돌려줌)

- [ ] **Step 1: 실패하는 테스트 작성:**
  - `TestOrluPluginButtonSigned`: 플러그인 봇이 쓴 글의 버튼 클릭 → 플러그인이 서명된 요청을 받음.
  - `TestOrluPluginButtonFromUserNotSigned`: 일반 사용자가 같은 URL로 만든 버튼 → 서명 헤더 없음.
  - `TestOrluPluginDialogRoundTrip`: 플러그인 봇 세션으로 대화상자 열기 → 클라이언트로 가는 URL이 `orlu-plugin-dialog://`로 시작. 그 URL로 제출 → 실제 URL로 서명된 요청.
  - `TestOrluPluginDialogForgedURL`: 사용자가 플러그인 `root_url`을 직접 넣어 제출 → 서명 없음. 없는/만료된 `orlu-plugin-dialog://` id → 400.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run 'TestOrluPluginButton|TestOrluPluginDialog' -count=1` → FAIL
- [ ] **Step 3: 구현.** 대화상자 기록 유효기간은 30분. 열 때 세션 사용자는 `rctx.Session().UserId`.
- [ ] **Step 4: 통과 확인** → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 버튼과 대화상자 요청 서명`

### Task 8: 팀별 설정 로직

**Files:**
- Create: `server/channels/app/orlu_plugin_settings.go`
- Test: `server/channels/app/orlu_plugin_settings_test.go`

**Interfaces:**
- Consumes: Task 2 `GetSettings`/`SetSettings`, Task 5 `emitOrluPluginSettingsChanged`
- Produces:
  - `func (a *App) GetOrluPluginSettingsView(rctx request.CTX, pluginID, teamID string) (map[string]any, *model.AppError)` (그 단계에 저장된 값만, 상속값 미포함. secret은 `{"configured": true}`로 가림)
  - `func (a *App) UpdateOrluPluginSettings(rctx request.CTX, pluginID, teamID string, patch map[string]*string) *model.AppError` (키 있음+값 = 저장, 키 있음+nil 또는 빈 secret = 삭제, 키 없음 = 유지. 매니페스트로 검증)
  - `func (a *App) GetEffectiveOrluPluginSettings(rctx request.CTX, pluginID, teamID string) (map[string]string, *model.AppError)` (팀 → 서버 기본 → 매니페스트 default, secret 평문 포함, 매니페스트에 없는 키 제외)

- [ ] **Step 1: 실패하는 테스트 작성:**
  - `TestOrluPluginSettingsLayers`: default만 → default, 서버 기본값 저장 → 서버 값, 팀 값 저장 → 팀 값, 팀 값 삭제 → 서버 값.
  - `TestOrluPluginSettingsSecretMasked`: secret 저장 후 View는 `{"configured": true}`, Effective는 평문.
  - `TestOrluPluginSettingsValidation`: bool에 `"yes"` → 400, 매니페스트에 없는 키 → 400.
  - `TestOrluPluginSettingsChangedEvent`: 팀 값 변경 → 그 플러그인 큐에 `settings_changed` 1건, 본문에 `team_id`와 키 목록만 있고 값은 없음.
  - `TestOrluPluginSettingsRemovedKeyHidden`: 매니페스트 새로고침으로 사라진 키는 View와 Effective 모두에서 빠지지만 DB 행은 남음.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/app -run TestOrluPluginSettings -count=1` → FAIL
- [ ] **Step 3: 구현**
- [ ] **Step 4: 통과 확인** → PASS
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 팀별 설정 추가`

### Task 9: REST API

**Files:**
- Create: `server/channels/api4/orlu_plugin.go`
- Modify: `server/channels/api4/api.go` (`api.InitOrluPlugins()`)
- Test: `server/channels/api4/orlu_plugin_test.go` (`Setup(t).InitBasic(t)`)

**Interfaces:**
- Consumes: Task 4, Task 8
- Produces (설계 5.9, 5.11):

| 메서드, 경로 | 권한 | app 함수 |
|---|---|---|
| `POST /orlu-plugins/preview` `{manifest_url}` | 시스템 관리자 | `PreviewOrluPlugin` |
| `POST /orlu-plugins` `{manifest_url, team_ids}` | 시스템 관리자 | `InstallOrluPlugin` |
| `GET /orlu-plugins`, `GET /orlu-plugins/{id}` | 시스템 관리자 | `GetOrluPlugins`, `GetOrluPlugin` (+`team_ids`, 24시간 `delivered`/`failed` 수) |
| `POST /orlu-plugins/{id}/enable`, `/disable`, `/reconnect` | 시스템 관리자 | 각 함수 |
| `POST /orlu-plugins/{id}/refresh?approve=true` | 시스템 관리자 | `RefreshOrluPlugin` |
| `DELETE /orlu-plugins/{id}` | 시스템 관리자 | `DeleteOrluPlugin` |
| `PUT /orlu-plugins/{id}/teams` `{team_ids}` | 시스템 관리자 | `SetOrluPluginTeams` |
| `GET/PUT /orlu-plugins/{id}/settings` | 시스템 관리자 | `GetOrluPluginSettingsView`/`UpdateOrluPluginSettings` (teamID "") |
| `GET/PUT /orlu-plugins/{id}/settings/teams/{team_id}` | 시스템 관리자 또는 그 팀 `PermissionManageTeam` (봇이 그 팀에 있어야 함) | 같은 함수 |
| `GET /teams/{team_id}/orlu-plugins` | 그 팀 `PermissionManageTeam` | 봇이 그 팀에 있는 플러그인 목록(이름, 아이콘, 설정 정의만) |
| `GET /orlu-plugins/me/settings?team_id=` | 세션 사용자가 플러그인 봇 | `GetEffectiveOrluPluginSettings` (봇이 그 팀에 없으면 403) |

시스템 관리자 권한은 `PermissionManageSystem`. 모든 응답의 `OrluPlugin`은 `Sanitize()`.

- [ ] **Step 1: 실패하는 테스트 작성** `TestOrluPluginAPI` 하위 테스트: 일반 사용자의 설치 → 403, 관리자 설치 → 201이고 응답에 secret 없음, 팀 관리자가 자기 팀 설정 PUT → 200, 다른 팀 → 403, 팀 관리자가 enable/disable/delete → 403, 봇 토큰으로 `/me/settings?team_id=소속팀` → 200(secret 평문), 소속 아닌 팀 → 403, 일반 사용자 토큰으로 `/me/settings` → 403.
- [ ] **Step 2: 실패 확인** — `cd server && go test ./channels/api4 -run TestOrluPluginAPI -count=1` → FAIL
- [ ] **Step 3: 구현** (`huddle.go`의 라우트 등록 형식을 따른다. `/me/settings` 라우트는 `/{id}`보다 먼저 등록)
- [ ] **Step 4: 통과 확인** → PASS. `make i18n-extract`.
- [ ] **Step 5: 커밋** — `feat(plugins): 플러그인 관리 REST API 추가`

### Task 10: 웹앱 타입, 클라이언트, 시스템 콘솔 화면

**Files:**
- Create: `webapp/platform/types/src/orlu_plugins.ts`
- Modify: `webapp/platform/client/src/client4.ts` (Task 9 API마다 메서드 하나)
- Create: `webapp/channels/src/components/admin_console/orlu_plugins/` (`orlu_plugin_list.tsx`, `orlu_plugin_install_modal.tsx`, `orlu_plugin_detail.tsx`, `orlu_plugin_settings_form.tsx`, 각 `.test.tsx`)
- Modify: `webapp/channels/src/components/admin_console/admin_definition.tsx` (`integrations` 섹션에 `integrations/orlu_plugins` 페이지와 상세 페이지 `integrations/orlu_plugins/:plugin_id`, `component:` 방식)

**Interfaces:**
- Produces:
  - 타입 `OrluPluginManifest`, `OrluPluginSettingDef`, `OrluPlugin`(+`team_ids`, `delivered_24h`, `failed_24h`), `OrluPluginSettingsView = Record<string, string | boolean | {configured: boolean}>`
  - `Client4.previewOrluPlugin(manifestUrl)`, `installOrluPlugin(manifestUrl, teamIds)`, `getOrluPlugins()`, `getOrluPlugin(id)`, `enableOrluPlugin(id)`, `disableOrluPlugin(id)`, `reconnectOrluPlugin(id)`, `refreshOrluPlugin(id, approve)`, `deleteOrluPlugin(id)`, `setOrluPluginTeams(id, teamIds)`, `getOrluPluginSettings(id, teamId?)`, `updateOrluPluginSettings(id, patch, teamId?)`, `getTeamOrluPlugins(teamId)`
  - `OrluPluginSettingsForm` 컴포넌트 props: `{defs: OrluPluginSettingDef[]; values: OrluPluginSettingsView; inheritedHint?: boolean; onSave: (patch: Record<string, string | null>) => Promise<void>}` (Task 11이 재사용)

- [ ] **Step 1: 실패하는 테스트 작성:**
  - `orlu_plugin_install_modal.test.tsx`: URL 입력 → 미리보기에 이름, 권한, 명령, 이벤트 표시 → 팀을 하나도 고르지 않으면 설치 버튼 비활성 → 팀 선택 후 설치 시 `installOrluPlugin(url, [teamId])` 호출.
  - `orlu_plugin_list.test.tsx`: 상태 네 가지가 각각 다른 라벨로 보이고 24시간 성공/실패 수가 보임.
  - `orlu_plugin_detail.test.tsx`: 새로고침 응답이 409면 늘어난 권한을 보여주고 다시 승인하면 `refreshOrluPlugin(id, true)`. 삭제는 확인 창을 거침.
  - `orlu_plugin_settings_form.test.tsx`: 네 가지 type이 각자 맞는 입력으로 그려짐, secret이 `configured`면 값 대신 "설정됨"과 "바꾸기" 버튼, 바꾸지 않으면 patch에 그 키가 없음.
- [ ] **Step 2: 실패 확인** — `cd webapp/channels && npm test -- src/components/admin_console/orlu_plugins` → FAIL
- [ ] **Step 3: 구현** (기존 콘솔 화면 스타일을 따른다)
- [ ] **Step 4: 통과 확인** → PASS. `npm run check-types`, `npm run i18n-extract`, 한국어 번역 추가.
- [ ] **Step 5: 커밋** — `feat(webapp): 시스템 콘솔 플러그인 관리 화면 추가`

### Task 11: 팀 설정 창 "플러그인" 탭

**Files:**
- Create: `webapp/channels/src/components/team_settings/team_plugins_tab/team_plugins_tab.tsx`, `.test.tsx`
- Modify: `webapp/channels/src/components/team_settings_modal/team_settings_modal.tsx` (`tabs`에 `plugins` 추가, `PermissionManageTeam`이 있을 때만), `webapp/channels/src/components/team_settings/team_settings.tsx`

**Interfaces:**
- Consumes: Task 10 `getTeamOrluPlugins`, `getOrluPluginSettings(id, teamId)`, `updateOrluPluginSettings(id, patch, teamId)`, `OrluPluginSettingsForm`

- [ ] **Step 1: 실패하는 테스트 작성** `team_plugins_tab.test.tsx`: 그 팀에 들어간 플러그인만 목록에 보임, 플러그인을 고르면 설정 폼이 열리고 저장 시 `updateOrluPluginSettings(id, patch, teamId)`, 팀 값을 지우면 "서버 기본값 사용" 표시. `team_settings_modal.test.tsx`에 팀 관리 권한이 없으면 탭이 없다는 경우 추가.
- [ ] **Step 2: 실패 확인** — `cd webapp/channels && npm test -- src/components/team_settings/team_plugins_tab src/components/team_settings_modal` → FAIL
- [ ] **Step 3: 구현**
- [ ] **Step 4: 통과 확인** → PASS. `npm run check-types`, `npm run i18n-extract`, 한국어 번역.
- [ ] **Step 5: 커밋** — `feat(webapp): 팀 설정에 플러그인 탭 추가`

### Task 12: 개발자 문서와 전체 확인

**Files:**
- Create: `docs/plugins/README.md`(시작하기, 매니페스트, 설치), `docs/plugins/requests.md`(서명 검증 Go/TypeScript 예제, 5분 타임스탬프 규칙, install 요청은 서명 없음과 `GET /users/me` 확인 절차), `docs/plugins/events.md`(이벤트 표, 본문 형식, 재시도, 순서 미보장, `id`로 중복 거르기), `docs/plugins/commands-and-actions.md`(명령 본문, `bot_in_channel`, 응답 대기 30초 기본, 버튼 URL은 `root_url` 아래, 서명된 요청만 믿을 것), `docs/plugins/settings.md`(설정 정의, `/me/settings`, `settings_changed`)

- [ ] **Step 1: 문서 작성.** 서명 예제 코드는 Task 1 `TestSignOrluPluginRequest`와 같은 입력으로 같은 값을 내는지 직접 실행해서 확인한다(`go run`, `npx tsx`).
- [ ] **Step 2: 한국어 문서는 `stop-slop-ko` 스킬로 다듬는다.**
- [ ] **Step 3: 전체 확인** — `cd server && go test ./public/model ./channels/store/sqlstore ./channels/app ./channels/api4 -run 'OrluPlugin' -count=1`, `make check-style`, `cd ../webapp/channels && npm run check-types && npm test -- orlu_plugin team_plugins_tab`, `npm run i18n-extract:check` → 모두 통과
- [ ] **Step 4: 커밋** — `docs(plugins): 플러그인 개발자 문서 추가`
