# 키트 쓰기

[English](usage.md)

앱은 화면마다 카탈로그 `polyspec:ui`의 [A2UI](https://a2ui.org/) 1.0 `createSurface` 메시지 하나로 화면을 기술하고 데이터를 준다. 키트는
메시지와 데이터를 [컴포넌트](spec/components.ko.md)로 풀고, 조각을 Chrome처럼 배치하고 그린다. 같은 메시지와 같은 데이터는 웹, Go, Rust에서
같은 상자가 된다([PRINCIPLES.ko.md](../PRINCIPLES.ko.md), 11).

## 앱이 주는 것

키트는 앱을 모른다([PRINCIPLES.ko.md](../PRINCIPLES.ko.md), 8). 세 언어 모두 앱에 같은 몇 가지를 받는다.

| 무엇 | 웹 (`Drawer`의 host) | Go | Rust |
| --- | --- | --- | --- |
| 글꼴 | `Drawer`의 `sans`, `mono` 글꼴 | `Measure` 함수와 `Canvas.Text` | `Measure` 클로저와 `Canvas::text` |
| 글자 재기 | 브라우저 | `Measure(words, width) (w, h, baseline, capital)` | `Measure`: `(w, h, baseline, capital)` |
| 아이콘 | `icon(name)`: view box와 `currentColor`를 쓰는 svg 안쪽 | `Canvas.Icon` | `Canvas::icon` |
| 그림 | 브라우저 | `Canvas.Image` | `Canvas::image` |
| `View`에 보이는 것 | `view(source, place)`, 선택 | `Canvas.View` | `Canvas::view` |
| 테마의 색 | `themes` | `View.Themes` | `View` |
| 사람이 한 일 | `Screen`의 `tell` 콜백 | `Screen.Do`가 주는 `Told` | `Screen::act`가 주는 `Told` |

캔버스는 조각을 그 상자에 그린다: `Shadow`, `Fill`, `Border`, `Text`, `Icon`, `Image`, `Field`, `View`, `Clip`
(`packages/go/paint.go`, `packages/rust/src/paint.rs`). 캔버스가 받는 상자는 확정된 것이고, 캔버스는 옮기거나 크기를 바꾸지 않는다.
`Text`는 글자의 줄 상자를 받는다. 호스트는 글자 엔진으로 상자 위에서부터 엔진이 놓는 그대로 줄을 놓고, 아무것도 계산하지 않는다.
`Words.Cut`은 줄 상자가 레이아웃이 쓴 글자 상자보다 위아래로 더 나간 만큼이며, 호스트는 무시한다. 웹에서는 브라우저가
`text-box: trim-both cap alphabetic`으로 같은 일을 한다.

## 테마

`contracts/ui/tokens.json`이 기본 테마 하나다. 모든 역할의 light와 dark 색, 글자 모양, 간격, 선, 모서리, 아이콘, 움직임이 있다. 앱의 테마는
기본값과 값이 다른 역할만 키트의 역할 이름으로 적는다(`page`, `panel`, `sunken`, `raised`, `line`, `edge`, `text`, `soft`, `muted`, `accent`,
`onAccent`, `focus`, `ok`, `warn`, `danger`, `scrim`, 그리고 `hue` 목록). 옅은 색은 역할의 키트 옅은 형태(뒤에 놓인 것 위의 그 역할의 `part`)이고,
따로 정한 색이 아니다. 다른 이름을 역할로 잇는 표는 없다([PRINCIPLES.ko.md](../PRINCIPLES.ko.md), 14).

## 화면 하나

1. 메시지로 화면을 만든다: 웹은 `new Screen(id, contracts.components, contracts.catalog, tell, failed)`, Go는
   `NewScreen(id, ComponentsContract, CatalogContract)`, Rust는 `Screen::new(id, &components, CATALOG)`.
2. 메시지는 첫 데이터를 `dataModel`로 담아 한 번 주고(`receive` / `Receive`), 그다음 상태는 데이터로 준다(`give` / `Give`). 앱이 바꾸지 않은
   곳에는 사람이 쓴 것이 남는다.
3. 지금의 트리(`element()` / `Element()`)를 받아 너비에 보이고(웹은 `Live.show`, Go와 Rust는 `Session.Show`) 그린다(`Session.Paint`, 부품의
   레이어는 `PaintLayers`).
4. 사람이 한 일을 돌려준다. 포인터, 휠, 키는 `Session`으로 가고(`Down`, `Up`, `Wheel`, `Key`, `Write`, `Press` 등), 돌아온 동작은 `Screen`으로
   간다(`Do` / `act`). 화면은 바뀐 값과 이벤트를 알린다. 앱이 이벤트를 실행한 다음 `taken` / `Taken`을 부르면 화면이 앱의 데이터를 다시 보인다.

앱은 컴포넌트의 `@metadata.extensions`에 자기 이름을 둘 수 있다. 예를 들어 명령과 검사가 요소를 찾는 이름이다. 키트는 그것을 옮기기만 하고
읽지 않는다.

## View와 Layer

- `View`는 앱이 그리는 자리다. 예를 들어 터미널이나 웹 페이지다. 키트는 상자만 주고 안에는 아무것도 그리지 않는다. 보일 것이 없는 호스트는
  그 자리를 비워 둔다.
- `Layer`는 페이지의 한 자리 위에 선다(`center`, `top`, `top-end`, `bottom-end`, `fill`). 웹에서는 레이어가 그 문서의 popover로 열리므로,
  화면을 처음 보이기 전에 화면의 루트가 문서에 붙어 있어야 한다.

## 패키지

- 웹: `make web`이 웹 패키지 전체를 파일 하나 `packages/ts/dist/web.js`와 `web.LICENSE.txt`로 쓴다. 앱은 자기 Makefile의 대상으로 복사하고
  손으로 복사하지 않는다([PRINCIPLES.ko.md](../PRINCIPLES.ko.md), 16). 이 파일은 `contracts`, `Screen`, `Live`, `Expander`, `Drawer`를 내보낸다.
- Go: 모듈 `github.com/polyspec/ui/packages/go`, cgo 없음. 계약은 `ComponentsContract`, `TokensContract`, `CatalogContract`로 들어 있고, 배치는
  패키지 `layout`이다.
- Rust: crate `polyspec-ui`. 계약은 `COMPONENTS`, `TOKENS`, `CATALOG`이고, 배치는 모듈 `layout`이다.

## 짧은 예

웹:

```js
import { contracts, Screen, Live, Expander, Drawer } from "./web.js";

const expander = new Expander(contracts.components, contracts.tokens);
const drawer = new Drawer(document, contracts.tokens, { icon: (name) => icons[name] }, { sans: "system-ui", mono: "monospace" });
const root = document.createElement("div");
root.className = "ui";
document.body.append(root); // 처음 보이기 전에, 레이어가 문서를 갖도록
let screen;
screen = new Screen("main", contracts.components, contracts.catalog, (told) => live.show(screen.element()), console.error);
const live = new Live(root, expander, drawer, (act) => screen.do(act));
screen.receive({ version: "1.0", createSurface: { surfaceId: "main", catalogId: contracts.catalog.catalogId, components, dataModel: data } });
live.show(screen.element());
```

Go:

```go
screen, err := kit.NewScreen("main", kit.ComponentsContract, kit.CatalogContract)
expander, err := kit.NewExpander(kit.ComponentsContract, kit.TokensContract)
session := kit.NewSession(expander, measure) // measure: 앱의 글자 재기
screen.Receive(message)                      // dataModel을 담은 createSurface 메시지
session.Show(screen.Element(), width, height)
session.Paint(canvas)                        // canvas: 앱의 kit.Canvas
```

Rust:

```rust
let mut screen = Screen::new("main", &components, CATALOG)?;
let expander = Rc::new(Expander::new(&components, &tokens)?);
let mut session = Session::new(expander, measure);
screen.receive(&[message]);
session.show(&screen.element().unwrap_or(Value::Null), width, height)?;
session.paint(&mut canvas)?;
```

## 검사

`make check`는 문서, 소스, 메시지를 검사하고, `make test`는 계약, Chrome의 모든 컴포넌트, 동작, Chrome·Go·Rust의 무작위 화면을 돌린다.
컴포넌트를 바꾼 다음에는 `make pieces`와 `make behavior`로 사례를 다시 쓴다.
