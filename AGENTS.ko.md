# AGENTS.md

[English](AGENTS.md)

- [PRINCIPLES.ko.md](PRINCIPLES.ko.md)를 먼저 읽고, 바꿀 부분의 명세를 `docs/spec/`에서 읽는다.
- 변경은 [체크리스트](docs/plans/first-version/checklist.ko.md)의 행에서 시작하고, 커밋은 그 행을 적는다.
- 커밋 메시지는 `type(scope): Subject (#T1.2)`이다. type은 feat, fix, docs, style, refactor, test, chore 중 하나다. 제목은 50자까지이고 대문자로
  시작한다. 본문은 72자에서 줄을 바꾸고 이유를 적는다.
- `make hooks`는 커밋 검사를 설치하고, `make check`는 문서, 소스, 메시지 검사를 모두 실행한다.
- 소스, 메시지, 문서는 영어로 쓴다. 이 프로젝트의 문서에는 한국어 문서 `<name>.ko.md`가 하나씩 있다.
- `contracts/a2ui`와 `contracts/layout`은 다른 프로젝트에서 온 것이며 바꾸지 않는다.
