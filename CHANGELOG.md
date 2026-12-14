# Changelog

[한국어](CHANGELOG.ko.md)

## Unreleased
- The repository has principles, a plan and checks that run at every commit. (T1.1)
- The tokens are one contract: grid, space, text steps, corners, sizes and colors. (T1.2)
- The general components are data, and a test refuses every value outside the tokens. (T1.3)
- The web package turns components into pieces and draws them with one function. (T1.4)
- A gallery shows every component, and Chrome measures every box on the grid. (T1.5)
- Go turns components into the same pieces as the web, checked with 572 shared elements (T1.6)
- Rust turns components into the same pieces as the web, checked with the same elements, and reads numbers exactly (T1.7)
- Go and Rust draw the pieces on a canvas that an application gives, in the colors and the order of the web (T1.9)
- Random screens have the same boxes, lines, colors and words in Chrome, Go and Rust (T1.10)
- Go and Rust tell which piece is at a point and how far a piece scrolls (T1.12)
- A screen tells which event an element would give now, without the values that a person writes (T1.14)
