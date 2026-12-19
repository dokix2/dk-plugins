# AI가 평소에도 dk를 쓰게 하기

[English](README.md) · [마켓 안내](https://github.com/dokix2/dk-plugins/blob/main/README.ko.md)

“여기서는 Node.js가 되는데 노트북에서는 왜 안 돼?”처럼 물을 때 AI가 dk를 찾아 쓰도록 돕는 스킬이다.
먼저 [dk를 설치](https://github.com/dokix2/dk/blob/main/README.ko.md#설치)한다.
한 번만 도움을 받으려면 [설정 가이드](https://github.com/dokix2/dk/blob/main/docs/agent-setup.ko.md)를 바로 전달해도 된다.

## AI에게 연결 맡기기

```text
아래 예제를 참고해 Codex에 dk 스킬을 연결하고 싶어.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/examples/dk-skill/README.ko.md
이미 같은 이름의 스킬이 있는지 먼저 확인해 줘.
원본과 설치 경로를 보여 주고 내가 승인하면 Codex에만 연결해 줘.
```

## 스킬 사용해 보기

[agent 플러그인](https://github.com/dokix2/dk-plugins/blob/main/docs/agent-setup.ko.md)을 설치한 뒤
`dk-plugins` 소스의 루트에서 예제를 복사한다. 스킬의 원본으로 계속 쓸 수 있는 새 디렉터리를 고른다.

```sh
mkdir ../my-dk-skill && cp -R examples/dk-skill/. ../my-dk-skill/
```

복사한 [콘텐츠 카탈로그](agent-market.json), [매니페스트](skills/dk/skill.json)와
[스킬 지침](#클라이언트가-읽는-내용)을 확인한다. 한국어 지침을 쓰려면 이때 아래 예제로 바꾼다.
여러 컴퓨터에서 쓰려면 복사본을 별도 Git 저장소로 만들고
[커밋한 원본을 연결한다](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.ko.md#클라이언트에-연결하기).
`dk-plugins` 루트에는 프로그램 카탈로그가 있어서 콘텐츠 마켓으로 쓸 수 없다.

로컬 폴더에서 쓸 때는 항목을 검사하고 Codex에 연결할 계획을 확인한다.
다른 클라이언트를 쓴다면 `codex`를 `claude`나 `antigravity`로 바꾼다.

```sh
cd ../my-dk-skill &&
  dk agent validate --dir . &&
  dk agent list --from ./ &&
  dk agent install skill/dk --from ./ --target codex
```

새 스킬을 연결할 수 있으면 `connect`가 보인다. `target_missing`이 나오면 이 세션에서
클라이언트를 찾을 수 있는지 확인한다. 같은 이름의 스킬이 있다면 기존 파일을 보존하고 충돌 원인을 살핀다.
경로를 확인한 뒤 설치 명령에 `--yes --plan-id ID`를 붙이고 해당 계획의 ID를 넣는다.
결과는 `dk agent status skill/dk`로 확인한다.

## 클라이언트가 읽는 내용

예제의 기본 지침은 영어다. 한국어로 쓰려면 복사본의 `skills/dk/SKILL.md`를 아래 내용으로 바꾼다.
자신의 작업 방식에 맞게 수정한 뒤 다시 검사하고 계획을 확인한다.

```markdown
---
name: dk
description: Mac이나 Linux의 개발 환경을 비교하고 도구 버전 차이를 진단하거나 공용 도구와 선택 앱을 관리할 때 사용한다. “노트북을 데스크톱과 맞춰 줘”처럼 dk를 직접 언급하지 않아도 적용한다. 프로젝트 전용 의존성은 해당 프로젝트에서 관리한다.
---

# dk로 개발 환경 관리하기

설치 여부가 불분명하면 `command -v dk`와 `dk version`을 확인한다.
처음 설정할 때는 [설정 가이드](https://github.com/dokix2/dk/blob/main/docs/agent-setup.ko.md)를 따른다.
요청받은 컴퓨터마다 `dk env show --json`을 확인한다. 원본, 컴퓨터 이름과
커밋을 대조해 같은 설정을 쓰는지 판단한다.

- 버전이 다르면 같은 디렉터리에서 `dk status --select tool:node --json`,
  `dk env exec node --version`과 `node --version`을 비교한다.
  실제 도구 이름을 넣고 셸 경로와 프로젝트별 설정을 확인한다.
- 선택 앱은 `dk env choices --json`에서 ID를 찾는다.
  `dk plan --only browser --json`의 `browser`를 해당 ID로 바꿔 앱 하나만 미리 본다.
  공유 목록에 앱을 추가하는 작업은 별도로 처리한다.
- 공통 설정은 원본 작업 폴더에서 수정한다. 컴퓨터별 예외는 프로필에 둔다.
  푸시해도 각 컴퓨터는 마지막으로 적용한 커밋을 유지한다.
  접속하지 못한 기기는 따로 알린다.

비교 요청은 차이를 알리고 마친다. 변경 요청은 대상 경로와 도구를 보여 준다.
승인된 계획만 `dk setup`에 같은 선택 조건을 넣어 적용한다. `--yes --plan-id` 뒤에
그 컴퓨터에서 확인한 `plan_id`를 넣는다. 원격 원본에는 검토한 `--revision`도 지정한다.
계획이 달라지면 차이부터 보여 준다. 처음과 같은 방법으로 결과를 확인하고 남은 일을 알린다.
```

처음에는 “이 터미널에서 어느 Node.js를 쓰고 있어?”라고 물어본다.
응답에 이 컴퓨터의 경로와 버전이 나오는지 확인한다.
