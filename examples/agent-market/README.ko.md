# 글쓰기 도구 예제

[English](README.md) · [콘텐츠 작성법](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.ko.md)

대화 내용을 인수인계 문서로 정리하는 `brief`는 그대로 써 볼 수 있다.
[스킬과 마켓 파일만 복사](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.ko.md#첫-스킬-만들기)해
새 Git 저장소에 넣는다. 루트에 있는 `agent-market.json`의 `name`에는
나중에 알아보기 쉬운 이름을 적는다.

`brief`를 바꾸고 싶다면 인수인계를 받을 사람과 그 사람이 알아야 할 내용을 AI에게 알려 준다.
연결하기 전에 스킬 초안과 응답 예시를 하나씩 보여 달라고 한다.
개발 도구를 관리하는 스킬은 [dk 예제](https://github.com/dokix2/dk-plugins/blob/main/examples/dk-skill/README.ko.md)에서 볼 수 있다.

| 항목 | 연결 전에 확인할 내용 |
| --- | --- |
| [skill/brief](#인수인계-스킬) | 지침과 [참고 자료](#참고-자료)를 읽어 본다. 추가 도구는 필요 없다. |
| [hook/save-notes](hooks/save-notes/hook.json) | Claude Code의 `Stop` 이벤트에서 `notebook save-notes`가 자동으로 실행될 수 있다. 실제로 쓸 플러그인을 고르고 무엇을 저장하는지 확인한다. |
| [mcp/search](mcps/search/mcp.json) | `search-server`를 관리 중인 서버로 바꾼다. 표준 입출력으로 통신하려면 어떤 인수가 필요한지 확인한다. |
| [mcp/library](mcps/library/mcp.json) | 예시 HTTPS 주소를 교체한다. 여기 쓰인 인증 정보 참조는 Codex만 지원한다. 실제 값은 커밋하지 않는다. |

## 인수인계 스킬

한국어 지침을 쓰려면 아래 두 파일을 교체한다. 처음 복사할 때는
[버전과 의존성](skills/brief/skill.json)을 그대로 둔다.
먼저 `skills/brief/SKILL.md`에 다음 내용을 넣는다.

```markdown
---
name: brief
description: 사용자가 인수인계나 회의 요약을 요청하면 현재 대화에서 합의한 내용과 남은 질문을 정리한다.
---

# 인수인계 작성하기

대화에서 나온 정보만 사용한다. 다음 사람이 알아야 할 결정을 먼저 적는다.
남은 질문을 나열하고 담당하기로 한 사람이 있으면 함께 적는다.
제안과 합의한 내용을 구분한다. 인증 정보와 개인 연락처는 제외한다.

대화가 길면 [개요](references/outline.md)를 따른다. 내용이 없는 절은 생략한다.
결과는 이 대화에만 남긴다. 다른 곳에 보내지 않는다.
```

### 참고 자료

다음 내용을 `skills/brief/references/outline.md`에 저장한다.

```markdown
# 인수인계

## 결정 사항

합의한 결과와 그 결정의 배경이 된 제약을 적는다.

## 남은 질문

다음 단계에 영향을 주는 미해결 사항만 나열한다.

## 다음 단계

담당자나 기한이 정해진 일은 그 정보도 함께 적는다.
```

## 공유할 내용 확인하기

스크립트, 토큰, 클라이언트 설정과 프로그램 카탈로그는 저장소에 넣지 않는다.
이미 공유한 항목을 수정했다면 해당 매니페스트에서 버전을 올린다.

```sh
dk agent validate --dir .
```

검증 명령은 작업 디렉터리의 파일을 읽는다. 공유할 파일을 검토하고 커밋한다.
이제 클라이언트에서 선택할 수 있는 항목과 대상을 확인한다.

```sh
dk agent list --from .
```

[스킬 연결하기](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.ko.md#클라이언트에-연결하기) ·
[수정한 항목 공유하기](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.ko.md#변경-사항-공유와-해제)
