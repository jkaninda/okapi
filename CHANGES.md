# Changes

## v1.2.2 - 2026-12-14

### Fixes

- **Generic schemas over a slice no longer share a component with the element's.**
  `Response[[]Book]` was named `ResponseBook`, like `Response[Book]`, and the two
  were merged, so one of the operations documented the wrong `data`. A slice or
  array type argument now ends in `List`: `ResponseBookList`.
- **Components are merged only when their schemas are identical.** Two schemas with
  the same title and property names, such as same-named types from different
  packages, were merged even when their property types differed.

- **Types that share a name are registered under package-qualified names.** Two
  `Status` types from different packages were named `Status` and `Status1` in
  registration order; both are now qualified (`RecoveryStatus`, `ClusterStatus`,
  `ResponseRecoveryStatus` for a generic argument), so names are stable.
- **A recursive type is one component.** A pointer field's `nullable` and a field's
  `description` were written onto the referenced struct's shared schema, and each
  route or recursion that reached a recursive type registered its own copy
  (`Stack`, `Stack1`, `Stack2`, one of them nullable). Field keywords now stay on the
  field, and a struct type is registered once.
- **Operation ids derived from a summary are made unique.** Two routes with the same
  summary, such as one route group mounted under two prefixes, got the same id and
  failed `ValidateOpenAPI`; the second now ends in `-2`, as path-derived ids do.
- **`http.ResponseController` works on Okapi's response writer.** The writer had no
  `Unwrap` method, so `SetReadDeadline`, `SetWriteDeadline` and `EnableFullDuplex`
  returned `http.ErrNotSupported`, and a handler could not extend the server's
  `WriteTimeout` for a long response such as SSE or a large download. It now
  unwraps to the underlying writer.

### Features

- **`RouteDefinition.DefaultStatus`** sets the status `Response` is documented
  under when its struct sets no `Status`, so a create route can document `201`
  without `DocResponse`.

## v1.2.0 - 2026-10-26

### Breaking Changes

- **Deprecated functions and methods have been removed.** Each had a replacement, listed
  below; code still calling one of them no longer compiles.

  | Removed                                                   | Use instead                                         |
  |-----------------------------------------------------------|-----------------------------------------------------|
  | `Context.Params()`                                        | `Context.Param(name)` / `Context.PathParam(name)`   |
  | `Context.SendSSEvent(id, eventType, data)`                | `Context.SSESendEvent(id, eventType, data)`         |
  | `WithMuxRouter(router)`                                   | Nothing: Okapi manages its own router               |
  | `Okapi.GetContext()`                                      | The `*Context` passed to the handler                |
  | `Okapi.Shutdown(server, ctx...)`                          | `Okapi.Stop()` / `Okapi.StopWithContext(ctx)`       |
  | `Okapi.SPA(prefix, dir, cfg...)`                          | `Okapi.Web(prefix, dir, cfg...)`                    |
  | `Okapi.SPAFS(prefix, fsys, cfg...)`                       | `Okapi.WebFS(prefix, fsys, cfg...)`                 |
  | `DocErrorResponse(status, v)`, `Doc().ErrorResponse(...)` | `DocResponse(status, v)`, `Doc().Response(...)`     |
  | `DocOperationId(id)`                                      | `OperationId(id)`                                   |
  | `DocDescription(text)`                                    | `Description(text)`                                 |
  | `DocTag(tag)`, `DocTags(tags...)`                         | `Tag(tag)`, `Tags(tags...)`                         |
  | `DocDeprecated()`                                         | `Deprecated()`                                      |
  | `okapitest.AssertHTTPStatus(...)`                         | `okapitest.Request(t)...ExpectStatus(code)`         |
  | `okapitest.AssertHTTPResponse(...)`                       | `okapitest.Request(t)...ExpectStatus(code).ExpectBody(body)` |

- `DocSummary` and `DocHide` are kept and are no longer deprecated.
- The deprecated types and fields `SPAConfig`, `BasicAuthMiddleware`, `JWTAuth.SecretKey`,
  `JWTAuth.Algo` and `JWTAuth.ValidateRole` remain, still deprecated.
- **`NoRoute` and `NoMethod` handlers run after the global middleware**, as routes do, so
  404 and 405 responses are now access-logged and carry CORS headers. A global middleware
  that rejects a request (authentication, say) now answers before the 404 handler: an
  unauthenticated request to an unknown path gets that middleware's response instead of 404.
- **`BindQuery` and `BindForm` match fields by their `query` / `form` tag**, falling back to
  the JSON name as before. A field whose tag differs from its JSON name now binds from the
  tag name.
