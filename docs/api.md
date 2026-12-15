# API reference

[Documentation index](README.md)

The checked API snapshot is `api/baseline.txt`; `golib api check` detects any
change. Go package documentation remains the exhaustive symbol-level source.

The current snapshot uses `github.com/faustbrian/go-validation/v3` identities.
`api/v1.2.0.txt` preserves the unmodified released v1.2.0 snapshot from commit
`b47a4a3e5e5ca41b4f25dac570a74ac4516c73fd`, separately from the current-major
compatibility check.

## Root package

- `Validator[T]` and `ValidatorFunc[T]`: deterministic, side-effect-free
  validation. Function adapters contain panics and discard panic payloads.
- `Context`: immutable locale, operation, safe metadata, limits, and path.
- `Value[T]`: explicit `MissingState`, `NullState`, or `PresentState`.
- `Path` and `Segment`: fields, indexes, keys, generic items, and RFC 6901
  pointer-token serialization. The package does not evaluate pointers or
  implement JSON Patch.
- `Violation` and `Report`: ordered, deduplicated, bounded findings plus an
  optional immutable cancellation/deadline terminal state.
- `All`, `Any`, `Not`, `When`, and `Dependent`: typed composition.
- `AsyncValidator[T]`, `AsyncValidatorFunc[T]`, and `AsyncAll`: separate
  cancellation-aware I/O validation with bounded concurrency.
- `IsolateAsyncPanics`: containment for arbitrary async implementations;
  `AsyncAll` applies it automatically.
- `IsolatePanics`: containment for arbitrary `Validator[T]`
  implementations; function adapters are contained automatically.

`Report.Empty` and `Report.HasErrors` describe findings only. For complete
success, use `Report.Err() == nil`. `ContextReport` snapshots one
`context.Context` terminal state without retaining the context or its custom
cause. `Report.ContextError` returns the exact standard sentinel. `Report.Err`
returns `*ContextError` before `*InvalidError`; partial terminal reports remain
discoverable as both the context sentinel and `ErrInvalid` with `errors.Is`,
and both structured report projections remain available through `errors.As`.
`ErrLimitExceeded`, `ErrInvalidLimit`, and
`ErrValidatorPanic` are stable root sentinels. `ErrInvalidViolation` marks a
custom diagnostic rejected for invalid severity, code, parameters, UTF-8, or
control characters. `structplan.ErrInvalidPlan` classifies malformed typed
plan or cache construction.

## Subpackages

- `rules`: reusable typed validators. See the [rule catalog](rules.md).
- `structplan`: reflection-free typed plans and optional strict tag plans.
- `adapters/jsonrpc` (`validationjsonrpc`): JSON-RPC 2.0 `-32602`
  invalid-params projection with
  package-defined data, severity, truncation, and report-level blocking state.
- `adapters/jsonapi` (`validationjsonapi`): JSON:API documents, error objects,
  source pointers,
  and package-defined severity, truncation, and blocking metadata.
- `adapters/http` (`validationhttp`): RFC 9457-inspired problems,
  router-neutral hooks and the bounded `DecodeJSON` decode-and-validate
  helper; it does not claim a complete RFC 9457 implementation.
- `adapters/config` (`validationconfig`): the small `Validate() error` config
  contract.
- `adapters/service` (`validationservice`): cancellation-aware service hooks
  and chains.
- `validationobserve`: bounded labels without paths, values, or parameters.
- `validationtext`: bounded, panic-safe, control-free, HTML-escaped
  application message catalogs that cannot alter machine path or code, and the
  default `English` catalog for every built-in rule code.
- `validationtest`: fixtures, consumer assertions, conformance tables, and
  mutation helpers.

The original `validationconfig`, `validationhttp`, `validationjsonapi`,
`validationrpc`, and `validationservice` paths remain in the v3 module with
their retained declarations and projection shapes. Their v3 named types are
distinct from published v1 and v2 types. The retained service chain receives the same
security and cancellation corrections as its successor. These paths are
deprecated in favor of the target
paths above and remain supported for the longer of 180 days after successor
public availability and two published stable minor releases.

See the [source documentation audit](source-documentation-audit.md) for the
source-grounded contracts, variants, existing limitations and selected proof.
All exported APIs have Go documentation. The core has no global registry and
no package-owned mutable singleton. Exact standards boundaries are recorded in
the [specification decision register](specification-decisions.md).
