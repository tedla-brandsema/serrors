# Changelog

## Unreleased

- Added guided documentation, diagrams and CI checks for the programs and their published output.
- Restricted the profile response example to approved paths and operation names.
- Clarified when rendering runs and where cycle and collision handling stop.

## v0.2.0 · 2026-07-28

- [Wrap](README.md#use) is the sole constructor and returns a `*StructuredError`.
  To migrate older `New` calls, keep the operation, pass the cause and move
  structured data into attributes. For a message-only failure, provide an
  error such as a package-level sentinel.
- Nested structured causes retain their fields. Ordinary wrappers can
  contribute `via` and joined errors have indexed branches.
- `Value` renders mixed chains. `Attrs` flattens the group into dotted keys.
- Reserved keys are renamed on collision. Out-of-range `ErrAttr` values
  format as unknown keys.
- Added five runnable examples and documented [known limitations](KNOWN.md).

[Tagged source](https://github.com/tedla-brandsema/serrors/tree/v0.2.0)
· [Historical behavior](docs/behaviour-before.md)
