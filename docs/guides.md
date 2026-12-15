# Guides

[Documentation index](README.md)

## Typed structs

Typed plans do not use reflection:

```go
type User struct { Name string }
builder := structplan.New[User](validation.DefaultLimits())
_ = structplan.Add(builder, "name", func(user User) string { return user.Name },
	rules.RuneLength(2, 80))
plan, err := builder.Compile()
```

`Compile` snapshots the builder. Later additions do not mutate earlier plans.
Names must be unique and `MaxStructFields` applies.
Empty or oversized names and nil accessors, validators, builders, or caches
are rejected at construction. Accessor and validator panics become
field-local `validator_panic` findings without retaining panic payloads.

## Optional tags

```go
type User struct {
	Name  string `validate:"required,min=2,max=80"`
	Email string `validate:"required,email"`
}
plan, err := structplan.CompileTags[User](limits)
```

The grammar is comma-separated `required`, `email`, `min=N`, and `max=N`, or
the complete tag `-`. Compilation rejects empty entries, duplicate rules,
unknown rules, invalid non-negative integers, tagged inaccessible fields,
cycles, excessive depth, long tags, and too many fields. Untagged exported
structs and pointers are nested. Nil pointers make `required` fail and skip
non-required rules; non-nil tagged pointers validate their underlying value.
Dynamic interface values use their concrete value. Aliases use their
underlying kind. Arrays, maps, and slices use length and honor
`MaxCollectionSize`; integers, unsigned integers, and floats use numeric
bounds. Plans are
immutable. Rule/kind incompatibility can fail at validation instead of startup.
Runtime pointer/interface normalization detects cycles in constant space and
returns a field-local `cycle` finding before rule evaluation. It does not walk
whole object graphs or cap finite acyclic chains. `MaxDepth` still bounds only
compile-time structural depth. Required preserves non-nil pointer presence,
while non-required scalar rules normalize to the underlying value. `Cache` is
instance-owned, bounded, concurrency-safe,
and clearable; returned plans remain valid after Clear.

## Composition and cross-field rules

Use `All` for independent constraints and `Dependent` when later checks are
meaningful only after a prerequisite. `FieldsEqual`, `RequiredWhen`, and
`ExcludedWhen` receive typed accessors; field names are used only as output
paths. This prevents reflective lookup from reading the wrong field.

## Async and I/O validation

Implement `AsyncValidator[T]` for database, network, or queue checks. Call
`AsyncAll(ctx, validationContext, value, validators...)`; it runs no more than
`MaxCustomConcurrency` validators concurrently, stops scheduling after
cancellation, joins admitted work, and merges completed results in declaration
order. A callback-carried terminal does not cancel the shared caller or stop
admission while that caller remains active. Validators already running must
honor `context.Context`. Never hide I/O in `Validator[T]`.

## Errors

```go
if err := report.Err(); errors.Is(err, validation.ErrInvalid) {
	var invalid *validation.InvalidError
	if errors.As(err, &invalid) { /* inspect invalid.Report() */ }
}
```

Context termination has error-string precedence without erasing completed
findings:

```go
if err := report.Err(); err != nil {
	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return err // route through ordinary operation cancellation handling
	}
	if errors.Is(err, validation.ErrInvalid) {
		// Project findings only after context termination has been excluded.
	}
}
```

`Report.Empty()` and `Report.HasErrors()` remain findings-only queries; neither
is a complete success predicate for context-aware work.

Default formatting exposes only path, code, counts, and truncation. Causes and
parameters are available only through explicit accessors.

## Localization

Implement `validationtext.Catalog`. `Messages` passes locale, stable code, and
a defensive copy of safe parameters to the application catalog. Missing
messages remain empty. Translation cannot replace codes or paths.
`validationtext.English()` is a default catalog with an English sentence for
every built-in rule code; it answers for every locale and leaves custom codes
empty, so wrap it to choose other catalogs by locale.

## JSON-RPC, JSON:API, and HTTP

- `validationjsonrpc.InvalidParams(report)` from `adapters/jsonrpc` returns code
  `-32602` with ordered data,
  truncation, and report-level blocking state. Its `data` shape is package
  policy, not JSON-RPC-defined data.
- `validationjsonapi.Errors(report)` from `adapters/jsonapi` returns a document
  with error severity,
  source pointers, truncation, and report-level blocking state. Severity and
  aggregation metadata are package-owned JSON:API extensions. Callers must use
  paths that identify existing request values when producing a conforming
  JSON:API source pointer; a generic `Item` path does not do so.
- `validationhttp.FromReport(report)` from `adapters/http` returns a problem document;
  `WriteProblem` writes it with `application/problem+json`. This is an RFC
  9457-inspired integration shape, not a complete compliance claim.
  `FromReportWithOptions` adds a problem type that defaults to `about:blank`
  and an optional per-finding `message` from a `validationtext.Catalog`.
- `validationhttp.DecodeJSON(request, plan, options)` from `adapters/http`
  reads a bounded body, rejects unknown fields and trailing data, and
  validates with a caller-compiled plan in one call. Body failures are a
  `*DecodeError` whose `Status` is 413, 415 or 400; validation failures return
  the report and `report.Err()`. Name typed-plan fields after their JSON
  members so finding paths match the body; tag plans report Go field names.
  `RequireJSON` rejects non-JSON `Content-Type` values with 415. Without it, a
  cookie-authenticated handler needs separate CSRF protection, because a
  cross-site form can post a JSON body as `text/plain`. See the package
  documentation for a handler.

Apart from `DecodeJSON`, these packages do not read requests; none choose
routes or own transport control flow. Applications must route `ContextError`
before projecting findings.
`validationhttp.Hook[T]` is an optional router integration seam.
See the [specification decision register](specification-decisions.md) for the
exact source pins, selected behavior, and compatibility boundaries.

## Config and service boundaries

`validationconfig.CheckValue` from `adapters/config` implements the small
`Validate() error` contract used by configuration loaders.
`validationservice.Hook[T]` and `Chain` from `adapters/service` provide
cancellation-aware boundary validation without depending on service types.

## Custom validators and observation

Adapt a function with `ValidatorFunc[T]`. Function adapters contain validator
panics; arbitrary interface providers, config/observer collaborators and writer
operations can still panic or block. If an application validator is not
trusted, wrap it explicitly with
`IsolatePanics`; the panic payload is discarded. `validationobserve.Report`
emits code, severity, and operation only—never paths, parameters, causes, or
values. Applications still own label confidentiality/cardinality and observer
latency/concurrency; allowed label syntax does not classify data as safe.
