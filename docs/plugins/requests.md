# orlu가 보내는 요청과 서명 검증

플러그인이 받는 요청은 모두 `POST`이고 본문은 JSON입니다(`Content-Type: application/json`). install 요청을 뺀 모든 요청에 서명이 붙습니다. 플러그인은 서명을 검증해서 진짜 orlu가 보낸 요청인지 확인해야 합니다. 검증하지 않으면 누구든 플러그인 주소로 이벤트나 명령어를 흉내 내서 보낼 수 있습니다.

## 서명 헤더

| 헤더 | 값 |
|---|---|
| `X-Orlu-Plugin-Id` | 플러그인 레코드 id. install 요청 본문의 `plugin_id`와 같습니다. 매니페스트 `id`가 아닙니다 |
| `X-Orlu-Request-Timestamp` | 요청을 보낸 시각(유닉스 초) |
| `X-Orlu-Signature` | `v1=` + `hex(HMAC-SHA256(secret, "v1:{timestamp}:{body}"))` |

- `secret`은 install 요청으로 받은 `secret` 문자열 그대로입니다. 16진수로 풀지 않고 문자열의 바이트를 키로 씁니다.
- `{timestamp}`는 `X-Orlu-Request-Timestamp` 헤더 값 그대로, `{body}`는 받은 요청 본문의 원문 바이트입니다. JSON으로 파싱했다가 다시 직렬화하면 바이트가 달라져서 서명이 맞지 않습니다. 원문으로 검증한 뒤에 파싱하세요.
- 서명은 요청을 보낼 때마다 새로 만듭니다. 이벤트를 재시도할 때도 새 타임스탬프로 다시 서명하고, 이벤트 `id`와 본문은 같습니다.
- `X-Orlu-Plugin-Id`는 서명 계산에 들어가지 않습니다. 이 헤더만 바꾼 요청도 서명은 맞으니, 값은 저장해 둔 `plugin_id`와 따로 비교하세요. 플러그인 서버 하나를 여러 orlu 서버에 설치했다면 이 값으로 어느 설치의 비밀키를 쓸지 고릅니다.

## 검증 절차

1. 헤더 세 개가 모두 있는지 확인하고, `X-Orlu-Plugin-Id`가 install 요청 때 저장한 `plugin_id`와 같은지 비교합니다. 다르면 `401`로 거부합니다.
2. 타임스탬프와 현재 시각의 차이가 5분을 넘으면 거부합니다(재전송 공격 방지). orlu 서버는 이 시각 차이를 검사하지 않습니다. 플러그인이 하는 검사입니다. 서버와 플러그인 서버의 시계를 NTP로 맞춰 두세요.
3. 위 공식으로 서명을 계산합니다.
4. 받은 `X-Orlu-Signature`와 계산한 값을 **일정한 시간으로 비교**합니다(`==`로 비교하지 않습니다). 같지 않으면 `401`로 거부합니다.

### Go

```go
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
)

const maxSkew = 5 * time.Minute

// verifyOrluRequest는 요청 본문을 읽어 플러그인 id와 서명을 검증하고, 검증된 본문을 돌려줍니다.
// pluginID와 secret은 install 요청 때 저장한 값입니다.
func verifyOrluRequest(pluginID, secret string, r *http.Request, now time.Time) ([]byte, error) {
	// X-Orlu-Plugin-Id는 서명에 들어가지 않으므로 따로 비교합니다.
	if r.Header.Get("X-Orlu-Plugin-Id") != pluginID {
		return nil, errors.New("다른 플러그인 id")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return body, verifyOrluSignature(secret, r.Header.Get("X-Orlu-Request-Timestamp"), r.Header.Get("X-Orlu-Signature"), body, now)
}

func verifyOrluSignature(secret, timestamp, signature string, body []byte, now time.Time) error {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("잘못된 타임스탬프")
	}
	if d := now.Sub(time.Unix(ts, 0)); d > maxSkew || d < -maxSkew {
		return errors.New("타임스탬프가 5분을 벗어났습니다")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v1:" + timestamp + ":"))
	mac.Write(body)
	expected := "v1=" + hex.EncodeToString(mac.Sum(nil))

	// hmac.Equal은 일정한 시간으로 비교하고, 길이가 다르면 false를 돌려줍니다.
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return errors.New("서명이 맞지 않습니다")
	}
	return nil
}
```

핸들러에서는 `verifyOrluRequest(pluginID, secret, r, time.Now())`가 에러를 돌려주면 `401`로 응답하고, 아니면 돌려받은 본문을 파싱합니다.

### TypeScript (Node.js)