- **Every OpenAPI operation has an `operationId`.** Operations without one, and without a
  summary to derive it from, get one from their method and path (`get-books-id`), made
  unique with a numeric suffix. Declared ids are unchanged.
- **`Context.SetMaxMultipartMemory` applies to the current request only.** It used to
  change the limit for the whole application; use `WithMaxMultipartMemory` for that.

### Features

- **Typed routes.** `okapi.Get`, `Post`, `Put`, `Patch` and `Delete[I, O]` register a typed
  handler on an `*Okapi` or a `*Group` (both implement the new `RouteRegistrar`), bind and
  validate `I`, write `O`, and document both. Request and 2xx response documentation passed
  as options takes precedence over the inferred one.
- **The `400` of a binding failure is documented.** Routes served by `Handle`, `H`,
  `HandleIO` or a typed route document it, unless they declare their own, with the schema
  of the configured error handler: `ErrorResponse`, Problem Details, or no body for a
  custom handler.
- **Bind errors name the field and the input type.** Messages carry the full field path
  (`field Body.Lines[1].SKU is required`), a mistyped value is reported instead of bound as
  its zero value, and `Handle`, `H` and `HandleIO` answer with an `*okapi.BindError` whose
  `Input` holds the handler's input type for logs and custom error handlers.
- **Route inputs that can never bind are reported at registration.** A required path field
  missing from the route, a parameter whose type cannot be parsed from a string, or a `Body`
  no decoder can fill is logged as an error when the route is registered.
- **Any `Body` payload type binds.** A `Body` may be a slice, map, string or pointer to a
  struct, decoded from JSON, XML or YAML; payload types may have their own `Body` field.
  Elements of a slice of structs are validated.
- **OpenAPI documentation options:**
  - `DocRequestExamples`, `DocResponseExample` and `DocResponseExamples` (and `Doc()`
    methods) for single and named examples; `DocRequestExample` now takes effect.
  - `DocRequestContentType` overrides the inferred request media types.
  - `DocResponseHeaderFor` documents a header on one status; `DocResponseDescription`
    describes a response, or documents one without a body, such as a `204`.
  - `okapi.SchemaProvider` lets a type describe its own schema (decimals, custom IDs,
    `oneOf` unions).
- **OpenAPI validation and export.** The documents are validated on startup and problems are
  logged as a warning; `Okapi.ValidateOpenAPI()` fails a test instead, and
  `Okapi.OpenAPISpec()` / `OpenAPISpec30()` build the documents. `okapicli`'s
  `WithOpenAPICommand` adds an `openapi` command that writes the document as JSON or YAML,
  and `okapitest.AssertOpenAPIGolden` compares it with a golden file
  (`OKAPI_UPDATE_GOLDEN=1` updates it).

### Fixes

- **Request documentation** now matches what the binder reads:
  - Cookie parameters are documented, and response cookies no longer appear as request
    parameters.
  - Parameter schemas follow the field's Go type (`[]string`, `*int`, `uint`, `time.Time`)
    and keep their constraint tags (`enum`, `min`, `max`, `pattern`, `format`, `default`,
    `example`); `validate:"required"` marks a parameter required.
  - Path parameters read from a struct keep their description and constraints, and are
    merged with previously declared ones instead of replacing them.
  - Request types with `form` fields are documented as `multipart/form-data` or URL-encoded
    forms, with files as `string`/`binary`; a pointer `Body` is an optional body.
  - Slices of pointers, such as `[]*Book`, no longer document empty items.
- **Response documentation:**
  - A response struct's `Body` is documented under its `Status`, not always `200`.
  - A declared `500` is no longer replaced by the default one.
  - Headers from a response struct apply to its status only, and are valid OpenAPI (the
    header name is no longer repeated inside the header object).
  - A response struct with only `Status` and headers is documented.
- **OpenAPI configuration:**
  - `WithOpenAPIDocs` now applies `ExternalDocs` and `ComponentSchemas`.
  - A document using both bearer and basic auth declares both automatic schemes.
  - A license, contact or server that is not configured is left out instead of emitted
    empty and invalid.
  - `Extensions` on `License`, `Contact`, `Server` and `ExternalDocs` no longer panic.
  - Generic types get readable component names: `Page[models.Book]` is `PageBook`.
- **Binding:**
  - `BindQuery` and `BindForm` bind scalar fields; only `[]string` fields bound before.
    Slice fields take every value, split on commas, and `default` tags apply.
  - `ShouldBind` handles the `Body` field style, as `Bind` does.
