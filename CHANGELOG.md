# Changelog

## [v0.8.2](https://github.com/monkescience/testastic/compare/v0.8.1...v0.8.2) (2026-12-25)

### Bug Fixes

- **binary:** honor run timeouts when stdin is blocked ([8d68117](https://github.com/monkescience/testastic/commit/8d68117fa115e52b4297718c371b724542d22cdc))

## [v0.8.1](https://github.com/monkescience/testastic/compare/v0.8.0...v0.8.1) (2026-12-20)

### Features

- **html:** add HTMLFragment option for fragment assertions ([13a00c7](https://github.com/monkescience/testastic/commit/13a00c778672ec0dcbc9074906a565e87e81391c))

### Bug Fixes

- **html:** preserve significant whitespace in HTML diffs and updates ([c2b618f](https://github.com/monkescience/testastic/commit/c2b618f16e8a4ffaf82fb44d5ef10ced7a8c35c3))
- **html:** quote HTML attribute matchers containing double quotes ([983baf2](https://github.com/monkescience/testastic/commit/983baf22e7a1f156de9abb0ea58e6c2f96201249))
- **html:** preserve attribute namespaces in comparison and rendering ([f51988b](https://github.com/monkescience/testastic/commit/f51988bc930c714955311cd79f59bc87a85632ce))
- **html:** preserve top-level HTML comments without a doctype ([d48fd4c](https://github.com/monkescience/testastic/commit/d48fd4cac249d335e36bdc990a6aeed0f481b237))
- **diff:** omit ignored array paths from JSON and YAML failure diffs ([258c2bd](https://github.com/monkescience/testastic/commit/258c2bdc4f8890a01b02d37877510b8439ff32b4))
- **matcher:** report map-key error for matchers in JSON object keys ([8fd7aa6](https://github.com/monkescience/testastic/commit/8fd7aa652efbecce19e9383b6db51a222915bcec))
- **matcher:** prevent panic on overlapping quoted JSON matchers ([585b3ad](https://github.com/monkescience/testastic/commit/585b3ad1483df238dfa36cac010cc3a1956ca203))
- **matcher:** accept tabs and multiple spaces in matcher expressions ([50679bd](https://github.com/monkescience/testastic/commit/50679bdd597f522215f0d48602b4454ce923d604))
- **coverage:** batch subprocess coverage inputs and handle comma paths ([ac1dd48](https://github.com/monkescience/testastic/commit/ac1dd48ce1da01cb0dc3217805d520654f91d28c))
- **process:** enforce case-insensitive GOCOVERDIR guard in WithEnv ([d46743d](https://github.com/monkescience/testastic/commit/d46743d6f1cc25b9dc2a1049609f7308a40e4348))
- **update:** preserve golden file permissions and default to 0644 ([fa9055d](https://github.com/monkescience/testastic/commit/fa9055db7a22c9e2deeb6918422a88432c345e15))
- **yaml:** unescape single- and double-quoted YAML matcher expressions ([ffffdba](https://github.com/monkescience/testastic/commit/ffffdbaf7705164bd106ee25f43994a222435d79))

## [v0.8.0](https://github.com/monkescience/testastic/compare/v0.7.0...v0.8.0) (2026-12-19)

### ⚠ BREAKING CHANGES

- **process:** fail fast on invalid HTTPCheck ports and reject redirects ([e4beb5a](https://github.com/monkescience/testastic/commit/e4beb5aff31bb472f56ddc34b6fddaae9dc80b22))
  > - `HTTPCheck` no longer follows HTTP redirects (`3xx` responses now return `false`). Point `HTTPCheck` at an endpoint that returns a direct `2xx` status code, or use `ReadyCheckFunc` if redirect following is required.
  > - Passing an out-of-range port (`<= 0` or `> 65535`) to `HTTPCheck` now fails `Binary.Start` immediately during startup validation instead of waiting for `WithReadyTimeout`.
  > - `HTTPCheck` now relies on the readiness context directly instead of enforcing a hardcoded 1s per-probe client timeout.
- **options:** validate option paths and document HTML sibling matching ([6204d45](https://github.com/monkescience/testastic/commit/6204d45a5399582e36400ce839b95130e3a18777))
  > - `IgnoreAttributeAt` now fails the assertion fatally when given a malformed entry (missing `@`, empty path before `@`, or empty attribute name after `@`) instead of silently ignoring it.
  > - `IgnoreArrayOrderAt` now fails the assertion fatally when given an empty string or a path that is not `$`-rooted (such as a bare field name like `"items"`). Update any bare field names to `$`-rooted paths such as `"$.items"`, `"$[0]"`, or `"$"`.

### Features

- **matcher:** match booleans in oneOf and clarify matcher semantics ([c0bd705](https://github.com/monkescience/testastic/commit/c0bd7056cfb898d3bf620608f6776791aaa39e18))

### Bug Fixes

- **process:** fail fast on invalid HTTPCheck ports and reject redirects ([e4beb5a](https://github.com/monkescience/testastic/commit/e4beb5aff31bb472f56ddc34b6fddaae9dc80b22))
- **assert:** handle typed-nil errors safely in error assertions ([c7a59ab](https://github.com/monkescience/testastic/commit/c7a59ab2b20b63d0894d7ce7f2f0a0ac172c2371))
- **options:** validate option paths and document HTML sibling matching ([6204d45](https://github.com/monkescience/testastic/commit/6204d45a5399582e36400ce839b95130e3a18777))
- **process:** resolve relative executable paths in NewBinary ([c0935f5](https://github.com/monkescience/testastic/commit/c0935f5969c6f93a8f0fd252d1ea8d36b1085c85))

## [v0.7.0](https://github.com/monkescience/testastic/compare/v0.6.0...v0.7.0) (2026-12-19)

### ⚠ BREAKING CHANGES

- **update:** replace failing matchers with actual values on update ([a57bf72](https://github.com/monkescience/testastic/commit/a57bf721e9365d5e0c7d010806539fbff75beee8))
  > - `AssertJSON` and `AssertYAML` now replace failing matchers (whole-value, embedded, unordered-array, and root-level) with the actual value during golden-file updates (`Update()`, `TESTASTIC_UPDATE=true`, or `-update`), matching `AssertHTML` and `AssertFile` so follow-up test runs pass immediately. Passing matchers and `{{ignore}}` remain preserved.
  > - Tests that relied on `AssertJSON` or `AssertYAML` keeping a matcher that rejected the new actual value will now see that matcher replaced by the actual value. Review `git diff` after running updates to restore or adjust matchers when a mismatch was unintentional, or use `{{ignore}}` to skip validation unconditionally.

### Features

- **diff:** window large document diffs and add context options ([8694bac](https://github.com/monkescience/testastic/commit/8694bac36a359e9483ae2a60bc9234dd507de137))
  > - Document failure diffs (`AssertJSON`, `AssertYAML`, `AssertHTML`, `AssertFile`, and their `Require*` counterparts) now automatically collapse unchanged regions into unified diff hunks (`@@ -start,count +start,count @@`) with 3 lines of context when expected or actual content exceeds 50 lines. Documents up to 50 lines continue rendering in full.
  > - Added `WithDiffContext(lines int)` to customize the context window size and `FullDiff()` to always render every unchanged line regardless of document size.
- **assert:** accept defined string and byte-slice inputs ([fd914e5](https://github.com/monkescience/testastic/commit/fd914e56e92838a004bfc6bbe974ddf6bab796b3))

### Bug Fixes

- **process:** prevent nil-receiver and post-fatal panics ([473b6ee](https://github.com/monkescience/testastic/commit/473b6eebfad31d95be9b7861e8cf93857644d325))
- **process:** avoid duplicate readiness logs and preserve late panics ([dfdbf2d](https://github.com/monkescience/testastic/commit/dfdbf2dde33d2edbde951164200b2d709d9f9a3f))
- **update:** replace failing matchers with actual values on update ([a57bf72](https://github.com/monkescience/testastic/commit/a57bf721e9365d5e0c7d010806539fbff75beee8))
- **assert:** fail fatally on invalid ErrorAs target ([70759c1](https://github.com/monkescience/testastic/commit/70759c1ac6dd49d28860e9c3fdadff0a07951a11))
- **assert:** align Eventually timeout messages and error color ([5010b26](https://github.com/monkescience/testastic/commit/5010b26dec30d3709ce7dc05d0763e23ce3d27e3))
- **diff:** show matcher descriptions for missing JSON and YAML nodes ([1555120](https://github.com/monkescience/testastic/commit/155512088601e656d685335a0c3429db85eab6c8))
- **color:** honor falsy FORCE_COLOR/CI, stdout TTY, and live env ([1050ca7](https://github.com/monkescience/testastic/commit/1050ca74808863412bc6448ff135d35b0f75e876))
- **process:** validate BuildBinary importPath and build args ([6b20825](https://github.com/monkescience/testastic/commit/6b208256d206c145f4ec3eb8c4dc39086452158c))

## [v0.6.0](https://github.com/monkescience/testastic/compare/v0.5.0...v0.6.0) (2026-12-19)

### ⚠ BREAKING CHANGES

- **process:** support WithCoverDir in RunWithOptions and RunResult ([cca453a](https://github.com/monkescience/testastic/commit/cca453aa04b5c65c58f6b81d47b7053f0b8b4c06))
  > - `WithCoverDir` now returns `CoverDirOption` (embedding `ProcessOption` and `RunOption`) instead of `ProcessOption`, so it works with both `Binary.Start` and `Binary.RunWithOptions`. Ordinary call sites keep compiling, while code referencing `WithCoverDir` as `func(string) ProcessOption` or type-asserting it must update to `CoverDirOption`.
  > - `RunResult` now includes a `CoverDir` field with the resolved coverage directory for the run. Update any unkeyed `RunResult{...}` struct literals to keyed literals.
  > - Missing directories passed to `WithCoverDir` are now created automatically before launching the subprocess, failing the test fatally if creation fails.
- **process:** inherit process working directory by default ([120f157](https://github.com/monkescience/testastic/commit/120f157bf636587a52d94e1a5894dd433bf1cdfe))

### Features

- **process:** support WithCoverDir in RunWithOptions and RunResult ([cca453a](https://github.com/monkescience/testastic/commit/cca453aa04b5c65c58f6b81d47b7053f0b8b4c06))

### Bug Fixes

- **compare:** bound numeric comparison against extreme exponents ([6f08704](https://github.com/monkescience/testastic/commit/6f0870468673ef77475fc46080358c8c400ad5e3))
- **process:** bound post-cancel WaitDelay in Binary.RunWithOptions ([50a8273](https://github.com/monkescience/testastic/commit/50a82733fd613f2c04b205739447843530ecbbfd))
- **process:** inherit process working directory by default ([120f157](https://github.com/monkescience/testastic/commit/120f157bf636587a52d94e1a5894dd433bf1cdfe))
- **assert:** disambiguate DeepEqual output and show unexpected map keys ([fb11b2d](https://github.com/monkescience/testastic/commit/fb11b2dcf9d2b5a85bd52368ed6bdc34dd51cf08))
- **matcher:** validate anyURL using net/url ([281871b](https://github.com/monkescience/testastic/commit/281871b76ba264cb9fc89817394aa8ddf4645a6d))

## [v0.5.0](https://github.com/monkescience/testastic/compare/v0.4.8...v0.5.0) (2026-12-18)

### ⚠ BREAKING CHANGES

- **matcher:** drop RegisterMatcher, add delimiters, and fix engines ([ba5ffd4](https://github.com/monkescience/testastic/commit/ba5ffd4566139dc1e65f9b28255d391e0b38b9a6))
  > - Removed the global `RegisterMatcher` function. Pass custom matchers per assertion with `WithMatcher(name, factory)` instead:
  >
  > ```go
  > // Before
  > testastic.RegisterMatcher("currency", currencyFactory)
  > testastic.AssertJSON(t, "expected.json", actual)
  >
  > // After
  > testastic.AssertJSON(t, "expected.json", actual,
  > 	testastic.WithMatcher("currency", currencyFactory),
  > )
  > ```
  >
  > - `IgnoreFields` is now scoped to `AssertJSON` and `AssertYAML` only. On `AssertHTML`, replace `IgnoreFields` with `IgnoreElements(tags...)` or the new `IgnoreElementAt(paths...)` option.
  > - Unregistered `-update` command-line arguments are no longer read from `os.Args`. Set `TESTASTIC_UPDATE=true`, register a `-update` flag, or pass `testastic.Update()` instead.
  > - Matchers placed in JSON object keys or YAML map keys, and trailing invalid tokens inside `{{regex ...}}` or `{{oneOf ...}}`, now fail with a parse error instead of matching literally or silently ignoring extra tokens.
  > - Added `DisableMatchers()` and `WithDelimiters(left, right)` for asserting files that contain literal `{{...}}` template syntax.
- **process:** validate port bounds, readiness checks, and workdir ([643336f](https://github.com/monkescience/testastic/commit/643336fdff5272df243b4c4ba08b60ea1bf0d28e))
  > - `WithPort` now fails the test fatally when given a port outside `1..65535` instead of silently leaving `Process.URL()` empty.
  > - `HTTPCheck` now fails when given a port outside `1..65535` and automatically prepends a leading `/` to paths that omit it.
  > - `RunWithCoverage` now fails before running tests when `outputPath` is empty or whitespace.
- **assert:** make EventuallyNil generic and fail fatally on misuse ([146063d](https://github.com/monkescience/testastic/commit/146063dc29b3f61527877e114e2b06225cb64598))
  > - `EventuallyNil`, `EventuallyNotNil`, `RequireEventuallyNil`, and `RequireEventuallyNotNil` are now generic (`func[T any](tb testing.TB, getValue func() T, timeout time.Duration, opts ...EventuallyOption)`), allowing typed getters without `func() any` wrappers. Update any function-value references that expect the non-generic signature.
  > - `Panics` and `NotPanics` now fail fatally on a `nil` callback instead of panicking or silently passing.
  > - `Eventually*` helpers now fail fatally when given a `nil` callback, a non-positive timeout, or a negative `WithInterval` duration.
- **process:** append repeated env and arg options instead of replacing ([9db9008](https://github.com/monkescience/testastic/commit/9db900876ffa29d3467ab0a0f9c5751859129492))
  > Repeated `WithEnv`, `WithArgs`, and `WithBuildArgs` calls now append values in order instead of replacing earlier calls. Remove earlier options or consolidate into one call if you relied on last-wins replacement.
- **process:** unify Binary.Start context and shared process options ([2c9b6a2](https://github.com/monkescience/testastic/commit/2c9b6a213b93c8bf0023aa0130582fafbf530a35))
  > - `Binary.Start` drops its leading `ctx` parameter and derives its context from `tb.Context()`:
  >
  > ```go
  > // Before
  > proc := bin.Start(ctx, t, check, opts...)
  >
  > // After
  > proc := bin.Start(t, check, opts...)
  > ```
  >
  > - Replace `WithRunEnv` with `WithEnv` (returns `EnvOption`, shared by `Binary.Start` and `Binary.RunWithOptions`).
  > - Replace `WithRunWorkDir` with `WithWorkDir` (returns `WorkDirOption`, shared by `BuildBinary`, `BuildBinaryMain`, `Binary.Start`, and `Binary.RunWithOptions`).
- **matcher:** add WithMatcher, validate names, and unexport built-ins ([21e0789](https://github.com/monkescience/testastic/commit/21e0789af4dbfb36402c77d54f97ea1de0cbc0b1))
  > - Unexported the 11 built-in matcher constructors (`AnyString`, `AnyInt`, `AnyFloat`, `AnyBool`, `AnyValue`, `Ignore`, `Regex`, `OneOf`, `AnyUUID`, `AnyDateTime`, `AnyURL`). Use template placeholders such as `{{anyString}}` and ``{{regex `...`}}`` in expected files instead.
  > - Custom matcher names in `RegisterMatcher` (and the new per-assertion `WithMatcher`) must match `^[A-Za-z_][A-Za-z0-9_-]*$` and cannot override built-in matcher names (including `regex` and `oneOf`). Invalid registrations now panic in `RegisterMatcher` and fail fatally in `WithMatcher`.
  > - Built-in matchers always resolve before custom matchers, and bare `{{regex}}` or `{{oneOf}}` without arguments now return syntax errors instead of looking up a custom matcher.
- **assert:** simplify document signatures and drop redundant aliases ([f0f118d](https://github.com/monkescience/testastic/commit/f0f118dba6fee884de18e9b667fdb8b7e402d0ae))
  > - `AssertJSON`, `AssertYAML`, `AssertHTML`, and `AssertFile` now accept `actual any` instead of `[T any]`. Remove any explicit type arguments such as `AssertJSON[string](...)`.
  > - Replace `EventuallyTrue` with `Eventually`.
  > - Replace `StringEmpty` and `StringNotEmpty` with `Empty` and `NotEmpty`.
  > - `IgnoreArrayOrderAt`, `IgnoreChildOrderAt`, and `IgnoreAttributeAt` now accept variadic `...string` paths (existing single-string calls continue to work).
- **options:** unify assertion options and add WithMessagef ([9d2cc1f](https://github.com/monkescience/testastic/commit/9d2cc1f850fa46556a148749dbaf09c3175a3e63))
  > Assertion options now share sealed interfaces (`DocumentOption`, `AssertOption`, `EventuallyOption`, and `MessageOption`).
  >
  > - Replace `testastic.Message("...")` with `testastic.WithMessage("...")` or `testastic.WithMessagef(format, args...)`.
  > - Replace trailing `msgAndArgs ...any` on general and collection assertions with `WithMessage` or `WithMessagef`:
  >
  > ```go
  > // Before
  > testastic.Equal(t, want, got, "user %s mismatch", id)
  >
  > // After
  > testastic.Equal(t, want, got, testastic.WithMessagef("user %s mismatch", id))
  > ```
  >
  > - Replace any references to the `Option` type with `DocumentOption`.

### Features

- **matcher:** drop RegisterMatcher, add delimiters, and fix engines ([ba5ffd4](https://github.com/monkescience/testastic/commit/ba5ffd4566139dc1e65f9b28255d391e0b38b9a6))
- **assert:** make EventuallyNil generic and fail fatally on misuse ([146063d](https://github.com/monkescience/testastic/commit/146063dc29b3f61527877e114e2b06225cb64598))
- **process:** unify Binary.Start context and shared process options ([2c9b6a2](https://github.com/monkescience/testastic/commit/2c9b6a213b93c8bf0023aa0130582fafbf530a35))
- **matcher:** add WithMatcher, validate names, and unexport built-ins ([21e0789](https://github.com/monkescience/testastic/commit/21e0789af4dbfb36402c77d54f97ea1de0cbc0b1))
- **assert:** add fatal Require* assertion variants ([6782937](https://github.com/monkescience/testastic/commit/678293798902fd1b64fd7fb8b0d0cf204b911b29))
- **assert:** simplify document signatures and drop redundant aliases ([f0f118d](https://github.com/monkescience/testastic/commit/f0f118dba6fee884de18e9b667fdb8b7e402d0ae))
- **options:** unify assertion options and add WithMessagef ([9d2cc1f](https://github.com/monkescience/testastic/commit/9d2cc1f850fa46556a148749dbaf09c3175a3e63))

### Bug Fixes

- **process:** validate port bounds, readiness checks, and workdir ([643336f](https://github.com/monkescience/testastic/commit/643336fdff5272df243b4c4ba08b60ea1bf0d28e))
- **deps:** update module golang.org/x/net to v0.65.0 (#181) ([9522197](https://github.com/monkescience/testastic/commit/95221974cc85eef45d84050d7f2b3d175b38842c))
- **process:** append repeated env and arg options instead of replacing ([9db9008](https://github.com/monkescience/testastic/commit/9db900876ffa29d3467ab0a0f9c5751859129492))
- **update:** recommend TESTASTIC_UPDATE=true for missing expected files ([b4d5b02](https://github.com/monkescience/testastic/commit/b4d5b02d7840c0f9a06bfb92e96ca655ef23027f))
- **html:** preserve matchers on update and filter diagnostic HTML diffs ([5a1b639](https://github.com/monkescience/testastic/commit/5a1b6397f19c453fd068f82465278ac943864dc3))
- **file:** preserve matchers when updating expected text files ([887b70d](https://github.com/monkescience/testastic/commit/887b70de59e974d8309471aff1a14903c53769e8))
- **assert:** report MapEqual differences in deterministic key order ([af77ed4](https://github.com/monkescience/testastic/commit/af77ed4fce01bb2206354dde60d366aba1868291))

## [v0.4.8](https://github.com/monkescience/testastic/compare/v0.4.7...v0.4.8) (2026-12-11)

### Bug Fixes

- **deps:** update module golang.org/x/net to v0.64.0 [security] (#173) ([596ae9f](https://github.com/monkescience/testastic/commit/596ae9f69240a71dc4face283e1336cc8191db83))
- **deps:** update module golang.org/x/net to v0.63.0 (#167) ([dc03b70](https://github.com/monkescience/testastic/commit/dc03b705241783e3919c5cfb99aaebe3ff797083))
- **deps:** update module golang.org/x/term to v0.48.0 (#160) ([c9f370e](https://github.com/monkescience/testastic/commit/c9f370e3a7806b82a5cc121422c86c5c1d7be639))
- **deps:** update module golang.org/x/net to v0.62.0 [security] (#141) ([8abd422](https://github.com/monkescience/testastic/commit/8abd422c3ebffd9b6dcbb98847abeeb70fd0a270))
- **deps:** update module golang.org/x/net to v0.61.0 (#131) ([fb4bafe](https://github.com/monkescience/testastic/commit/fb4bafe46e93d4457c9b648730a65b55ce5670cf))
- **deps:** update module golang.org/x/net to v0.60.0 [security] (#124) ([2ebdab3](https://github.com/monkescience/testastic/commit/2ebdab3492ef2ac36eec2d17fc95cfbf44b13b96))
- **deps:** update module golang.org/x/net to v0.59.0 (#112) ([64a30db](https://github.com/monkescience/testastic/commit/64a30db67cc1016661dc37034909d5d328163f56))

## [v0.4.7](https://github.com/monkescience/testastic/compare/v0.4.6...v0.4.7) (2026-09-05)

### Performance Improvements

- short-circuit simple object matching and skip redundant tree copies ([70abf1a](https://github.com/monkescience/testastic/commit/70abf1a22508ca41b97bc332c1d6bedb13395442))
- reduce unordered comparison and template parsing allocations ([88d1cc9](https://github.com/monkescience/testastic/commit/88d1cc9693ac8448eb7c65abd84f06b81688d1c6))

## [v0.4.6](https://github.com/monkescience/testastic/compare/v0.4.5...v0.4.6) (2026-09-03)

### Bug Fixes

- bound process output capture ([2528163](https://github.com/monkescience/testastic/commit/2528163e4b276c0f640505be56625f1a164d72e6))
- bound binary run output ([9e15357](https://github.com/monkescience/testastic/commit/9e15357835aadc9e72a030eeee9a173bac6de671))
- avoid cubic unordered matching ([fd71fef](https://github.com/monkescience/testastic/commit/fd71fefd4b991e682b7c5461ff281feb389db27a))
- prevent fixture environment disclosure ([9baa399](https://github.com/monkescience/testastic/commit/9baa399827798d144b598cecf9ccf0bda5933f94))

## [v0.4.5](https://github.com/monkescience/testastic/compare/v0.4.4...v0.4.5) (2026-08-28)

### Bug Fixes

- remove obsolete matcher code ([b009ad1](https://github.com/monkescience/testastic/commit/b009ad12d3f6b215e0e22d615620526a28aab1a2))

## [v0.4.4](https://github.com/monkescience/testastic/compare/v0.4.3...v0.4.4) (2026-08-25)

### Bug Fixes

- stabilize Windows platform tests ([c33b784](https://github.com/monkescience/testastic/commit/c33b784f3a18e3bba95bdaeb45889750b0f7fdc6))
- preserve YAML streams and unordered matches ([770120b](https://github.com/monkescience/testastic/commit/770120b14512004d8653d8c30860dc130fb80c71))
- compare YAML document streams ([bf04c84](https://github.com/monkescience/testastic/commit/bf04c842d533b55a4a2f6c01839077249cab43c6))
- honor unordered matches in document diffs ([384803b](https://github.com/monkescience/testastic/commit/384803b2334d23ed31063191cd347e4bd5c51fc2))
- preserve JSON and YAML matcher literals ([365397f](https://github.com/monkescience/testastic/commit/365397ff140b8eaadb382d66fe4e96cb25008c1e))
- omit ignored comments from HTML diffs ([70f758b](https://github.com/monkescience/testastic/commit/70f758b11d342bc967f1b6287a549b34d2f71d50))
- retain HTML whitespace text nodes ([8153c4a](https://github.com/monkescience/testastic/commit/8153c4ae56b771b6d5ece9ec00bbfce6f637e1ad))
- avoid HTML matcher placeholder collisions ([d275967](https://github.com/monkescience/testastic/commit/d275967befffcbdce1fbdbb3f0e8abc251c4bf16))
- isolate file matcher captures ([d160efb](https://github.com/monkescience/testastic/commit/d160efbb81a224a483647933647b3ebe938f82d5))
- validate AnyDateTime semantics ([63a5ee2](https://github.com/monkescience/testastic/commit/63a5ee2a764ebb7c892ff97429093f6f84a807fa))
- bound Eventually callbacks by timeout ([98cd5be](https://github.com/monkescience/testastic/commit/98cd5bed8d56cc41d2f0c8670e0fd64caf7b1123))

## [v0.4.3](https://github.com/monkescience/testastic/compare/v0.4.2...v0.4.3) (2026-08-23)

### Bug Fixes

- bound diff matrix allocation ([502f4bc](https://github.com/monkescience/testastic/commit/502f4bc97e5c3ad63bdd6efa8729824cb2c7ab04))
- bound blocking readiness checks by timeout ([5c37f62](https://github.com/monkescience/testastic/commit/5c37f62106c2f8763ed16d6426acdf95f6339630))
- bound inherited output wait after run timeout ([1ba0c06](https://github.com/monkescience/testastic/commit/1ba0c065c3fda743a675938f5cc881dd1704af08))
- prevent diff allocation size overflow ([e54e3a6](https://github.com/monkescience/testastic/commit/e54e3a62c9b177872525f1ec51142c5948ee1830))

## [v0.4.2](https://github.com/monkescience/testastic/compare/v0.4.1...v0.4.2) (2026-08-23)

### Bug Fixes

- compare working directories by identity ([94d58f7](https://github.com/monkescience/testastic/commit/94d58f7f0d941b5d73f23fab894af8b55342ac9c))
- **deps:** update module golang.org/x/net to v0.58.0 (#90) ([354c73e](https://github.com/monkescience/testastic/commit/354c73e5821eb8956a50c2e21b6ba9d90405db41))

## [v0.4.1](https://github.com/monkescience/testastic/compare/v0.4.0...v0.4.1) (2026-07-18)

### Bug Fixes

- **deps:** update module golang.org/x/net to v0.57.0 (#72) ([94af2a6](https://github.com/monkescience/testastic/commit/94af2a6f555ce291e6fab11c515c2b347f93365a))
- **deps:** update module golang.org/x/term to v0.45.0 (#73) ([b01da7e](https://github.com/monkescience/testastic/commit/b01da7e97b7c9f3667b9d2cc9b3f51f198cfd4c3))
- **deps:** update module golang.org/x/net to v0.56.0 (#61) ([5aa27ed](https://github.com/monkescience/testastic/commit/5aa27edfd61062f1382a2fe64d98b313aaf79e84))

## [v0.4.0](https://github.com/monkescience/testastic/compare/v0.3.5...v0.4.0) (2026-06-06)

### ⚠ BREAKING CHANGES

- correct comparison, matcher, and golden-file engine behavior ([4b5ef76](https://github.com/monkescience/testastic/commit/4b5ef76e4ebde523364cb03b360c28d86ea09697))
- **assert:** fail on NaN ordering and make caller misuse fatal ([5188285](https://github.com/monkescience/testastic/commit/518828545f59c4bfe463ba14eb983b9bb83033b2))
### Bug Fixes

- correct comparison, matcher, and golden-file engine behavior ([4b5ef76](https://github.com/monkescience/testastic/commit/4b5ef76e4ebde523364cb03b360c28d86ea09697))
- **binary:** preserve exit code on cancel, clean temp dir on build failure ([46eb57b](https://github.com/monkescience/testastic/commit/46eb57b9e02d61d9ccf4a6663ae7d82c5b1c47a7))
- **process:** release context on start failure, fix Windows shutdown doc ([3c9dd3e](https://github.com/monkescience/testastic/commit/3c9dd3e7db4e800e3f09093c3012142a735c5a9e))
- **assert:** fail on NaN ordering and make caller misuse fatal ([5188285](https://github.com/monkescience/testastic/commit/518828545f59c4bfe463ba14eb983b9bb83033b2))
- **eventually:** evaluate at the deadline and bound the timeout from entry ([3bee6c9](https://github.com/monkescience/testastic/commit/3bee6c94133f0e35b8b30fbf3d15d2cd2efb320a))
- **deps:** update module golang.org/x/net to v0.55.0 (#56) ([aad7548](https://github.com/monkescience/testastic/commit/aad75481f9043fb3eccf87a119cd87df1230b407))
- **deps:** update module golang.org/x/net to v0.54.0 (#53) ([a39356a](https://github.com/monkescience/testastic/commit/a39356a0af8353ecbaf5674aa28ef718e4479e44))

## [v0.3.5](https://github.com/monkescience/testastic/compare/v0.3.4...v0.3.5) (2026-05-14)

### Bug Fixes

- **coverage:** isolate each run in its own GOCOVERDIR subdir ([8fb67e0](https://github.com/monkescience/testastic/commit/8fb67e0551fad113f1ab14f1fe84b61365cf4980))

## [v0.3.4](https://github.com/monkescience/testastic/compare/v0.3.3...v0.3.4) (2026-04-27)

### Bug Fixes

- **html:** handle typed matchers and escaping ([d6b2ddb](https://github.com/monkescience/testastic/commit/d6b2ddb266621f532d4aaec8e7f0bcc96d43688b))

## [v0.3.3](https://github.com/monkescience/testastic/compare/v0.3.2...v0.3.3) (2026-04-26)

### Bug Fixes

- **coverage:** fail on conversion errors ([44fda87](https://github.com/monkescience/testastic/commit/44fda87cf44b5380721c5c75666cd5f877d982ee))
- **assert:** enforce eventually deadline ([f0901a0](https://github.com/monkescience/testastic/commit/f0901a0721ce2d5e7ecc41788c9263a17d5b2894))
- **json:** preserve update number precision ([a7fea9b](https://github.com/monkescience/testastic/commit/a7fea9bf2a60c54466dcb54f5714be0ce5f09f31))
- **json:** reject trailing json content ([0a68d22](https://github.com/monkescience/testastic/commit/0a68d22df39415e5df7ae6c5e90e90b80e9d22f4))

## [v0.3.2](https://github.com/monkescience/testastic/compare/v0.3.1...v0.3.2) (2026-04-26)

### Bug Fixes

- **color:** guard useColors cache against concurrent access ([733b922](https://github.com/monkescience/testastic/commit/733b9221e438d2c5e73b299f4c39871d3a462b2d))

## [v0.3.1](https://github.com/monkescience/testastic/compare/v0.3.0...v0.3.1) (2026-04-26)

### Bug Fixes

- **compare:** preserve numeric precision ([b89d1ac](https://github.com/monkescience/testastic/commit/b89d1ac1a78a515db307fc4403cfb58e07e7dcb6))
- **compare:** backtrack unordered matches ([caba243](https://github.com/monkescience/testastic/commit/caba243976552d88e24206611deaf4c05a0a35cf))
- **process:** stop process when readiness fails ([bb483f1](https://github.com/monkescience/testastic/commit/bb483f16768c1747e0e9fd28338ca2119790b831))

## [v0.3.0](https://github.com/monkescience/testastic/compare/v0.2.1...v0.3.0) (2026-04-16)

### ⚠ BREAKING CHANGES

- add Binary API for subprocess testing ([00d315e](https://github.com/monkescience/testastic/commit/00d315e9b3a12cf5744840319c041b47f3dda3d3))
### Features

- add Binary API for subprocess testing ([00d315e](https://github.com/monkescience/testastic/commit/00d315e9b3a12cf5744840319c041b47f3dda3d3))

## [v0.2.1](https://github.com/monkescience/testastic/compare/v0.2.0...v0.2.1) (2026-04-10)

### Bug Fixes

- **deps:** update module golang.org/x/net to v0.53.0 (#39) ([5e0e5d2](https://github.com/monkescience/testastic/commit/5e0e5d2e37135340e35d3663ba4ed4ffdfcfb0a6))
- **deps:** update module golang.org/x/term to v0.42.0 (#34) ([d36f4ba](https://github.com/monkescience/testastic/commit/d36f4ba3dde2ff547def8827fb5a7bdb173e90f4))
- **deps:** update module golang.org/x/net to v0.52.0 (#33) ([02d4fee](https://github.com/monkescience/testastic/commit/02d4fee82d3cc9a59bd2004ee8ba0b1f314f2b87))

## [v0.2.0](https://github.com/monkescience/testastic/compare/v0.1.3...v0.2.0) (2026-04-07)

### ⚠ BREAKING CHANGES

- replace ProcessConfig with functional options pattern ([b75586f](https://github.com/monkescience/testastic/commit/b75586f791c3bf9b7280ed041773fbbe77f3b5b2))
### Features

- add CollectProcessCoverage TestMain helper ([fcc9d51](https://github.com/monkescience/testastic/commit/fcc9d51ca1341527aca9047c74cf1b1fd21e5980))
- add blackbox service testing with coverage instrumentation ([a73e8dc](https://github.com/monkescience/testastic/commit/a73e8dcb67346bb7662e9af5d654f65b315a09e1))
### Bug Fixes

- cover missing test paths and honor HTML IgnoreFields ([13df2eb](https://github.com/monkescience/testastic/commit/13df2eb5b149013a344304a509fc63c0e71b26ad))
- resolve bugs and align tests with codebase conventions ([6ac3957](https://github.com/monkescience/testastic/commit/6ac39571f254592adf8738280b198a23a402fb7a))

## [0.1.3](https://github.com/monkescience/testastic/compare/v0.1.2...v0.1.3) (2026-03-22)


### Bug Fixes

* **assert:** keep matched AssertFile lines out of diffs ([e55f0d7](https://github.com/monkescience/testastic/commit/e55f0d7d2fb1952a0b5c63ebd56c84b49a8da4d7))
* **deps:** update module golang.org/x/net to v0.51.0 ([#21](https://github.com/monkescience/testastic/issues/21)) ([7595901](https://github.com/monkescience/testastic/commit/7595901404e7fa7850df6437e0f128851f6d9776))

## [0.1.2](https://github.com/monkescience/testastic/compare/v0.1.1...v0.1.2) (2026-03-06)


### Features

* **assert:** add negative prefix and suffix assertions ([21a2615](https://github.com/monkescience/testastic/commit/21a26155245560fa1c4049579ef0367182c612ee))
* **assert:** support string-like inputs and map value absence checks ([f389179](https://github.com/monkescience/testastic/commit/f3891795618e9c33e20aa7876a4b5dcaea3aa111))

## [0.1.1](https://github.com/monkescience/testastic/compare/v0.1.0...v0.1.1) (2026-02-11)


### Bug Fixes

* harden expected file writes and matcher registry ([535cebb](https://github.com/monkescience/testastic/commit/535cebbbc497d79219e9ba11a32c30a97592b317))

## [0.1.0](https://github.com/monkescience/testastic/compare/v0.0.2...v0.1.0) (2026-02-10)


### ⚠ BREAKING CHANGES

* migrate to unified functional options pattern

### Features

* add ErrorAs, Panics, NotPanics, MapHasValue assertions and fix ErrorIs nil target ([52b921c](https://github.com/monkescience/testastic/commit/52b921c4e6718acd13773f79c9c422c65eeb4e60))
* validate options per assertion type and consolidate test mocks ([ed09a98](https://github.com/monkescience/testastic/commit/ed09a98e3ddc237222ff7f88c40fd0f31d2743b3))


### Bug Fixes

* **file:** use plain text file creator instead of JSON parser in AssertFile update mode ([507545f](https://github.com/monkescience/testastic/commit/507545f1943f0bb99f75667a778c2b4ebd9536b5))
* **update:** only replace matcher at target JSON path, not all duplicate keys ([3c408e9](https://github.com/monkescience/testastic/commit/3c408e94979946e944edfced84547c76cbcc2a03))
* **yaml:** fix double-brace wrapping and strip YAML quotes from matcher expressions on update ([1461ab5](https://github.com/monkescience/testastic/commit/1461ab5df954236e8f67ff5cbf57d57260f0092a))


### Code Refactoring

* migrate to unified functional options pattern ([4ad65af](https://github.com/monkescience/testastic/commit/4ad65afce9218a0d598097b8c91e3cf350555892))

## [0.0.2](https://github.com/monkescience/testastic/compare/v0.0.1...v0.0.2) (2026-02-01)


### Features

* add AssertFile function with matcher support ([485dbcd](https://github.com/monkescience/testastic/commit/485dbcd926ca685bf94e98530f930c03bb062b34))
* add basic compareFileLines for exact matching ([e3d8fe9](https://github.com/monkescience/testastic/commit/e3d8fe95277e350e9c3bb5e72ac3ea71f36525fa))
* add compareFileLinesWithMatchers with pattern matching ([2a22bc1](https://github.com/monkescience/testastic/commit/2a22bc18118573b14d893e045b23205f2ec2b9e9))
* add Eventually assertions for async testing ([c889acf](https://github.com/monkescience/testastic/commit/c889acf2f1306a354c0d6fe8962eb7909258cf80))
* add FileConfig type for file assertions ([dd69d54](https://github.com/monkescience/testastic/commit/dd69d54ac40ef76a7a8067f778a4e4ef31a43d37))
* add HTML comparison support with flexible configuration options ([b77258d](https://github.com/monkescience/testastic/commit/b77258d65048ba6ebd5e3b34472e56caf35aa702))
* add initial implementation ([e31958a](https://github.com/monkescience/testastic/commit/e31958ac466c24dba8e3835f93511e60cb133197))
* add inline diff output for file assertions ([0a3f1d1](https://github.com/monkescience/testastic/commit/0a3f1d1440dcb28fc5f3c6f484c399984e4617be))
* add lineMatcher type and basic parseLine ([9fcc1aa](https://github.com/monkescience/testastic/commit/9fcc1aad60929753d95f0bbb1adc9cd83079d668))
* add Renovate configuration and GitHub workflow for scheduled dependency updates ([7907ec7](https://github.com/monkescience/testastic/commit/7907ec764737a70df6d45e1af8239e3ec1c82384))
* extend HTML parsing with embedded matcher support and add comprehensive tests ([70d9487](https://github.com/monkescience/testastic/commit/70d94877922c22f621041a644af8a23f9e15640f))
* implement parseLine with matcher detection ([a0b12f1](https://github.com/monkescience/testastic/commit/a0b12f16974c97ec56a4395e88a1dd966a82d286))
* improve regex matcher to support nested braces and add test ([22bb945](https://github.com/monkescience/testastic/commit/22bb94593d6687b591ec454a838202afbf5799f2))


### Performance Improvements

* cache compiled regex in TemplateString ([c99e780](https://github.com/monkescience/testastic/commit/c99e780d5387e149f798d8206899bba8776673cb))