```ts
import {createHmac, timingSafeEqual} from 'node:crypto';

const MAX_SKEW_SECONDS = 5 * 60;

// pluginId와 secret은 install 요청 때 저장한 값이고, rawBody는 JSON으로 파싱하기 전의 요청 본문입니다.
export function verifyOrluRequest(
    pluginId: string,
    secret: string,
    headers: {pluginId?: string; timestamp?: string; signature?: string},
    rawBody: Buffer,
    nowSeconds = Math.floor(Date.now() / 1000),
): boolean {
    const {timestamp, signature} = headers;

    // X-Orlu-Plugin-Id는 서명에 들어가지 않으므로 따로 비교합니다.
    if (headers.pluginId !== pluginId) {
        return false;
    }
    if (!timestamp || !signature || !/^\d+$/.test(timestamp)) {
        return false;
    }
    if (Math.abs(nowSeconds - Number(timestamp)) > MAX_SKEW_SECONDS) {
        return false;
    }

    const expected = 'v1=' + createHmac('sha256', secret).
        update(`v1:${timestamp}:`).
        update(rawBody).
        digest('hex');

    // timingSafeEqual은 길이가 다르면 예외를 던지므로 길이부터 비교합니다.
    const a = Buffer.from(expected);
    const b = Buffer.from(signature);
    return a.length === b.length && timingSafeEqual(a, b);
}
```

Express를 쓴다면 JSON 파서가 원문을 버리지 않도록 `express.raw({type: 'application/json'})`로 본문을 `Buffer`로 받으세요. `headers`에는 `req.get('X-Orlu-Plugin-Id')`, `req.get('X-Orlu-Request-Timestamp')`, `req.get('X-Orlu-Signature')`를 넣고, 검증이 끝난 뒤에 `JSON.parse(rawBody.toString())`을 호출하세요.

### 예제로 확인하기

두 예제의 서명 계산은 서버 테스트 `TestSignOrluPluginRequest`와 같은 입력으로 확인했습니다. 자신의 구현이 같은 값을 내는지 비교해 볼 수 있습니다.

| 입력 | 값 |
|---|---|
| `secret` | `secret` |
| 타임스탬프 | `1765600000` |
| 본문 | `{}` |
| 서명 | `v1=73c18b22610c6243d9bf45f0398fb49c377583081336ff58a12d456865ec9afa` |

## 응답 규칙

- 이벤트와 명령어, 버튼 요청의 성공 기준은 각 문서에 있습니다. 이벤트는 2xx, 명령어는 2xx(JSON 또는 본문 없음), 버튼과 대화상자는 `200`입니다.
- 요청마다 기다리는 시간은 시스템 설정 `ServiceSettings.OutgoingIntegrationRequestsTimeout`(기본 30초)입니다. 넘으면 실패로 처리합니다.
- 오래 걸리는 일은 바로 응답한 뒤 백그라운드에서 처리하세요.

## install 요청

설치와 다시 연결 때 orlu가 `POST {root_url}/orlu/install`로 다음을 보냅니다.

```json
{
  "plugin_id": "9m4f3u1h8pg7zgcw7qk1jy3ewr",
  "bot_user_id": "q6x5w1ab3tbf5nmq4huq3b8h3o",
  "bot_access_token": "7d3p9...",
  "secret": "5f0c4e...",
  "server_url": "https://orlu.example.com"
}
```

| 필드 | 설명 |
|---|---|
| `plugin_id` | 플러그인 레코드 id. 이후 요청의 `X-Orlu-Plugin-Id` 값입니다 |
| `bot_user_id` | 플러그인 봇의 사용자 id |
| `bot_access_token` | 봇 토큰. `Authorization: Bearer {토큰}`으로 REST API를 부릅니다 |
| `secret` | 서명 비밀키 |
| `server_url` | orlu 서버 주소. REST API는 `{server_url}/api/v4`입니다 |

2xx로 응답하면 설치가 끝납니다. 그 밖의 응답이나 연결 실패는 `connect_failed`로 기록하고 방금 만든 봇 토큰을 폐기합니다.

### install 요청에는 서명이 없습니다

플러그인이 아직 비밀키를 모르므로 이 요청만은 서명하지 않습니다. 누구든 install 주소로 가짜 요청을 보낼 수 있다는 뜻입니다. 받은 값을 저장하기 전에 토큰이 진짜인지 확인하세요.

1. 플러그인이 연결할 orlu 서버 주소를 설정으로 정해 두었다면 본문의 `server_url`과 비교합니다. 다른 서버의 토큰을 받아서 저장하는 일을 막습니다.
2. `GET {server_url}/api/v4/users/me`를 `Authorization: Bearer {bot_access_token}`으로 호출합니다.
3. 응답이 `200`이고 `id`가 `bot_user_id`와 같고 `is_bot`이 `true`인지 확인합니다.
4. 확인이 끝난 뒤에 `plugin_id`, `secret`, `bot_access_token`을 저장하고 2xx로 응답합니다. 확인에 실패하면 저장하지 않고 4xx로 응답합니다.

다시 연결하면 install 요청이 한 번 더 오고 `bot_access_token`이 새 값으로 바뀝니다(`secret`과 `plugin_id`는 그대로). 받을 때마다 저장한 값을 덮어쓰세요.

## uninstall 요청

삭제할 때 `POST {root_url}/orlu/uninstall`을 한 번 보냅니다. 서명이 붙고, 본문은 `{"plugin_id": "..."}`입니다. 이 요청이 실패해도 삭제는 진행되고 재시도하지 않습니다. 이 시점에 봇은 이미 비활성화되어 토큰이 막혀 있으니, 저장해 둔 비밀키와 토큰을 지우는 신호로 쓰세요.
