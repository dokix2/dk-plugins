# Go로 dk 플러그인 만들기

[English](README.md) · [마켓 안내](../README.ko.md)

Greeter는 이름을 받아 인사말을 돌려준다. 터미널에서는 `dk greeter Ada`를 실행하고,
편집기나 AI 도구에서는 같은 Go 함수를 JSON으로 호출할 수 있다.
[예제](../examples/greeter/README.ko.md)에서 두 결과를 먼저 비교한 뒤 자신의 명령을 추가한다.

## 예제 빌드하기

[모듈을 내려받고](../README.ko.md#로컬에서-테스트하기) 호환되는 dk 소스를 `../dk`에 둔다.
`dk-plugins` 루트에서 아래 블록 전체를 실행한다.
[Greeter](../examples/greeter/README.ko.md)와 dk를 빌드한 뒤 로컬 마켓을 만들고
임시 홈에 Greeter를 설치한다. 실행이 끝나면 임시 파일도 함께 지운다.

예제에서는 임시 홈에 적용할 두 변경을 `--yes`로 승인한다.
계속 쓸 설치본을 만들 때는 각 계획을 먼저 확인한다.

```sh
(
  set -eu
  tmp=$(mktemp -d)
  tmp=$(cd "$tmp" && pwd -P)
  trap 'rm -rf "$tmp"' EXIT
  mkdir -p "$tmp/tutorial/plugins" "$tmp/home"
  cp -R sdk tools release.sh build-local.sh "$tmp/tutorial/"
  cp -R examples/greeter "$tmp/tutorial/plugins/"
  (cd ../dk && go build -trimpath -buildvcs=false -o "$tmp/dk" ./cmd/dk)
  DK_RELEASE_DK="$tmp/dk" "$tmp/tutorial/build-local.sh" "$tmp/market" greeter
  export HOME="$tmp/home"
  unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_CACHE_HOME XDG_STATE_HOME
  "$tmp/dk" marketplace add tutorial "$tmp/market" --yes
  "$tmp/dk" plugin install tutorial/greeter --yes
  "$tmp/dk" greeter Ada
  "$tmp/dk" plugin call greeter greet --input '{"name":"Ada"}' --json
)
```

`Hello, Ada!`가 먼저 한 줄로 출력되고 JSON 응답의 `message`에 한 번 더 나온다.
[검증 스크립트](../verify-local.sh)는 알 수 없는 입력 필드를 넣었을 때 `invalid_input`이 오는지도 확인한다.

## 새 프로그램 등록하기

`examples/greeter`를 `plugins/your-id`로 복사한다. [go.mod](../examples/greeter/go.mod)에서
모듈 이름을 바꾼다. 이 디렉터리 구조에서는 `replace github.com/dokix2/dk-plugins/sdk => ../../sdk`를
그대로 둔다. SDK는 실행 파일에 함께 컴파일된다.

[main.go](../examples/greeter/cmd/dk-greeter/main.go)의 `sdk.Plugin`에 공개할 작업을 한 번 등록한다.
릴리스 도구는 별도 빌드에서 이 선언을 읽는다. 실행할 때는 dk가 릴리스와 승인을 확인하고
의존성을 찾는다. [release.json](../examples/greeter/release.json)도 등록 내용에 맞춰 수정한다.

- [ValidName](commandv1/contract.go)으로 ID를 검사한다. `dk-your-id`의 소스를 `cmd/dk-your-id`에 둔다. 빌드 도구가 사용할 수 있도록 `main` 패키지에 `var version = "dev"`를 선언한다. 모든 빌드 대상에서 지원 기능이 같아야 한다.
- `release.json`에는 `id`, `description`, `requires_plugins`를 넣는다. `keywords`와 `requires` 등은 선택 사항이다. 빌드 도구가 스키마, 프로토콜, 버전, 지원 기능과 플랫폼별 파일 정보를 채운다.
- 일반 인수와 입출력 스트림을 처리할 `Terminal` 함수를 연결한다. 본체 전용 요청을 SDK가 먼저 처리하도록 `main`에서 `sdk.Run`을 사용한다. 구조화된 출력 스트림에 진행 메시지를 쓰지 않는다.
- 상태를 바꾸지 않는 조회는 `cmd.Query`로 등록한다. JSON 객체를 선언한 Go 입력 타입으로 변환하므로 처리 함수 안에서 값을 검증한다. 성공하면 `cmd.OK`를, 실패하면 일관된 오류 코드와 민감한 정보가 없는 메시지를 담은 `cmd.Fail`을 반환한다.

## 변경을 검토하고 승인받기

기록, 네트워크 전송이나 비용이 발생할 수 있는 작업에는 `cmd.Change`를 쓴다.
다음 예제는 예상 리비전을 확인하고 기록하는 동안 같은 잠금을 유지하는 저장소를 가정한다.

```go
type Add struct {
    Title string `json:"title"`
}

route := cmd.Change(func(in Add) cmd.Proposal {
    title := strings.TrimSpace(in.Title)
    if title == "" {
        return cmd.Reject(cmd.Fail("invalid_input", "Provide a title."))
    }
    rev, err := store.Revision()
    if err != nil {
        return cmd.Reject(cmd.Fail("store_unavailable", "Check the store."))
    }
    review := map[string]string{"title": title, "revision": rev}
    return cmd.Propose(review, func() cmd.Outcome {
        return store.AddIfCurrent(title, rev)
    })
})
```

`cmd.Change`에 넘긴 함수는 미리 볼 때와 적용할 때 한 번씩 실행된다. 이때는 읽기만 한다.
예제에서는 제목과 저장소 버전을 두 번 모두 검토 대상으로 돌려준다.
다른 작업이라면 목적지, 영향을 받는 레코드, 결과를 바꿀 수 있는 설정도 포함한다.
비밀값과 현재 시각처럼 호출할 때마다 달라지는 값은 제외한다.

SDK는 안쪽 함수를 호출하기 전에 검토 내용을 대조한다. 그사이 다른 사용자가
저장소를 바꿀 수 있으므로 `AddIfCurrent`가 잠금을 잡은 상태에서 `rev`를 확인하고
제목을 추가해야 한다. 일부만 기록했거나 결과를 알 수 없으면 그 사실을 알린다.

본체는 `dk plugin call ID ACTION --input JSON --json`과 `plugin.call`로 작업을 제공한다.
같은 본체에서 검토한 계획 ID로 승인한다. 터미널 처리 함수는 사용자 입력과 확인을 직접 담당한다.
[agent의 작성 명령](../plugins/agent/cmd/dk-agent/commands.go)과 [통합 테스트](../plugins/agent/integration/commands_test.go)를 참고한다.

## 의존성과 반복 작업 선언하기

프로그램의 의존성을 릴리스 입력에 넣는다. 선언한 직접 의존성을 호출하도록 본체가 `DK_EXECUTABLE`에 경로를 제공할 수 있다.
선택 의존성은 쉼표로 구분한 `DK_ENABLED_OPTIONAL` 목록에 전체 ID가 있는지 먼저 확인한다.
실행 파일이 설치돼 있어도 선택되지 않았을 수 있다. 승인은 호출자가 관리한다. 관리 요청과 구조화된 호출의 중첩은 피한다.

출력 형식을 받는 `export` 작업이 있다면 `sdk.Plugin`에 아래 필드를 추가한다.
여섯 시간마다 Markdown으로 내보내는 예약을 제안한다.

```go
ScheduledJobs: map[string]cmd.ScheduledJob{
    "export": {
        Title: "Export notes", Action: "export",
        Input: json.RawMessage(`{"format":"markdown"}`), Every: "6h",
    },
},
```

작업 ID는 안정적으로 유지하고 공개 가능한 기본값을 사용한다. 정해진 시각에 실행하려면
`Every` 대신 `At`과 `Timezone: "local"`을 쓴다. 본체가 후보를 보여 주고 활성화는 따로 승인받는다.
플러그인은 검토 결과를 재현할 수 있어야 하고 외부에 미치는 영향을 다시 확인하며 재시도를 처리해야 한다.
[예약 규약](commandv1/schedule.go)을 참고한다.

## 항목 모음 관리하기

사용자가 항목을 하나씩 선택할 수 있다면 [Manager](resourcev1/serve.go)의 메서드 다섯 개를 구현한다.
가령 `agent`는 한 번 설치하고 스킬 하나를 클라이언트 두 곳에 연결할 수 있다.

| 메서드 | 스킬을 관리할 때 하는 일 |
| --- | --- |
| `Describe` | 사용 가능한 스킬 목록이나 선택한 스킬의 정의와 의존성을 돌려준다. |
| `Inspect` | 클라이언트에 현재 어떤 파일이 있는지 확인한다. |
| `Prepare` | 변경할 내용을 확인하고 지문을 돌려준다. 클라이언트 파일은 쓰지 않는다. |
| `Activate` | 준비한 스킬을 대상 경로에 설치한다. |
| `Detach` | 해당 연결이 관리하는 파일만 지운다. |

변경 후 본체가 `Inspect`를 다시 호출한다. 관련 없는 편집은 보존한다.
스킬마다 필요한 의존성은 실행 파일의 의존성과 구분한다. [agent 관리자](../plugins/agent/internal/manager)에서 구현을 볼 수 있다.

본체와 SDK는 [명령](commandv1/contract.go)과 [리소스](resourcev1/contract.go) 타입을 공유한다.
통신 형식을 변경할 때는 양쪽을 확인한다. 배포 파일은 [릴리스 가이드](../tools/release/README.ko.md)에 따라 준비한다.
