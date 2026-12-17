# Compatibility

[Documentation index](README.md)

The minimum supported toolchain is Go 1.27.0. The module has no runtime
third-party dependencies. Linux, macOS, and Windows are supported where the Go
standard library is supported; CI's primary environment is Linux.

The v3 compatibility contract includes exported Go API, sentinel relationships,
stable standard-rule codes, path rendering and JSON-pointer escaping,
declaration-order aggregation, deduplication identity, and transport field
names. Application translations, custom codes, benchmark timings, and
observation backend adapters are outside that contract.

The v3 module uses `github.com/faustbrian/go-validation/v3`. Its intentional
changes from v2 are documented in the [migration guide](migration.md#adopting-v3).
The released v1.2.0 API remains available at tag `v1.2.0`; it is historical
evidence, not the current v3 compatibility baseline.

v1.1.0 additively introduces terminal cancellation/deadline state and five
target-oriented adapter paths. Existing declarations and signatures remain.
The intentional behavioral correction is that `AsyncAll` and service `Chain`
no longer return success-equivalent reports after observing caller context
termination. Legacy and successor transport projections retain their existing
validation-finding shapes; applications route terminal outcomes before using
those projections.

Standards-backed compatibility is governed by the
[specification decision register](specification-decisions.md). A change to
pointer serialization, transport field names, status mapping, package-owned
extension data, or shared projection state requires a decision digest and
compatibility review. Generic URL, email, UUID, hostname, and IP rules are
package-defined syntactic profiles rather than external conformance claims.

The CI apidiff comparison is the mechanical exported-API check. It complements
behavior tests; it does not prove semantic compatibility by itself.

## Planned for v4

- `validationhttp.FromReport` keeps its fixed
  `https://validation.invalid/problem` type throughout v3. In v4 its default
  becomes `about:blank` (RFC 9457 Section 4.2.1), matching
  `FromReportWithOptions`.
