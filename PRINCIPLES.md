# Principles

[한국어](PRINCIPLES.ko.md)

1. **As if it were version 1.** The structure is chosen because it is right now. "It was there before" is no reason to keep anything.
2. **Rules first, and rules can be wrong.** Work follows a written rule. A rule that turns out wrong is corrected in its document first, with the reason.
3. **Nothing odd is carried along.** An oddity is corrected, or explained with evidence, before the work goes on.
4. **No tricks.** What cannot be reached by the proper way is not done; the reason is written down exactly.
5. **A problem is not solved with another problem.** No special case for one component, one screen or one language.
6. **Right before fast.** Speed counts only while the result stays right.
7. **One owner for each fact.** A value, a rule or a look is written in one place, and everything else reads it.
8. **The library knows no application.** No name, screen or rule of an application is in this repository.
9. **A claim needs its check.** "Works" and "the same" are said only together with the command that showed it.
10. **The history reads alone.** Documents, sources and commit messages state facts and reasons. They name no person, no conversation and no tool
    that wrote them, and they refer only to what a reader of this repository can open.
11. **One declaration, three drawings, one truth.** A screen is one A2UI declaration, and Chrome, Go and Rust draw it the same. Chrome is the
    truth: where Go or Rust differ, they are wrong, and the fix is in the rule they share, never in one screen.
12. **No rule that the official A2UI core lacks.** Limits, names and behavior of messages follow the official core, read in its code and not
    only in its schemas. A difference is written in the README with its reason.
13. **No calculation, no number for one case.** What CSS already does is done by CSS, and Go and Rust implement that CSS. A look is never
    adjusted by a number for one component or one host; text, for example, is placed by its glyphs as `text-box: trim-both cap alphabetic`
    places it, for every text alike.
14. **One default theme.** `contracts/ui/tokens.json` is the theme of the kit. An application states only the roles whose value differs,
    under the kit's own role names. No table of other names maps onto the roles.
15. **Composition before a new component.** A component is added only when no composition of the existing ones gives its look or behavior.
16. **One source, generated copies.** A copy of a contract, a bundle or a case is written by a target of a Makefile from its source, never by
    hand, and a check fails when it differs.
17. **Nothing left behind.** When a model changes, the old names, paths, copies and compatibility parts go in the same change.