- **`Context.Copy()`** keeps the application, so `Logger()`, `MaxMultipartMemory()` and
  `RealIP` work on the copy; both getters also fall back to defaults on a context without an
  application.
- **`NoRoute` and `NoMethod`** take effect as soon as they are set, also when serving Okapi
  as an `http.Handler` without starting it.
- **`ValidateAddr` accepts hostnames**, so `Start` no longer panics on `"localhost:8080"`.
- **`okapicli`:**
  - `CLI.Get` returns flag values; it always returned `nil`.
  - `FromStruct` writes parsed `time.Duration` values back on the top-level CLI.
  - The `openapi` command reports a failed close of the output file.

## v1.1.0 - 2026-10-17

### Security

- **`Next` no longer runs the handler after an abort.** The Abort helpers write the error
  response and return the write result, which is nil on success. A middleware that aborted
  and then went on to call `c.Next()` — directly, or through a helper whose nil return it
  took for "allowed" — still ran the rest of the chain, so the handler it had just refused
  executed behind the 403. Every Abort helper now marks the request, and `Next` runs no
  further handler once it is marked. The helpers' return values are unchanged.

### Features

- **`Context.IsAborted()`** reports whether an Abort helper has already answered the request.

### Notes

- A check inside a handler is not covered by the `Next` guard: the handler keeps running its
  own code after an Abort helper returns. Have the check return its refusal as an error and
  abort in the caller, or test `c.IsAborted()` after calling it.
- `Error*` response writers (`ErrorForbidden` and the rest) do not mark the request; only
  the Abort helpers do.

## v1.0.0 - 2026-09-26

### Security

- **CORS no longer pairs the `"*"` wildcard with credentials.** `writeHeaders` echoed the
  request's `Origin` verbatim alongside `Access-Control-Allow-Credentials: true` whenever
  the allow-list contained `"*"`, which is exactly the header pair the same-origin policy
  exists to prevent — any site could read authenticated responses on a visitor's behalf.
  `Origin: null` was reflected too. A request matched by the bare wildcard now receives
  the literal `"*"` and no credentials header, and `null` never matches. Named and pattern
  origins are unaffected. `Vary: Origin` is now also set when the origin is refused, so a
  shared cache cannot serve a header-less response to an allowed origin.
- **JWKS key sets are cached, the fetch is bounded, and key material is validated.**
  The key set was refetched on every token validation, so unauthenticated traffic drove
  one outbound request to the identity provider per inbound request. The fetch used the
  default `http.Client` (no timeout), never checked the response status, and read the body
  with no size limit. Key sets are now cached per URL with a TTL (`JWTAuth.JwksCacheTTL`,
  15 minutes by default) with rate-limited refreshes for unknown `kid`s and failing
  endpoints, and fetches use a dedicated client with a 5s timeout, require HTTP 200, and
  read at most 1 MiB. RSA moduli under 2048 bits, degenerate exponents, EC points that are
  not on their named curve, and keys whose `use`/`alg` is inconsistent with signature
  verification are now rejected.
- **`Context.ServeFileFromFS` no longer serves a file it just rejected.** The traversal
  guard wrote a 404 but had no `return` after it, so the file body was appended to the 404
  response. The guard now returns and matches `".."` as a path element rather than as a
  substring. `ServeFile`, `ServeFileAttachment` and `ServeFileInline` have no guard at all
  by nature — `http.ServeFile`'s `".."` precaution inspects only `r.URL.Path` — so the new
  `Context.ServeFileFrom(root, name)` provides a confined alternative for names derived
  from a request.
- **The claims-expression cache no longer races.** `ClaimsExpression` was compiled into a
  field on the shared `*JWTAuth` with an unsynchronised check-then-write, a data race
  inside an authorization decision. Compiled expressions now live in a package-level cache.
- **The default `http.Server` has timeouts.** Every timeout was zero, meaning "no limit",
  so a Slowloris client held a connection and its goroutine indefinitely.
  `ReadHeaderTimeout` now defaults to 10s and `IdleTimeout` to 120s, and
  `WithReadHeaderTimeout` is exposed. `ReadTimeout` and `WriteTimeout` remain unset so
  uploads and streaming responses are not cut off.
- **SSE `id` and `event` values are stripped of newlines.** Both were written raw, so an
  application deriving them from user input — a reflected `Last-Event-ID`, say — let an
  attacker forge additional fields or whole events in the stream.
- **The request binders apply a default size cap.** `BindJSON`, `BindXML`, `BindYAML` and
  `BindProtoBuf` read the body with no ceiling, and `BodyLimit` is opt-in. They now cap at
  8 MB by default, adjustable with `WithMaxRequestBody`; `BodyLimit` still takes precedence
  where installed.
