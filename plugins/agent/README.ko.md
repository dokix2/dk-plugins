# dk agent 한국어 가이드

[English](README.md) · [마켓 안내](../../README.ko.md) · [프로그램 설치](../../README.ko.md#agent-설치하기) · [전체 예제](../../examples/agent-market/README.ko.md)

스킬은 AI가 여러 대화에서 꺼내 쓸 수 있는 지침이다.
아래 `brief` 예제는 대화를 짧은 인수인계 문서로 정리한다.
개발 도구를 관리하고 싶다면 [dk 스킬](../../examples/dk-skill/README.ko.md)을 써 볼 수 있다.

[AI에게 파일 초안을 부탁](../../docs/agent-setup.ko.md#첫-스킬-초안-만들기)하거나 직접 작성한다.
원본은 Git에 두고 어떤 클라이언트에 무엇을 연결할지는 컴퓨터마다 정한다.

## 첫 스킬 만들기

[agent를 설치](../../docs/agent-setup.ko.md#실행-파일-설치하기)하고 이 저장소를 복제한다.
`dk-plugins` 루트에서 마켓 파일과 스킬만 새 폴더로 복사한다.
예제 훅과 서버를 실행하려면 다른 프로그램이 필요하므로 이번에는 제외한다.

```sh
mkdir ../writing-tools &&
  cp -R examples/agent-market/agent-market.json examples/agent-market/skills ../writing-tools/ &&
  cd ../writing-tools &&
  git init -q &&
  dk agent validate --dir .
```

`validate`는 현재 작업 디렉터리를 검사한다. [한국어 예제](../../examples/agent-market/README.ko.md#인수인계-스킬)로
내용을 바꿨다면 다시 검사한다. Git 작성자 설정을 확인하고 커밋할 내용을 검토한다.

```sh
git add agent-market.json skills
git diff --cached
```

클라이언트는 커밋한 파일을 읽는다. 커밋 후 `list` 결과에 `skill/brief`가 있는지 확인한다.

```sh
git commit -m "Add a handoff skill"
dk agent list --from .
```

### 저장소에 들어갈 파일

| 파일 | 작성 방법 |
| --- | --- |
| [agent-market.json](../../examples/agent-market/agent-market.json) | `schema`는 `1`로 두고 표시 이름을 정한다. 프로그램 카탈로그인 `marketplace.json`은 별도 저장소에 둔다. |
| [skills/brief/skill.json](../../examples/agent-market/skills/brief/skill.json) | `id`를 폴더 이름과 맞춘다. 버전과 의존 플러그인도 여기에 적는다. 이 매니페스트는 클라이언트에 복사하지 않는다. |
| `skills/brief/SKILL.md` · [한국어 예제](../../examples/agent-market/README.ko.md#인수인계-스킬) | 머리말에는 `name`과 `description`만 한 줄씩 쓴다. 어떤 요청에 응답할지 사용자의 표현으로 설명한다. 본문에는 절차, 주의할 점과 결과 형식을 적는다. |
| `skills/brief/references/outline.md` · [한국어 개요](../../examples/agent-market/README.ko.md#참고-자료) | 필요한 경우 추가한다. 스킬에서 `references/outline.md`로 연결한다. 검증 명령은 파일 형식만 검사하므로 본문의 링크는 직접 열어 본다. |

`brief`의 이름을 바꿀 때는 폴더 이름과 `id`, `name`을 함께 바꾼다.
첫 글자는 영문 소문자로 쓰고 소문자, 숫자, 하이픈으로 최대 63자까지 쓴다.
보조 자료는 `references/` 또는 `assets/`에 UTF-8 텍스트로 저장한다.
허용하는 확장자는 `.md`, `.txt`, `.json`, `.toml`, `.csv`다.
숨김 경로, 스크립트, 중첩된 `SKILL.md`와 심볼릭 링크는 사용하지 않는다.

## 클라이언트에 연결하기

`writing-tools`에서 다음 명령을 실행하면 이 컴퓨터의 로컬 저장소를 등록할 계획이 나온다.
여러 컴퓨터에서 개인 스킬을 쓰려면 검토한 커밋을 비공개 Git 저장소에 올린다.
각 컴퓨터에서 `"$PWD"` 자리에 접근할 수 있는 원격 저장소 주소를 쓴다.

```sh
dk agent market add writing "$PWD"
```

원본을 확인한 뒤 같은 명령에 `--yes --plan-id ID`를 붙여 등록한다.
`ID`는 방금 받은 계획 ID로 바꾼다. 등록한 마켓에서 `brief`를 찾고
설치된 클라이언트만 고른다. Codex만 쓴다면 `codex,claude` 대신 `codex`를 쓴다.

```sh
dk agent market list
dk agent list --from writing --query brief
dk agent install skill/brief --from writing --target codex,claude
```

커밋, 콘텐츠 해시, 의존성과 설치 경로를 확인한다. 클라이언트가 없거나
직접 편집한 파일이 있으면 그 문제부터 해결한다. 설치 명령에 `--yes --plan-id ID`를
붙이고 이번 설치 계획의 ID로 승인한다. `dk agent status skill/brief`로 결과를 확인하고
필요하면 클라이언트 설정을 다시 불러온다.

다음 세 명령은 서로 다른 변경을 미리 보여 준다.

```sh
dk agent sync skill/brief
dk agent sync --machines laptop,desktop
dk agent remove skill/brief --target codex
```

첫 명령은 이 컴퓨터에서 이미 연결한 `brief`를 갱신한다.
둘째 명령은 두 컴퓨터에서 **이미 선택한 모든 항목**을 동기화한다.
각 컴퓨터에서 원본과 의존성에 접근할 수 있어야 한다.
`--machines`에는 [연결한 환경의 컴퓨터 목록](https://github.com/dokix2/dk/blob/main/docs/machines.ko.md)에
있는 이름을 쓴다. 로컬 SSH 주소록에만 있는 이름은 쓸 수 없다.
마지막 명령은 Codex에서만 `brief`를 해제한다. Claude Code의 스킬은 그대로 남는다.

| 대상 | 클라이언트 명령 | 스킬 범위 | 훅과 MCP 범위 |
| --- | --- | --- | --- |
| `claude` | `claude` | Claude Code 사용자 | 전역 |
| `codex` | `codex` | Codex 홈의 `skills/` | 전역. 훅은 로컬 신뢰 승인이 필요할 수 있다. |
| `antigravity` | `agy` | Antigravity CLI 사용자 | 앱과 CLI가 공유 |

## 훅과 MCP 서버 작성하기

항목별 JSON 파일 하나에 `schema: 1`, 디렉터리와 일치하는 `id`, 시맨틱 버전 `version`과 `requires_plugins`를 선언한다.
의존 플러그인이 없어도 `requires_plugins`는 빈 배열로 둔다.

| 예제 | 확인할 내용 |
| --- | --- |
| [저장 훅](../../examples/agent-market/hooks/save-notes/hook.json) | Claude Code의 `Stop` 이벤트에서 프로그램을 실행한다. 예시 `notebook`을 사용할 수 있는 플러그인으로 바꾸고 자동 실행의 영향을 검토한다. |
| [로컬 MCP](../../examples/agent-market/mcps/search/mcp.json) | `stdio` 방식이다. 실행할 도구와 인수를 분리하고 필요한 서버 실행 파일을 준비한다. |
| [원격 MCP](../../examples/agent-market/mcps/library/mcp.json) | `http` 방식이다. HTTPS 주소를 실제 서버로 변경한다. 이 예제의 인증 정보 참조는 Codex만 지원한다. |

실행할 대상은 선언한 `plugin` 또는 `tool` 중 하나만 지정한다. `args`에는 고정된 인수 배열을 넣고 인수가 없으면 빈 배열을 쓴다.
플러그인 의존성에는 `from: "marketplace"`와 `exact` 또는 `min` 이상 `before` 미만의 범위를 쓴다.
도구는 `requires`에 `phase: "run"`으로 선언한다. 본체는 대상 컴퓨터에서 이름을 해석한다.
셸 코드, 토큰, 기기별 경로와 계정 ID는 넣지 않는다.

| 대상 | 지원하는 훅 이벤트 |
| --- | --- |
| `claude` | `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `PermissionRequest`, `Stop`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `Notification` |
| `codex` | `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PermissionRequest`, `Stop`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `PreModelRequest`, `PostModelRequest` |
| `antigravity` | `SessionStart`, `PreToolUse`, `PostToolUse`, `PreInvocation`, `PostInvocation`, `Stop` |

훅을 켜기 전에 추가 확인 없이 어떤 명령이 실행될 수 있는지 살펴본다.
HTTP 연결에는 HTTPS 주소를 쓴다. 사용자 정보, 쿼리와 프래그먼트는 제외한다.
Codex에서 `credential_ref: "library"`는 `DK_AGENT_LIBRARY`를 가리킨다.
값은 클라이언트 환경에서 제공하고 Git에 넣지 않는다.

`dk agent validate --dir .`는 형식과 지원 대상을 검사한다.
훅을 실행하거나 서버에 접속하지 않으므로 실제 접근 권한은 따로 확인한다.

## 변경 사항 공유와 해제

```sh
dk agent validate --dir .
dk agent version skill/brief patch --dir .
```

1. 제안한 버전을 확인한다. `patch` 대신 `minor`, `major` 또는 기존보다 높은 버전을 쓸 수 있다.
   `--yes --plan-id ID`로 승인하면 매니페스트만 바뀐다. 다시 검사하고 해당 항목의 변경만 커밋한다.
2. 콘텐츠 저장소에서 PR을 쓴다면 작업 브랜치에서 PR을 연다.
   직접 푸시하는 경우 `dk agent publish skill/brief --dir .`로 계획을 본다.
   저장소, 브랜치, 원격 최신 커밋과 파일 목록을 확인한다.
   승인하면 **콘텐츠 저장소의 기본 브랜치에 커밋 하나**를 푸시한다.
3. `publication_unconfirmed`나 `unknown`이 나오면 다시 푸시하기 전에 원격 브랜치와
   예상 커밋을 대조한다. 반영을 확인한 뒤 스킬을 쓰는 컴퓨터마다 `dk agent sync skill/brief`로
   동기화 계획을 본다.

[연결 해제 계획](#클라이언트에-연결하기)에서 클라이언트를 하나만 지정할 수도 있다.
프로그램은 [별도 절차](../../tools/release/README.ko.md)로 배포한다.

### 애플리케이션에서 호출하기

`help`, `plugin.version`, `validate`, `version`, `publish`에는 `plugin.call`을 사용한다.
`dir`은 요청을 실행하는 컴퓨터의 절대 경로다. `version`과 `publish`는 검토가 필요하다.
승인에는 해당 인터페이스에서 반환한 계획 ID를 쓴다. 전용 작성 명령은 자체 계획을 만든다.
응답의 `revision`은 지문이다.

```sh
dk plugin call agent validate --input '{"dir":"/work/writing-tools"}' --json
dk plugin call agent version --input '{"dir":"/work/writing-tools","item":"skill/brief","bump":"patch"}' --json
```

선택한 항목은 본체의 [리소스 메서드](https://github.com/dokix2/dk/blob/main/docs/connect.ko.md)로 관리한다.
관리자는 [원본을 읽고](internal/items) 대상 항목을 설명한 뒤 [클라이언트별 형식으로 변환한다](internal/targets).
본체가 의존성을 해결하고 관리 기록을 추적하며 승인을 받는다.

## 프로그램을 다른 마켓으로 옮기기

`plugin_source_conflict`가 나오면 어느 마켓에서 `agent`를 설치했는지 확인한다.
이전하는 동안에는 연결이 잠시 끊긴다. 프로그램을 제거하면 이전 버전으로 되돌릴 기록도 사라진다.

먼저 동기화 계획에 남은 변경이 없는지 확인한다. 아래 결과에서 버전, 대상, 출처, 해시와
커밋 ID를 확인하고 다른 사람이 볼 수 없는 곳에 보관한다.
이전 실행 파일과 새 실행 파일, 콘텐츠 원본을 모두 다시 받을 수 있는지 확인한다.

```sh
dk plugin why agent --json
dk agent market list --json
dk agent status --json
```

1. 항목별로 연결 해제 계획을 검토하고 적용한다. `dk plugin why agent`에 사용처가 남아 있으면 중단한다.
2. `dk plugin remove agent`를 미리 보고 안전할 때만 적용한다.
3. `dk plugin install releases/agent`에서 `releases`를 새 별칭으로 바꾸고 계획을 검토한 뒤 설치한다. 콘텐츠 마켓 등록 상태를 확인한다.
4. 기록해 둔 항목을 원래 출처에서 다시 설치한다. 적용 전에 원하는 설정과 지문을 비교한다. 상태와 동기화 계획을 확인한다.

새 실행 파일을 받을 수 없다면 검증한 이전 파일을 다시 설치하고 기록한 항목을 연결한다.
원본에 접근할 수 없으면 접근부터 복구한다.
클라이언트의 편집 내용은 덮어쓰지 않는다. [복구 테스트](integration/program_source_test.go)도 참고한다.

## 어댑터 개발하기

[진입점](cmd/dk-agent/main.go)에 전용 CLI, [작성 명령](cmd/dk-agent/commands.go)과 [관리자](internal/manager)를 등록한다.
통신 타입은 [SDK](../../sdk/README.ko.md)에 둔다. 클라이언트 누락, 관리 충돌, 파일 편집, 동기화 반복, 일부 설치 실패와 대상 하나만 제거하는 경우를 테스트한다.
저장소 루트에서 [전체 검증](../../README.ko.md#로컬에서-테스트하기)을 실행한다. 임시 홈의 파일과 모의 클라이언트를 사용한다.
새 클라이언트를 지원할 때는 설정을 다시 불러오는 동작도 별도로 확인한다.
