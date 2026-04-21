# Todo Service — Architecture & Validation Guide

A full-stack Todo application built on a **single source of truth**: Protocol Buffer schemas. Every type definition, every validation rule, and every RPC contract lives in `.proto` files. Nothing is duplicated across the Go backend and the SvelteKit frontend.

---

## Table of Contents

1. [Architecture Overview](#1-architecture-overview)
2. [The Proto Schema as Single Source of Truth](#2-the-proto-schema-as-single-source-of-truth)
3. [Validation Stack](#3-validation-stack)
4. [Type Safety on the Frontend](#4-type-safety-on-the-frontend)
5. [How the Code Generation Pipeline Works](#5-how-the-code-generation-pipeline-works)
6. [CI/CD — Keeping the System Strict](#6-cicd--keeping-the-system-strict)
7. [Adding a New Field or Rule — The Correct Workflow](#7-adding-a-new-field-or-rule--the-correct-workflow)
8. [What Cannot Go Wrong](#8-what-cannot-go-wrong)

---

## 1. Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│                    proto/todo/v1/todo.proto                  │
│              (single source of truth for everything)         │
└────────────────┬──────────────────┬────────────────────────-┘
                 │ buf generate      │ buf generate
                 ▼                  ▼
        ┌────────────────┐  ┌─────────────────────────┐
        │  server/gen/   │  │  web/src/lib/gen/        │
        │  (Go structs + │  │  (*_pb.ts — TS types +   │
        │  ConnectRPC    │  │   ConnectRPC client +    │
        │  handlers)     │  │   validation metadata)   │
        └───────┬────────┘  └──────────┬──────────────┘
                │                      │
        ┌───────▼────────┐  ┌──────────▼──────────────┐
        │  Go server     │  │  SvelteKit server action │
        │  main.go       │  │  +page.server.ts         │
        │  :8090         │  │  (validate → RPC call)   │
        └───────┬────────┘  └──────────┬──────────────┘
                │                      │
                └──────────┬───────────┘
                           │  Connect Protocol (HTTP/2)
                    ┌──────▼───────┐
                    │   Browser    │
                    │  +page.svelte│
                    └──────────────┘
```

**Runtime flow for a form submission:**

1. User submits a form in the browser (`+page.svelte`)
2. SvelteKit routes the POST to a server action (`+page.server.ts`)
3. The action calls `validate(RequestSchema, formData)` — this enforces every proto annotation at runtime, returning a typed message or a field-level error string
4. On success, the validated `MessageShape<T>` is passed directly to the ConnectRPC client
5. The client serialises the message to protobuf wire format and sends it over HTTP/2 to the Go server on `:8090`
6. The Go server handles the RPC and returns a protobuf response
7. SvelteKit deserialises the response into the generated TypeScript types and re-renders the page

---

## 2. The Proto Schema as Single Source of Truth

All domain types, service contracts, and validation rules are defined once in `proto/todo/v1/todo.proto`.

### Validation annotations

Rules are expressed as protobuf field options from `buf.build/bufbuild/protovalidate`. They travel with the schema — not alongside it in a separate config file:

```protobuf
message Label {
  // name must be at least 1 character
  string name = 1 [(buf.validate.field).string.min_len = 1];

  // color, when present, must be a CSS hex colour
  optional string color = 2 [(buf.validate.field).string.pattern = "^#[0-9a-fA-F]{6}$"];
}

message SetRatingRequest {
  string todo_id = 1 [(buf.validate.field).string.min_len = 1];

  // rating must be between 1 and 5 inclusive
  int32 rating = 2 [(buf.validate.field).int32 = {gte: 1, lte: 5}];
}
```

### What the annotations buy you

| Proto annotation | What it enforces |
|---|---|
| `string.min_len = 1` | Field must be non-empty (not just present) |
| `string.uri = true` | Field must be a valid URI |
| `string.pattern = "..."` | Field must match the regex |
| `int32 = {gte: 1, lte: 5}` | Integer must be in the inclusive range |
| `int64.gte = 0` | Integer must be non-negative |
| `repeated.min_items = 1` | Repeated field must have at least one element |
| `required = true` | Message field must be set (not nil/default) |

Every annotation you write in the `.proto` file is automatically enforced on both the Go backend (if you add `bufbuild/protovalidate-go`) and the TypeScript frontend (via `@bufbuild/protovalidate`).

---

## 3. Validation Stack

### Frontend validation (`web/src/lib/validate.ts`)

```
Form data (strings)
       │
       ▼
validate(Schema, init)          ← web/src/lib/validate.ts
       │
       ├── create(Schema, init) ← @bufbuild/protobuf
       │       Builds a typed MessageShape<T> from the raw init object.
       │       TypeScript enforces that every field matches the generated type.
       │
       └── validator.validate(Schema, msg)  ← @bufbuild/protovalidate
               Reads the (buf.validate.field) annotations compiled into the
               schema and checks every rule at runtime.
               Returns: { kind: "valid" } | { kind: "invalid", violations[] }
       │
       ▼
{ ok: true, value: MessageShape<T> }   → pass to RPC client
{ ok: false, error: string }           → return fail(400, { error })
```

The validator is a singleton created once at module load — `createValidator()` — so it pays no per-request initialisation cost.

### How violations surface

When any rule fails, `validate()` joins all violation messages into a single string that is returned to the browser via SvelteKit's `fail(400, { error })`. The `+page.svelte` template can bind to this and display it near the offending form.

### Go backend validation (server/main.go)

The current Go server does not run protovalidate, so the frontend acts as the enforcement layer. To add it:

```go
import "github.com/bufbuild/protovalidate-go"

v, _ := protovalidate.New()

func (s *todoServiceServer) CreateTodo(ctx context.Context, req *todov1.CreateTodoRequest) (*todov1.CreateTodoResponse, error) {
    if err := v.Validate(req); err != nil {
        return nil, connect.NewError(connect.CodeInvalidArgument, err)
    }
    // ... rest of handler
}
```

This gives **defence in depth**: the frontend blocks bad data before it reaches the network, and the server rejects anything that somehow bypasses the frontend. Both layers share identical rules because they both read from the same compiled proto annotations.

---

## 4. Type Safety on the Frontend

The frontend is **structurally incapable** of calling the server with a wrongly-shaped message. Here is why.

### Layer 1 — Generated TypeScript types

`buf generate` runs `protoc-gen-es` and emits strict TypeScript types for every message and enum in the `.proto` files:

```typescript
// generated: web/src/lib/gen/todo/v1/todo_pb.ts
export type CreateTodoRequest = Message<"todo.v1.CreateTodoRequest"> & {
  title: string;           // non-optional string — TypeScript will not compile without it
  description?: string;    // optional — may be omitted
  priority: Priority;      // enum — only valid enum values accepted
  assignee?: string;
  // ...
};
```

If you rename a field in the `.proto` file and re-run `buf generate`, the TypeScript type changes too. Every call site that used the old name becomes a **compile error** — not a runtime surprise.

### Layer 2 — MessageShape return type from `validate()`

The `validate()` helper has this signature:

```typescript
function validate<T extends DescMessage>(
  schema: T,
  init: MessageInitShape<T>
): { ok: true; value: MessageShape<T> } | { ok: false; error: string }
```

`MessageShape<T>` resolves to the exact generated type (e.g. `CreateTodoRequest`). The RPC client methods accept exactly `MessageShape<T>`. TypeScript will refuse to compile if `v.value` is passed to the wrong client method.

### Layer 3 — ConnectRPC client

The `todoClient` is created with `createClient(TodoService, transport)`. `TodoService` is the generated service descriptor. TypeScript knows the exact request and response type for every method:

```typescript
todoClient.createTodo(v.value)   // v.value must be CreateTodoRequest — enforced by TS
todoClient.setRating(v.value)    // v.value must be SetRatingRequest — enforced by TS
```

Passing the wrong message type to the wrong RPC method is a **compile error**.

### Layer 4 — Runtime protovalidate

Even if somehow a message object with the right TypeScript shape contained invalid values (e.g. `rating: 0` when the rule requires `gte: 1`), `validator.validate()` catches it before the network call is made. The error is returned to the user immediately — no round-trip required.

### The result: you literally cannot send invalid data

```
Proto annotation (authoritative rule)
        ↓ buf generate
Generated TS type (compile-time shape)
        ↓ validate()
protovalidate runtime (runtime rule enforcement)
        ↓ ok
Typed message object
        ↓ todoClient.*()
Wire bytes to server
```

At no step in this chain can an invalid value reach the server without being caught.

---

## 5. How the Code Generation Pipeline Works

### Project layout

```
buf.yaml                  ← workspace config, declares proto module + deps
buf.lock                  ← pinned dependency versions (commit to git)
proto/
  todo/v1/todo.proto      ← source of truth
server/
  buf.gen.yaml            ← Go generation config
  gen/                    ← generated Go code (commit to git or generate in CI)
web/
  buf.gen.yaml            ← TypeScript generation config
  src/lib/gen/            ← generated TS code (commit to git or generate in CI)
  src/lib/validate.ts     ← thin validation wrapper
  src/routes/
    +page.server.ts       ← server actions with proto-driven validation
    +page.svelte          ← UI
```

### Running code generation

```bash
# From the project root — generates Go code
cd server && buf generate

# From the web directory — generates TypeScript code
cd web && pnpm run proto:generate
# (this runs: buf generate ..)
```

### buf.gen.yaml (web)

```yaml
version: v2
plugins:
  - local: protoc-gen-es      # TypeScript protobuf codegen
    out: src/lib/gen
    include_imports: true      # also generate buf/validate/ and google/ types
    opt: target=ts             # emit .ts source files (not .js + .d.ts)
```

`include_imports: true` is required — it tells the generator to also emit the compiled `buf/validate/validate_pb.ts` file. Without it, the validation metadata embedded in `todo_pb.ts` would reference types that don't exist in the output directory, and `@bufbuild/protovalidate` would fail at runtime.

---

## 6. CI/CD — Keeping the System Strict

The goal is to make it impossible to merge code that:
- Breaks the `.proto` schema contract (lint failures)
- Introduces backwards-incompatible changes without a version bump (breaking-change detection)
- Drifts from the generated code (stale gen files)
- Has TypeScript type errors

### Recommended CI pipeline (GitHub Actions example)

```yaml
# .github/workflows/proto.yml
name: Proto

on: [push, pull_request]

jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: bufbuild/buf-action@v1
        with:
          setup_only: true
      - run: buf lint
        working-directory: .

  breaking:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 }
      - uses: bufbuild/buf-action@v1
        with:
          setup_only: true
      # Compare against the main branch — fails if any field numbers, names,
      # or types changed in a backwards-incompatible way
      - run: buf breaking --against ".git#branch=main,subdir=proto"
        working-directory: .

  gen-check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: bufbuild/buf-action@v1
        with:
          setup_only: true
      - uses: actions/setup-go@v5
        with: { go-version: "1.22" }
      - uses: actions/setup-node@v4
        with: { node-version: "20" }
      - run: npm install -g pnpm
      # Regenerate everything from scratch
      - run: cd server && buf generate
      - run: cd web && pnpm install && pnpm run proto:generate
      # Fail if any generated file differs from what is committed
      - run: git diff --exit-code server/gen web/src/lib/gen
        name: Check generated files are up to date

  typecheck:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with: { node-version: "20" }
      - run: npm install -g pnpm
      - run: cd web && pnpm install
      - run: cd web && pnpm run check    # svelte-check --tsconfig
```

### What each job enforces

| Job | What it catches |
|---|---|
| `lint` | Proto style violations (wrong package names, missing comments, field numbering issues) |
| `breaking` | Removing/renaming fields, changing field numbers or types — anything that would silently corrupt existing data or break deployed clients |
| `gen-check` | Someone edited a `.proto` file but forgot to re-run `buf generate` — generated files diverge from the source |
| `typecheck` | TypeScript compile errors caused by schema changes, including mismatches between generated types and code that uses them |

### The breaking-change check is the most important

Protocol Buffers use field numbers (not names) on the wire. If you change field number 2 from `string title` to `int32 count`, serialised data from old clients silently becomes garbage. The `buf breaking` check catches:

- Renaming a field (the name is used in JSON encoding)
- Changing a field's number
- Changing a field's type
- Changing a field from `optional` to required or vice versa
- Removing a field entirely
- Changing an enum value's number

If you need to change a field, add a **new** field with a new number and deprecate the old one.

### Pinning dependencies

`buf.lock` pins the exact digest of `buf.build/bufbuild/protovalidate`. Commit this file. It guarantees that CI, local dev, and production all use the same version of the validation annotations. Update it intentionally:

```bash
buf dep update   # fetches latest and rewrites buf.lock
```

---

## 7. Adding a New Field or Rule — The Correct Workflow

### Adding a validated field

1. Edit `proto/todo/v1/todo.proto` — add the field with its annotation:

```protobuf
message CreateTodoRequest {
  string title = 1 [(buf.validate.field).string.min_len = 1];
  // new: due date cannot be in the past (CEL expression)
  google.protobuf.Timestamp due_at = 6 [
    (buf.validate.field).timestamp.gt_now = true
  ];
}
```

2. Run code generation:

```bash
cd server && buf generate
cd web && pnpm run proto:generate
```

3. Fix any TypeScript compile errors — `pnpm run check` will identify every call site that needs updating.

4. The new validation rule is automatically enforced by `validate()` in `+page.server.ts` — no code changes needed there.

### Adding a CEL custom rule

For cross-field or complex rules that standard annotations can't express:

```protobuf
message DateRange {
  google.protobuf.Timestamp start = 1;
  google.protobuf.Timestamp end   = 2;

  option (buf.validate.message).cel = {
    id: "date_range.end_after_start"
    message: "end must be after start"
    expression: "this.end > this.start"
  };
}
```

CEL rules are embedded in the schema and enforced by both `@bufbuild/protovalidate` on the frontend and `protovalidate-go` on the backend — with no additional code.

### Removing a field

**Never remove a field.** Instead:

1. Mark it deprecated:

```protobuf
string old_field = 5 [deprecated = true];
```

2. Add a replacement with a new field number if needed.
3. Only remove the field after all clients have been updated and the field number has been "reserved" to prevent accidental reuse:

```protobuf
reserved 5;
reserved "old_field";
```

---

## 8. What Cannot Go Wrong

This table summarises the guarantees provided by the architecture:

| Scenario | How it is prevented |
|---|---|
| Frontend sends `title: ""` | `min_len = 1` annotation → `validate()` returns `{ ok: false }` before any network call |
| Frontend sends `rating: 6` | `lte: 5` annotation → same |
| Frontend sends `color: "red"` instead of `"#ff0000"` | regex pattern annotation → same |
| TypeScript code references a deleted field | `buf generate` removes the field from the generated type → compile error |
| TypeScript code passes a `SetRatingRequest` to `createTodo()` | ConnectRPC client types enforce the correct message type → compile error |
| Proto field number is accidentally reused | `buf breaking` check fails in CI |
| Proto field is renamed without updating call sites | `buf generate` changes the TypeScript type → compile error |
| Generated files diverge from `.proto` source | `gen-check` CI job diffs the committed files against a fresh generation → CI fails |
| Backend receives invalid data despite frontend validation | Add `protovalidate-go` to every handler for defence in depth |

The architecture does not just make errors harder — it makes the majority of them **structurally impossible at compile time** and catches the rest at the earliest possible runtime checkpoint, before any data reaches the network.