- **The built-in template renderer now escapes HTML.** `okapi.Template` — the renderer
  behind `NewTemplate`, `NewTemplateFromFiles`, `NewTemplateFromDirectory`,
  `NewTemplateWithConfig` and `c.Render()` — was built on `text/template`, which performs
  no escaping. Any application rendering user-controlled data through the documented
  templating path had a reflected XSS hole, while `Context.HTML` and `Context.HTMLView`
  escaped correctly via `html/template`. The renderer now uses `html/template` and its
  contextual auto-escaping.
- **JWT tokens must now carry an `exp` claim.** `golang-jwt` validates `exp` only when it
  is present, so a correctly signed token that omitted it passed validation permanently,
  with no revocation path. `jwt.WithExpirationRequired()` is now passed by default, for
  both the middleware and `ValidateToken`. Issuers that deliberately mint non-expiring
  tokens can set the new `JWTAuth.AllowMissingExpiry`.
- **Authentication bypasses are closed.** An empty but non-nil `SigningSecret`, such as
  `[]byte(os.Getenv("JWT_SECRET"))` with the variable unset, configured HMAC with an empty
  key, so anyone could forge tokens; a zero-length secret now counts as unset.
  `JWTAuth.ValidateToken` accepted HMAC tokens signed with an empty key whenever the
  configuration used `RsaKey`, `JwksUrl` or `JwksFile`, and skipped `Audience`, `Issuer`,
  the algorithm allow-list and `ClaimsExpression`; it now runs exactly the middleware's
  checks. `BasicAuth` with an empty `Username` or `Password` admitted any request sending
  empty credentials; it now rejects every request and logs the misconfiguration.
- **Claims expressions no longer ignore what they cannot parse.** `ParseExpression`
  stopped at the first complete call, so ``Equals(`email_verified`, `true`) and
  OneOf(`role`, `admin`)`` checked only the first half and granted access. Trailing input
  is now a parse error, parse errors deny the request, and backtick values may contain `)`.
- **Group middleware applies to every route in the group.** `Group.Register` called the
  router directly and skipped the group's middlewares, including authentication, as well
  as the definition's documentation fields. `Group.Use` did not cover routes registered
  before it, and two groups built from the same middleware slice could run each other's
  middlewares. Group middlewares and `Group.Disable` are now resolved when a request is
  dispatched, through every parent group.
- **`RealIP` with trusted proxies no longer returns a client-controlled address.** It
  returned the leftmost `X-Forwarded-For` entry, which the client writes and proxies
  append to. It now walks the header from the right and returns the first address that
  is not a trusted proxy. A `WithTrustedProxies` list containing an invalid entry trusted
  every peer; it now trusts none and logs an error.
- **`WithTLS` takes effect.** Its configuration was stored and never read, so the server
  ran plain HTTP.
- **Errors returned by handlers are no longer sent to clients.** They were written as a
  `text/plain` 500 containing `err.Error()`, bypassing the configured `ErrorHandler`. They
  are now logged and answered through the `ErrorHandler` with a generic message. The JWT
  middleware likewise stopped putting token-parsing, claims-expression and JWKS network
  errors into the response `details`, and no longer logs the token.
- **Form and multipart bodies honour the request-body cap.** They were parsed from the raw
  body, so `WithMaxRequestBody` and the 8 MB default did not apply and large uploads
  spilled to disk without limit.
- **SSE data treats a lone `\r` as a line end**, as browsers do, so relayed text can no
  longer inject `id:`/`event:` fields or split an event.
- **Crashes and resource leaks on reachable inputs are fixed.** A recursive type in a
  documented request or response overflowed the stack at route registration. A
  `uniqueItems` slice of JSON objects, a `Respond` struct with an unexported field, `Any`,
  and an explicit OPTIONS route with CORS enabled all panicked. `SSEStream` spun writing
  empty events once its channel closed. `noDirListing` leaked file descriptors, and
  `StaticFS` served directory listings.
- **JWKS refreshes no longer storm a failing identity provider.** Once a cached set
  expired, every request refetched, serialised behind a 5s timeout. Refreshes are now
  rate-limited whether or not keys are cached, run one at a time without blocking requests
  that have a usable set, and an expired set is served for up to 15 minutes while the
  endpoint fails.

### Features

- **`WithTrustedProxies(cidrs ...string)`** restricts the `X-Forwarded-For` and
  `X-Real-IP` headers that `RealIP()` reads to connections originating from the given CIDR
  blocks. Any client can set those headers, so `RealIP()` is spoofable and must not be used
  for rate limiting, allow-lists or audit trails until this is configured. The default is
  unchanged, so existing proxy deployments keep working.
