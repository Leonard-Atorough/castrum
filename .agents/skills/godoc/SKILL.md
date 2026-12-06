---
name: godoc
description: >
  Write, review, and improve Go doc comments for this repository. Follow
  go.dev/doc/comment while prioritizing clear caller guidance over mechanical
  comment rules. Use for API documentation, package overviews, or godoc passes.
---

# godoc

A doc comment should help a caller understand what a name represents, how to use it, and any important behavior that is not clear from its signature. Prefer the precise, direct style of the Go standard library, following go.dev/doc/comment.

## Workflow

1. Choose the task mode.
   - **Review or audit:** identify missing, inaccurate, or unclear docs. Leave adequate docs alone unless the user asks for a broader improvement.
   - **Author or redocument:** write docs that serve the requested audience and API, even when existing comments technically pass a style checklist.
   - Default to review mode unless the user explicitly asks to write, rewrite, or redocument. If the request is ambiguous, state the assumed mode in the report.
2. Gather enough context to establish the contract before writing.
   - Read the declaration and implementation, then inspect relevant callers, tests, examples, and adjacent package docs as needed.
   - For package docs, look across the package and its public call sites to understand its role, common workflows, and boundaries with other packages.
   - Use repository search and code intelligence when helpful. Do not limit the investigation to a tagged file if related code is needed to verify what callers can rely on.
   - Distinguish documented guarantees from implementation details. Verify ambiguous behavior rather than inferring it from a name or type alone.
3. Identify the public names and documentation surface in scope.
   - Every exported top-level name needs a doc comment.
   - Ensure exported struct fields are explained either by the type comment or by field comments. Add per-field comments when they clarify meaning, units ownership, constraints, or zero-value behavior; do not add boilerplate for fields whose meaning is already clear.
   - Document unexported names only when the comment explains a contract, decision, or ownership rule that the code cannot show.
4. Draft for usefulness, then check the guidance below.
5. Make the smallest set of changes that satisfies the task. Avoid unrelated documentation or code edits.
6. Verify proportionally to the change.

## Writing guidance

- Start a top-level symbol's first sentence with its exact name, for example `Collect resolves...`. A package comment starts with `Package name`.
- Use complete sentences and direct, present-tense wording. Prefer avoiding first person and filler such as “this function,” but do not sacrifice clear, natural wording to satisfy a mechanical template.
- State purpose and caller-visible behavior, not an algorithm walkthrough. Include important units, ownership, ordering, concurrency, error, panic, zero-value, and lifecycle rules when they are not clear from the API.
- Keep each contract accurate and easy to find. Prefer one source of truth to prevent drift, but repeat or summarize a contract when callers need it in a local symbol's documentation. Link to the owning name where that is clearer.
- Keep comments concise by default. Use additional paragraphs, lists, links, and examples when they make a package workflow or non-obvious API easier to use. Do not force a one-sentence limit or add length without a caller benefit.
- Use Go doc links such as `[Name]` and `[pkg.Name]` for useful navigation. Link syntax must be valid, but not every mention needs to be a link.
- Prefer plain punctuation and standard Go doc conventions. Treat style preferences as guidance, not correctness failures.

## Types and fields

- A type comment explains what values of the type represent and any important type-wide contract.
- Explain exported field meanings at the type or field level. Use field comments when they improve struct-literal and IDE discovery, especially for non-obvious units, accepted values, ownership, or special zero values.
- Avoid repeating the type summary in each field comment.

## Packages

- A package comment introduces the package and sets expectations for how its API fits together. For a substantial package, summarize the main concepts, common usage, and important boundaries; link to key APIs where useful.
- Keep package documentation in one file. Use `doc.go` when the package overview is substantial or should be separate from implementation files; small package comments may live in the main source file.
- Package comments may include multiple paragraphs, lists, or examples when those materially improve understanding.

## Unexported names

Do not document an unexported name just to restate what its implementation does. Keep comments that explain a reason the code cannot show, such as a decision, contract, or ownership rule.

- Keep: `// view is the published resource; every Collect writes into it.`
- Remove: `// helper that loops over entities.`

## Common pitfalls

- A comment on the wrong symbol is a bug. Put the type summary on the type and give methods their own purpose and contract.
- Avoid conflicting or needlessly duplicated contracts that can drift.
- Describe observable results and caller obligations, not implementation steps.
- Put deprecation notes in a separate paragraph starting with `Deprecated:` and name the replacement.

## Existing documentation

In review mode, change only docs that are missing, inaccurate, unclear, or otherwise fail the user's goal. In authoring mode, improve or replace comments that are technically correct but do not adequately explain the requested API. Do not add docs to unexported names unless they carry a contract, decision, or ownership rule.

## Verification

1. Run `gofmt -l` on changed Go files and format them if needed.
2. Run `go doc <pkg>` for changed package docs and `go doc <pkg> <Name>` for changed public symbols; confirm the output is useful and accurate.
3. When the task covers a whole package or file, check all exported declarations in it, including grouped constants and variables, methods, and field semantics. When the task is limited to specific symbols, verify only those symbols and their fields/methods. Do not rely on a search pattern that only finds top-level functions and types.
4. Run `go vet` or tests when code changes, or when the documentation tooling or package context makes them useful. They are not mandatory for a documentation-only change.
5. Report which documentation changed and why. If no changes were needed, say so.
