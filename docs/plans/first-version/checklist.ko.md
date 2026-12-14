# 첫 버전 체크리스트

| ID | Task | Deliverables | Verification | State |
| --- | --- | --- | --- | --- |
| T1.1 | 저장소에 원칙과 계획이 있고, 커밋마다 검사가 돈다. 모듈 이름은 polyspec/ui의 것이다. | `PRINCIPLES.md`, `AGENTS.md`, `Makefile`, `scripts/`, `.githooks/` | `make check` | [o] |
| T1.2 | 격자, 간격, 글자 단계, 모서리, 조작 부품의 크기, 테마의 색이 계약 하나에 있고 검사가 있다. | `docs/spec/tokens.md`, `contracts/ui/tokens.json`, `tests/contract` | `make test-contract` | [o] |
| T1.3 | 범용 부품은 데이터다. CSS 이름을 쓰는 조각 일곱 가지의 나무다. 토큰 밖의 값, 모르는 낱말, margin은 오류다. | `docs/spec/components.md`, `contracts/ui/components.json`, `tests/contract` | `make test-contract` | [o] |
| T1.4 | 웹 패키지가 부품과 속성을 조각으로 바꾸고, 함수 하나로 조각을 그린다. | `packages/ts` | `make test-ts` | [o] |
| T1.5 | 페이지가 모든 부품을 모든 상태로 보이고, 모든 높이가 격자 위에 있고 모든 가운데가 가운데임을 Chrome으로 잰다. | `examples/gallery` | `make test-gallery` | [o] |
| T1.6 | Go가 모든 사례에서 부품을 웹과 같은 조각으로 바꾼다. | `packages/go` | `make test-go` | [o] |
| T1.7 | Rust가 모든 사례에서 부품을 웹과 같은 조각으로 바꾼다. | `packages/rust` | `make test-rust` | [o] |
| T1.8 | 같은 시스템 글꼴이면 Go, Rust, 웹의 글자는 폭과 줄이 같다. 각자 글자를 그리는 엔진으로 재고, 검사가 셋을 비교한다. | `docs/spec/text.md`, `packages/` | `make test-text` | [ ] |
| T1.9 | Go와 Rust가 함수 하나씩으로 조각을 그린다. | `packages/go`, `packages/rust` | `make test-go`, `make test-rust` | [o] |
| T1.10 | 무작위 부품 트리의 상자, 줄, 색이 셋 모두에서 같다. | `tests/random` | `make test-random` | [o] |
| T1.11 | 언어마다 라이브러리의 크기를 재고 검사로 지킨다. | `docs/spec/size.md` | `make test-size` | [ ] |
| T1.12 | Go와 Rust가 어떤 점에 어떤 조각이 있는지, 조각이 얼마나 스크롤되는지를 Chrome과 같게 안다. 아이콘과 선택할 수 없는 글자는 눌리지 않고 그것을 담은 조각이 눌린다. | `packages/go/act.go`, `packages/rust/src/act.rs` | `make test-random` | [o] |
| T1.13 | 누르기, 휠, 키, 글자 입력이 그것을 받는 모든 부품에서 웹, Go, Rust에 같은 일을 한다. | `docs/spec/behavior.md`, `packages/`, `tests/behavior` | `make test-behavior` | [o] |
| T1.14 | A2UI 메시지와 데이터로 된 화면이 웹, Go, Rust에서 같은 컴포넌트가 되고, 모든 쓰기와 이벤트를 앱에 알린다. | `docs/spec/screen.md`, `contracts/ui/catalog.json`, `packages/`, `tests/screen` | `make test-ts`, `make test-go`, `make test-rust` | [o] |