- **`WithReadHeaderTimeout(seconds int)`** and **`WithMaxRequestBody(bytes int64)`** expose
  the two new defaults described above.
- **`Substring(field, val...)`** is a new claims-expression function, carrying the
  substring behaviour `Contains` used to have for a single value.
- **`RouteDefinition.Disabled`** registers a route disabled, as `Route.Disable()` does: it
  answers `404 Not Found` and is left out of the OpenAPI document. It is read once, at
  registration, so it suits configuration and feature flags read at startup.
- **`Group.Any`** registers a group route matching every method, and `RouteDefinition.Method`
  accepts `ANY` (or `"*"`), which `RegisterRoutes` previously rejected as unsupported.

### Fixes

- **`WithCors` now installs the CORS handler, not just the preflight route.** Actual
  responses previously carried no `Access-Control-Allow-Origin`, so the browser blocked
  them after a preflight that had just said yes — headers appeared only if the user
  separately installed `Cors.CORSHandler` as middleware, which the documentation does not
  mention.
- **`Okapi.GetContext()` is documented and deprecated.** Its comment claimed it "returns
  the current context", but it hands back the single application-level `Context`: an empty
  request and a process-wide store shared concurrently by every goroutine. Since that store
  is where forwarded JWT claims land, mistaking it for the request `Context` leaks identity
  between users.
- **`DefaultErrorHandler`'s disclosure of internal error text is now documented.** It puts
  `err.Error()` into the response's `details` field, which for a JWKS-backed setup can
  include the JWKS URL and the underlying network error. Behaviour is unchanged; install a
  custom `ErrorHandler` to suppress it.
- **Leaving `JWTAuth.Audience` or `Issuer` unset no longer rejects every token.**
  `jwt.WithAudience` and `jwt.WithIssuer` are variadic, so passing an empty string
  registered `""` as the expected value and made the claim mandatory rather than
  unchecked. Both options are now only applied when the field is set — which is what
  their "Optional" documentation always claimed, and what the documented HS256 starter
  example needs in order to work at all.
- **Graceful shutdown drains in-flight requests.** The base context was cancelled before
  `http.Server.Shutdown`, so every handler using `c.Request().Context()` (a database
  query, an outbound call) failed on every deploy. Requests are now drained first and
  their contexts cancelled once draining finishes or the shutdown context expires;
  `SSEStream` and `SSEStreamWithOptions` return when shutdown begins.
- **`WithServer` keeps the server's timeouts.** `With` overwrote them with Okapi's own,
  mostly zero, values. Okapi's defaults now only fill fields that are zero.
- **`Start` and `Stop` no longer race** when called from different goroutines, as
  `okapicli.RunServer` does. `RunServer` also releases its signal handler when it returns,
  so SIGINT and SIGTERM terminate a process whose server failed to start.
- **Binding reports what went wrong.** Decode errors from JSON, XML, YAML and protobuf
  bodies were discarded: malformed JSON surfaced as `field X is required`, and a mistyped
  field bound as its zero value. They are now returned, wrapping the decoder's error, or
  `*http.MaxBytesError` for a body over the cap.
- **Binding sources have a fixed precedence.** Flat structs read their tag sources from a
  map, so which of a query and a header value won changed from request to request, and in
  `Body`-style structs an absent path parameter blanked a query value. Both now take the
  first non-empty value in the order param, path, query, form (flat structs), header,
  cookie.
- **`client`: exhausted retries return the last response intact.** Its body had already
  been drained and closed, so callers got `read on closed response body` instead of the
  status and error body.
- **OpenAPI documents `Any` routes** under get, post, put, patch and delete, and leaves out
  routes whose group is disabled.
- **Plain OPTIONS requests reach an `Any` route when CORS is enabled.** The preflight
  handler answered every OPTIONS request on the path with 204; only requests carrying
  `Access-Control-Request-Method` are treated as preflights now. A preflight for an `Any`
  route lists real method names in `Access-Control-Allow-Methods` instead of `*`.
- **The multipart binder uses the same source order as the other binders**: param, path,
  query, form, header. It tried headers first.
- **`JWTAuth.OnUnauthorized` is called when no signing key is configured**, as it is for
  any other rejected token.
- **`GenerateJwtToken` returns an error for an empty secret** instead of signing a token
  anyone could forge, and accepts nil claims.
- **`okapitest` builds on Windows.** `GracefulExitAfter`, which needs a process to signal
  itself, panics there with an explanation instead of failing to compile.
