# greeter 예제

[English](README.md) · [마켓 안내](../../README.ko.md)

파일을 바꾸는 작업을 추가하기 전에 조회 명령부터 만들어 본다.
Go 1.26을 준비하고 이 디렉터리에서 두 명령을 실행한다.
두 번째 명령으로 이름을 생략했을 때의 동작을 확인할 수 있다.

```sh
go run ./cmd/dk-greeter Ada
go run ./cmd/dk-greeter
```

첫 명령은 `Hello, Ada!`를 출력한다. 이름을 생략하면 `Hello, world!`가 나온다.
터미널 명령과 읽기 전용 작업 `greet`는 [같은 Go 함수](cmd/dk-greeter/main.go)를 호출한다.

Greeter는 새 플러그인을 만들 때 복사해서 쓰는 예제다. 검증할 때만 빌드하며
공개 카탈로그에는 올리지 않는다. JSON으로 호출하려면 [로컬 카탈로그를 만든다](../../sdk/README.ko.md).
