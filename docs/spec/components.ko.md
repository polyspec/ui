# 부품

[English](components.md)

`contracts/ui/components.json`은 모든 부품을 데이터로 담는다. 언어마다 필요한 코드는 조각 일곱 가지의 것이고, 부품의 것이 아니다.

부품에는 설명 `about`, 속성 `props`, 조각의 나무 `root`가 있다. 속성에는 `type`이 있고 `default`가 있을 수 있다. `choice`는 `values`를 나열한다.
종류: `text`, `number`, `boolean`, `icon`, `length`, `space`, `padding`, `choice`, `options`(`value`, `label`, `icon`, `note`의 목록), `blocks`(`kind`와
`runs`가 있는 문단), `child`, `children`, `action`.

`Surface`라는 이름의 컴포넌트는 없다. A2UI가 화면 전체를 그렇게 부른다.

## 조각

| 조각 | 뜻 |
| --- | --- |
| `box` | 다른 조각을 담는다. 바탕과 선이 있을 수 있다 |
| `text` | 글자, 또는 글자 토막 `runs` |
| `icon` | 한 색의 그림 |
| `field` | 입력하는 자리 |
| `image` | 사진 |
| `slot` | 부품의 `child`나 `children`이 들어갈 자리. `css`는 들어온 부품에 공간을 나눠 준다 |
| `view` | 앱이 직접 그리는 자리 |

조각에는 `css`가 있고 `when`, `each`, `variants`, `children`이 있을 수 있다.

## 값

값은 그대로 적거나 읽는다.

- `{"prop": "size"}`는 속성이다. `"map"`이 있으면 표에서 찾은 값이다.
- `{"item": "label"}`은 `each`의 현재 항목의 부분이다. `item.selected`는 항목의 `value`가 부품의 `value`와 같을 때 참이다.
- `{"color": "accent", "part": 0.15}`는 옅은 색이다. 뒤에 있는 것 위에 그 색을 그만큼 얹는다.
- `{"part": {"prop": "value"}}`는 공간의 몫이며 0부터 1까지다. `from`과 `to`가 있으면 그 사이에서 값이 선 자리이고, `rest`는 남은 몫이다.
- `{"hue": {"prop": "seed"}}`는 토큰 `hue`의 색이다. 글자의 코드 포인트를 더해 목록의 길이로 나눈 나머지가 자리다.
- `{"chosen": "label"}`은 `value`가 부품의 `value`와 같은 선택지의 부분이다.

`"each": "options"`가 있는 조각은 그 속성의 항목마다 반복한다. `when`이 있는 조각은 조건이 모두 참일 때만 있다. 조건은 속성, `item.` 부분, `state`
(`hover`, `focus`)를 값이나 값의 목록과 비교한다. `true`와 `false`는 무언가 들어 있는지를 묻는다. 변형은 적힌 순서대로 `css` 위에 덮는다.

## CSS

이름과 뜻은 CSS의 것이다. 길이는 격자 위의 포인트이고, `padding`과 `borderWidth`는 늘 CSS 순서의 네 변이다. `grid`라고 하지 않은 상자는 모두 flex다.
`margin`은 없다. 아래 낱말은 토큰을 가리키거나, CSS에서 속성 여러 개가 필요한 것을 대신한다.

| 낱말 | 뜻 |
| --- | --- |
| `textStyle` | `text`의 한 단계. 글자 크기와 줄 높이 |
| `borderRadius`, `fontWeight`, `fontFamily`, `boxShadow` | 토큰의 이름 |
| `borderColor`, `borderWidth` | 상자 가장자리 안쪽의 선. 마지막에 그리고 자리를 차지하지 않는다 |
| `divide` | 자식 둘 사이마다 그 색의 선. 자리를 차지하지 않는다 |
| `outline: focus` | 키를 받는 조각의 표시: 색 `focus`를 반만 칠한 2 point 선이며 선의 가운데가 조각의 가장자리이다. 조각의 모서리가 둥글면 선의 모서리도 둥글다 |
| `theme` | 조각과 그 안의 모든 것이 그 이름의 테마 색을 쓴다. 테마는 앱이 준다 |
| `userSelect: text` | 사람이 글자를 골라 복사할 수 있다. 다른 글자는 고를 수 없다 |
| `animation: turn` | 1초에 한 바퀴 |
| `gridTemplateColumns: {"repeat": 160}` | 최소 그 폭의 같은 열을 들어가는 만큼 |

그림과 아이콘은 조각의 상자를 채울 뿐 아무것도 밀지 않는다. 상자의 크기는 적힌 그대로이고, 그림이 오기 전이나 없을 때도 같다.

비활성 컴포넌트의 글자와 표시는 `muted`, 채운 바탕은 `raised`이며 포인터에 반응하지 않는다. 컴포넌트 전체를 투명하게 하는 낱말은 없다. 묶음의 투명도는
그리기 엔진마다 뜻이 다르다.

`weight`가 0이면 몫이 없는 것이다.

## 상자

Go와 Rust는 같은 조각을 같은 단어로 배치한다. `Place`가 조각마다 배치 패키지의 노드를 주고, 글자는 그리는 엔진이 잰다.
`tests/pieces/boxes.json`은 Chrome이 조각에 준 상자이고, 두 언어는 같은 상자를 내야 한다.

## 동작

`role`, `label`, `checked`는 보조 도구에 조각이 무엇인지 알린다. `checked`인 `listitem`은 목록에서 지금 고른 것이다. Host는 `role`이 있는 조각을 `label`로, 없으면 그 글로 보조 도구에 보이고,
`press`가 있는 그런 조각에 들지 않은 글도 페이지 순서대로 보인다. 보조 도구가 누르는 것은 사람이 누르는 것과 같다. `press`는 `action`을 실행하거나 속성을 쓴다. `"to": "not"`은 뒤집고, `"add"`와
`"take"`는 `max`까지 올리거나 `min`까지 내리고, 다른 `to`는 그대로 쓴다. 조각에는
누르면 쓸 값이 미리 들어 있어서 호스트는 쓰기만 한다. `open`은 속성의 선택지를 보여 하나를 고르게 한다. `drag`는 선 자리로 값을 정하고, `axis`가 있으면 포인트로 정한다. `value`는
선택지가 뜻하는 값이고, 비활성일 때도 남는다.
입력칸은 `set`이 가리키는 속성을 쓴다. `number`가 있으면 범위 안의 숫자만 쓰고, `enter`는 동작을 실행한다. `escape`는 층을 떠날 때 하는 일이다. `disabled`인 부품의
조각에는 이것들 대신 `disabled`만 있다. `anchor`는 층이 옆에 설 요소이고, `page`이면 페이지 전체다. 사람이 이것으로 하는 일은 [동작](behavior.ko.md)에 있다.

## 규칙

- 버튼처럼 글자를 감싸는 부품의 글자는 가운데로 정렬한다. 폭을 올리면서 남은 자리는 양쪽에 나뉜다.
- 글자 토막은 줄의 높이를 바꾸지 않는다.
- 부품의 크기는 놓인 곳에 따라 달라지지 않는다. 줄의 나머지를 차지할 부품에는 A2UI처럼 `weight`를 준다.
- 부품은 범용이다. 한 앱에 필요한 것은 그 앱이 이 부품들을 조합해 적는다.
- 조합으로 모양이나 동작을 낼 수 없을 때만 새 부품을 더한다.