- **OpenAPI `example` values have the field's JSON type.** Examples were always strings,
  so `example:"1"` on an int produced `"example": "1"` and the 3.0 document failed
  validation. Numbers and booleans are now emitted typed, and slice, map, struct and `any`
  fields take the tag as JSON when it is valid JSON. A value that does not parse for its
  type stays a string.
- **OpenAPI schemas follow `encoding/json`'s embedding rules.** Fields promoted from
  unexported embedded structs were missing, an embedded struct with a json name was
  flattened instead of nested, `json:"-"` on an embedded struct was ignored, and a
  shadowed name could be listed twice in `required`.
- **The 3.1 OpenAPI document keeps `const` on every build.** Deriving the 3.0 document
  stripped the markers from schemas shared with the routes, so after the rebuild in
  `StartServer` the served 3.1 document never contained `const`. A schema shared by a
  route and a webhook also no longer leaks 3.1 syntax into the 3.0 document.

### Breaking Changes

- Templates rendered through `okapi.Template` are now escaped. Templates that
  deliberately emit markup must pass `template.HTML` (or `template.JS` / `template.URL`)
  values, which is the explicit opt-in `html/template` expects.
- Tokens with no `exp` claim are now rejected unless `JWTAuth.AllowMissingExpiry` is set.
- Applications that relied on the unset-`Audience` behaviour to reject all traffic will
  now accept correctly signed tokens. Set `Audience` and `Issuer` explicitly if you
  require those claims.
- **`Contains` with a single value no longer performs substring matching.** It set its
  array-membership flag only when given more than one value, so `Contains(`role`, `admin`)`
  was satisfied by `role="not-admin-at-all"`, `"badmin"` or `"administrator-readonly"` —
  a privilege-escalation path wherever any part of a role or scope is user-influenced. It
  now matches by equality at every arity. Expressions that relied on the substring
  behaviour must switch to the new `Substring`.
- **`AllowedOrigins: ["*"]` with `AllowCredentials: true` no longer sends credentials.**
  Configurations that need credentials must name their origins, exactly or by pattern.
- **RSA keys under 2048 bits from a JWKS are rejected.** Deployments whose identity
  provider still publishes 1024-bit keys will fail to validate tokens until it is updated.
- **Request bodies over 8 MB are rejected by the binders** unless `WithMaxRequestBody` or
  `BodyLimit` raises the ceiling.
- **`http.Server` now ships with a 10s `ReadHeaderTimeout` and a 120s `IdleTimeout`.**
  Set them to zero explicitly to restore unlimited behaviour.
- **The request body is detected only by a top-level field named `Body`.** A field tagged
  `json:"body"` under another name is now bound as ordinary payload data. Rename such
  fields to `Body`. Validation tags now also apply through pointer fields (`*string`,
  `*int`, …); a nil pointer skips value checks but still fails `required`.
- **Malformed, mistyped or over-cap request bodies now fail `Bind`** instead of binding
  partially and returning nil. An empty body is still accepted.
- **Multipart and url-encoded bodies are limited by `WithMaxRequestBody` (8 MB by default)
  or `BodyLimit`.** Applications accepting larger uploads must raise the cap. After a bind
  or form call, `c.Request().Body` is the capped reader.
- **Binding precedence changed for fields with several source tags:** the first non-empty
  value of param, path, query, form, header, cookie wins. In `Body`-style structs a
  cookie no longer beats the query, and a path tag no longer wins when the segment is
  empty.
- **Errors returned by handlers no longer reach the client.** The response is the
  `ErrorHandler`'s 500 with the message `Internal Server Error` and no details, and the
  error is logged. Respond with the `Abort*` helpers to choose the status and message.
- **Group middlewares and `Group.Disable` now apply to routes registered earlier and to
  subgroups created earlier.** `Group.Register` applies the group's middlewares, and a
  definition that names a `Group` is registered on that group, as `RegisterRoutes` does.
- **`JWTAuth.ValidateToken` enforces the middleware's full configuration** (`Audience`,
  `Issuer`, algorithms, `ClaimsExpression`, `ValidateClaims`, `ValidateRole`), accepts
  RSA- and JWKS-signed tokens, and returns the middleware's error messages.
- **An empty `SigningSecret`, or `BasicAuth` with an empty username or password, rejects
  every request.** A claims expression with unparsed trailing input denies every request.
- **JWT error responses repeat the message in `details`** (or the problem-detail `detail`)
  instead of the internal error.
- **`WithTrustedProxies` with an invalid entry trusts no proxy**, so `RealIP` returns the
  connection address until the list is corrected. With a valid list, `RealIP` returns the
  rightmost untrusted `X-Forwarded-For` address rather than the leftmost.
