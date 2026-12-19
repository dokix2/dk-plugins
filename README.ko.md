# dk 플러그인

[English](README.md) · [dk 설치](https://github.com/dokix2/dk/blob/main/README.ko.md#설치) · [카탈로그](marketplace.json)

`agent` 플러그인으로 Claude Code, Codex와 Antigravity에서 같은 스킬을 쓸 수 있다.
프로그램은 이 마켓에서 내려받고 개인 지침은 별도 Git 저장소에 보관한다.
어떤 클라이언트에 무엇을 연결할지는 항목마다 따로 고른다.

## agent 설치하기

설정할 컴퓨터에서 쓰는 AI 도구에 아래 내용을 붙여 넣는다.

```text
아래 가이드에 따라 dk와 agent 플러그인 중 없는 것만 설치해 줘.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/docs/agent-setup.ko.md
변경 전에 계획을 먼저 보여 줘. AI 도구와 그 설정은 그대로 둬.
```

터미널에서 직접 설치할 때도 [설치 가이드](docs/agent-setup.ko.md)를 따라 하면 된다.
프로그램을 설치하면 `dk agent` 명령이 생긴다. [항목을 연결](plugins/agent/README.ko.md#클라이언트에-연결하기)할 때까지
클라이언트 파일은 바뀌지 않는다.

## 스킬 공유하기

평소에 도구 버전을 비교하거나 컴퓨터 환경을 맞출 때는 [dk 스킬](examples/dk-skill/README.ko.md)을 쓴다.
스킬을 직접 작성하려면 아래 인수인계 예제를 따라 해 본다.

```text
아래 가이드의 brief 예제를 참고해서 인수인계 스킬을 만들어 줘.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/plugins/agent/README.ko.md
결정한 내용, 남은 질문, 다음 할 일을 정리하는 스킬이야.
로컬에서 파일을 검사하고 응답 예시를 보여 줘. 아직 설치하지는 마.
```

[첫 스킬 만들기](plugins/agent/README.ko.md#첫-스킬-만들기)에서는
[콘텐츠 예제](examples/agent-market/README.ko.md)에서 `brief`만 복사해 별도 저장소를 만든다.
커밋 전에는 `dk agent validate --dir .`로 파일을 검사한다.
커밋 후에는 `dk agent list --from .`으로 선택할 수 있는 항목과 클라이언트를 확인한다.

| 바꾸려는 내용 | 작업할 곳 |
| --- | --- |
| 스킬, 훅, MCP 연결 | `agent-market.json`이 있는 콘텐츠 저장소 |
| 클라이언트에 콘텐츠를 설치하는 방식 | `agent`의 [클라이언트별 어댑터](plugins/agent/internal/targets) |
| 새로운 dk 명령 | `marketplace.json`과 [플랫폼별 릴리스](tools/release/README.ko.md)를 관리하는 프로그램 마켓 |
| 여러 컴퓨터에서 함께 쓸 도구 | [환경 저장소](https://github.com/dokix2/dk/blob/main/examples/dk-env/README.ko.md) |

## 업데이트 확인하기

플러그인을 업데이트하면 실행 파일이 바뀐다. 스킬을 동기화하면 클라이언트가 읽는 지침이 바뀐다.
[어느 쪽에 변경이 있는지](docs/agent-setup.ko.md#업데이트-확인하기) 먼저 확인한다.

## 실행형 플러그인 만들기

Go 1.26을 준비하고 이 저장소 루트에서 [Greeter 예제](examples/greeter/README.ko.md)를 실행한다.

```sh
(cd examples/greeter && go run ./cmd/dk-greeter Ada)
```

`Hello, Ada!`가 출력되면 [SDK 가이드](sdk/README.ko.md)에서 같은 작업을 JSON으로 호출해 본다.
셸로 플러그인을 작성하려면 [마켓 작성법](https://github.com/dokix2/dk/blob/main/docs/publishing.ko.md)을 참고한다.

## 로컬에서 테스트하기

[CI에서 쓰는 dk 버전](.github/workflows/ci.yml)인 `v0.1.0`를 `../dk`에 체크아웃한다.
Git과 Go 1.26을 준비한 뒤 이 저장소 루트에서 실행한다.

```sh
for dir in ../dk sdk plugins/agent tools/release; do
  (cd "$dir" && go mod download)
done
./verify-local.sh ../dk
```

검증 스크립트는 SDK와 본체의 규약을 대조하고 Go 레이스 검사와 두 종류의 마켓 검사를 실행한다.
가이드에서 `brief`와 `dk` 스킬의 영어판과 한국어판을 복원한 뒤
임시 홈의 모의 클라이언트 세 곳에서 [연결, 동기화와 제거](scripts/check-content.sh)를 확인한다.

## 기여하기

`main`을 대상으로 PR을 열거나 다시 열 때, 또는 해당 PR에 새 커밋을 올릴 때
[CI](.github/workflows/ci.yml)가 Linux와 macOS에서 실행된다.
같은 PR의 이전 실행은 취소된다. 병합 후에는 검사를 반복하지 않는다.

PR을 열기 전에 [기여 안내](CONTRIBUTING.ko.md)를 읽는다. 개인 콘텐츠와 인증 정보는 이 저장소에 넣지 않는다.
[릴리스 도구](tools/release/README.ko.md)로 검토한 빌드를 배포할 때는 [외부 의존성 고지](THIRD_PARTY_NOTICES)를 함께 제공한다.
별도로 작성한 콘텐츠의 라이선스는 작성자가 정한다.

[보안 안내](SECURITY.ko.md) · [MIT 라이선스](LICENSE)
