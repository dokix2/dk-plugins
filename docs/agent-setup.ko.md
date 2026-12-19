# agent 플러그인 설치하기

[English](agent-setup.md) · [마켓 안내](../README.ko.md)

터미널에서 직접 따라 하거나 [AI에게 맡길 수 있다](../README.ko.md#agent-설치하기).
플러그인 설치, 스킬 작성, 클라이언트 연결은 각각 따로 결정한다. 요청한 단계가 끝나면 멈춘다.

## 기존 설치 확인하기

`command -v dk`와 `dk version`부터 확인한다. dk가 없으면
[dk 설치 가이드](https://github.com/dokix2/dk/blob/main/docs/installation.ko.md)를 따른다.
`github:dokix2/dk-plugins`처럼 GitHub 주소를 쓸 때는 현재 GitHub CLI 세션에서
저장소와 릴리스 파일을 읽을 수 있어야 한다.

```sh
dk marketplace list
dk plugin list
```

이 마켓이 이미 등록돼 있다면 아래 `official` 자리에 등록된 이름을 쓴다.
원하는 출처의 `agent`가 이미 있다면 `dk agent --version`과 `dk agent status`를 확인한다.
출처가 다르면 [마켓 이전 절차](../plugins/agent/README.ko.md#프로그램을-다른-마켓으로-옮기기)부터 읽는다.

`gh`가 없으면 `dk setup --core --github --json`으로
[필요한 기본 도구](https://github.com/dokix2/dk/blob/main/docs/core.ko.md)를 미리 본다.
접근이 안 된다면 로그인부터 요청하기 전에 현재 세션과 저장소 권한을 확인한다.
토큰은 대화에 입력하지 않는다.

AI가 작업할 때는 사용자에게 출처와 변경 내용을 보여 주고 승인을 받는다. 계획 ID는 AI가 해당 단계의
출력에서 직접 읽어 넣는다. 터미널에서 직접 따라 할 때는 아래의 `ID` 자리에 `plan` 옆에 나온 값을 쓴다.

## 마켓 등록하기

이미 등록했다면 이 단계는 건너뛴다. 이 컴퓨터에서 쓸 이름과 저장소를 미리 본다.

```sh
dk marketplace add official github:dokix2/dk-plugins
```

위 계획의 ID로 마켓을 등록한다. 등록한 카탈로그에서 설치할 수 있는 프로그램을 찾을 수 있다.

```sh
dk marketplace add official github:dokix2/dk-plugins --yes --plan-id ID
```

## 실행 파일 설치하기

```sh
dk plugin info official/agent
dk plugin install official/agent
```

프로그램은 현재 사용자 권한으로 실행된다. 배포자, 플랫폼, 버전, SHA-256 해시와 의존성을 확인한다.
승인 후에는 **설치 계획에서 새로 받은 ID**를 쓴다. 계획이 달라지면 차이부터 살펴본다.

```sh
dk plugin install official/agent --yes --plan-id ID
dk agent --version
dk agent status
```

플러그인 버전과 현재 연결 상태가 나오면 설치가 끝났다. 설치만 요청했다면 여기서 마친다.

## 첫 스킬 초안 만들기

언제 스킬을 쓰고 어떤 결과를 받을지 정한다. 인수인계용이라면
[`brief` 예제](../examples/agent-market/README.ko.md#인수인계-스킬)를 참고한다.
[첫 스킬 만들기](../plugins/agent/README.ko.md#첫-스킬-만들기)를 따라 마켓 파일과 스킬만 복사한다.
`dk agent validate --dir .`로 초안을 검사하고 파일을 보여 준다. 초안은 로컬에 둔다.

사용자가 연결을 원하면 커밋, 대상 클라이언트와 설치 경로를 검토한다.
[클라이언트에 연결하기](../plugins/agent/README.ko.md#클라이언트에-연결하기)에 따라 등록하고 설치한다.
`dk agent status skill/brief`로 결과를 확인한다. 다른 클라이언트, 훅과 MCP 서버는 그대로 둔다.

다음 대화에서도 AI가 개발 도구를 관리해 주길 원한다면
[dk 스킬](../examples/dk-skill/README.ko.md)을 따로 소개한다.

## 업데이트 확인하기

1. `dk marketplace update official`로 출처를 확인한다. 이 계획의 ID로
   `--yes --plan-id ID`를 붙여 카탈로그를 갱신한다.
2. `dk plugin outdated`에서 `agent`가 보이면 `dk plugin update official/agent`로 미리 본다.
   실행 파일을 검토하고 이번 계획의 ID로 따로 승인한다.
3. 스킬 지침을 갱신하려면 스킬을 선택한 컴퓨터마다 `dk agent sync skill/brief`로 미리 본다.
   원본 커밋과 클라이언트 파일을 확인하고 동기화를 승인한다.