- **Shutdown drains before it cancels.** Handlers see `c.Request().Context()` cancelled
  only when the shutdown context expires, and `Stop()` without a deadline waits for
  in-flight requests to finish. `SSEStream` and `SSEStreamWithOptions` return nil when
  shutdown begins.
- **`WithTLS` makes the server serve HTTPS.** Applications that set it without usable
  certificates now fail to start instead of silently serving plain HTTP.
- **A server passed through `WithServer` keeps its non-zero timeouts**, and its zero
  `ReadHeaderTimeout` and `IdleTimeout` receive the 10s and 120s defaults.
- **`client` retry policies no longer retry non-idempotent requests** (POST, PATCH, …)
  unless the request carries an `Idempotency-Key` header or `RetryNonIdempotent` is set;
  a custom `ShouldRetry` no longer overrides this.
- **`okapicli.RunServer` treats a zero `ShutdownTimeout` as 30s** and no longer writes
  default `Signals` into the caller's `RunOptions`.
- **OpenAPI:** a route whose method the specification cannot represent (TRACE, custom
  verbs) is omitted instead of producing an empty path item, and recursive types are
  emitted as `$ref`s to their component. Schemas follow `encoding/json`'s embedding
  rules: an embedded struct with a json name is a nested property rather than flattened,
  `json:"-"` omits an embedded struct, `hidden:"true"` on an embedded field hides its
  promoted fields, and duplicate JSON names resolve as `encoding/json` resolves them.
  `example` values are emitted with the field's JSON type, which generated clients and
  snapshot tests of the document will notice.
- **Multipart requests bind with the shared source precedence** (param, path, query, form,
  header). A header no longer beats a form, query or path value for the same field.
- **`GenerateJwtToken` returns an error for an empty secret.** Callers that relied on it
  signing with an empty key must pass a real secret.
- **`JWTAuth.OnUnauthorized` now also runs when no signing key is configured**, where
  the middleware previously answered 401 directly.

## v0.11.0 - 2026-08-08

### Fixes

- **`r.PathValue` now works inside standard handlers.** Okapi's router captures path
  parameters into the request context, so `r.PathValue` — which reads what
  `http.ServeMux` registered — previously returned an empty string, and a handler moved
  over from `net/http` silently saw no parameters. `wrapHTTPHandler` now copies the
  captured parameters onto the request, for `HandleStd` and `HandleHTTP` on both the
  application and groups. `njia.Param` continues to work and remains the allocation-free
  accessor. The bridge costs one map allocation per request and is paid only by routes
  that use a standard handler and declare parameters; parameterless routes skip it and
  native handlers are unaffected.
- **`Group.HandleStd` now shares the single handler-conversion path.** It previously
  built its own adapter inline, which meant it would have missed the fix above and
  behaved differently from `Okapi.HandleStd`.

### Breaking Changes

- **The router now uses the native `github.com/jkaninda/njia` API instead of
  `github.com/jkaninda/njia/muxcompat`.** Routing, path variables, strict-slash redirects and
  `NotFound`/`MethodNotAllowed` handling are unchanged, so no application code needs to change.
  The one exception is the already-deprecated `WithMuxRouter` option: its parameter type is now
  `*njia.Router`, so callers still passing a `*muxcompat.Router` will no longer compile. The
  option is a no-op in spirit — Okapi manages its own router — and will be removed in a future
  release.

## v0.10.0 - 2026-07-27

### Breaking Changes

- **The router now uses `github.com/jkaninda/njia/muxcompat` instead of the archived `github.com/gorilla/mux`.**
  `muxcompat` is a drop-in replacement, so routing, path variables, strict-slash redirects and
  `NotFound`/`MethodNotAllowed` handling behave as before and no application code needs to change.
  The one exception is the already-deprecated `WithMuxRouter` option: its parameter type is now
  `*muxcompat.Router`, so callers still passing a `*mux.Router` will no longer compile. The option is
  a no-op in spirit — Okapi manages its own router — and will be removed in a future release.

## v0.6.2 - 2026-05-27

### Fixes

- **Response writers are now idempotent.** Once a response is committed (e.g., by an `Abort*` call),
  subsequent calls to `c.JSON`, `c.OK`, `c.XML`, `c.Text`, `c.Render`, `c.Data`, `c.Error`,
  `c.AbortNotModified`, etc. are silent no-ops instead of appending a second body to the wire.
  This fixes the double-response bug where a helper called `c.AbortBadRequest(...)` without
  propagating its return value and the caller then wrote a success body, producing two concatenated
  JSON objects in the response. Skipped writes emit a `Debug`-level log to aid troubleshooting.

## v0.6.0 - 2026-05-24

### Breaking Changes

- **OpenAPI 3.1 is now the default.** The default endpoints `/openapi.json` and `/openapi.yaml` (and the
  `/docs`, `/swagger`, `/redoc`, `/scalar` UIs) now serve OpenAPI **3.1** instead of 3.0. The 3.0 document
  is preserved at the version-pinned routes `/openapi-3.0.json` and `/openapi-3.0.yaml`. Consumers or tooling
  that require 3.0 should point at those routes.

### Features

- **Scalar API Reference UI**: a third built-in documentation UI alongside Swagger UI and ReDoc, served at
  `/scalar`.
- **Selectable `/docs` UI**: choose which UI is rendered at `/docs` via the `UI` field on `okapi.OpenAPI`
  (`okapi.SwaggerUI` (default), `okapi.RedocUI`, `okapi.ScalarUI`) or the chainable `WithDocUI(...)` method.
  Each UI also stays reachable at its own route (`/swagger`, `/redoc`, `/scalar`) regardless of the selection.
- **OpenAPI 3.1 support**: Okapi serves both an OpenAPI 3.1 / JSON Schema 2020-12 document and the original
  OpenAPI 3.0 document. The 3.1 spec is the default (`/openapi.json`, `/openapi.yaml`); the 3.0 spec is
  available at `/openapi-3.0.json` / `/openapi-3.0.yaml`. The 3.1 document is derived from the 3.0 base and adds:
    - type-array nullability (`type: ["string", "null"]`) for pointer fields (rendered as `nullable: true` in 3.0),
    - `jsonSchemaDialect`,
    - SPDX `License.Identifier` (new field on `okapi.License`),
    - `const` via a new `const:"value"` struct tag,
    - webhooks via the new `(*Okapi).Webhook(name, method, ...Doc options)` API.

## v0.5.0 - 2026-03-14

### Breaking Changes

- **Middleware signature changed**: `Middleware` type changed from `func(next HandlerFunc) HandlerFunc` to `func(*Context) error` (type alias for `HandlerFunc`). Middleware now calls `c.Next()` to pass control to the next handler instead of receiving `next` as a parameter.

  **Before:**

  ```go
  func RequestID() Middleware {
      return func(next HandlerFunc) HandlerFunc {
          return func(c *Context) error {
              id := c.Header(requestIDHeader)
              if id == "" {
                  id = uuid.New().String()
              }
              c.Set("request_id", id)
              c.Response().Header().Set(requestIDHeader, id)
              return next(c)
          }
      }
  }
  ```

  **After:**

  ```go
  func RequestID() Middleware {
      return func(c *Context) error {
          id := c.Header(requestIDHeader)
          if id == "" {
              id = uuid.New().String()
          }
          c.Set("request_id", id)
          c.Response().Header().Set(requestIDHeader, id)
          return c.Next()
      }
  }
  ```

- **`MiddlewareFunc`** is now also a type alias for `HandlerFunc`.

### New Features

- **`Context.Next()`**: New method on `Context` that executes the next handler in the middleware chain. This replaces the `next(c)` call pattern and simplifies middleware authoring.

### Migration Guide

To migrate existing middleware from v0.4.x to v0.5.0:

1. Remove the outer `func(next HandlerFunc) HandlerFunc` wrapper
2. Remove the inner `return func(c *Context) error` wrapper (flatten to a single function)
3. Replace all `next(c)` calls with `c.Next()`
4. Replace all `return next(c)` with `return c.Next()`

**Custom middleware before:**

```go
func myMiddleware(next okapi.HandlerFunc) okapi.HandlerFunc {
    return func(c *okapi.Context) error {
        // pre-processing
        err := next(c)
        // post-processing
        return err
    }
}
```

**Custom middleware after:**

```go
func myMiddleware(c *okapi.Context) error {
    // pre-processing
    err := c.Next()
    // post-processing
    return err
}
```

### Internal Changes

- Middleware chain execution replaced from function wrapping to slice-based handler chain (`buildHandlers()`)
- Updated all built-in middleware: `LoggerMiddleware`, `BasicAuth`, `BodyLimit`, `JWTAuth`, `RequestID`, `CORSHandler`, `handleAccessLog`
- Updated `UseMiddleware` adapters (standard `http.Handler` middleware compatibility) in both `Okapi` and `Group`
- Updated group middleware application in `add()`, `HandleStd()`, `HandleHTTP()`