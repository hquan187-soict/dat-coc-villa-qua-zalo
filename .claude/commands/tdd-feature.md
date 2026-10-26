---
name: tdd-feature
description: Enforces strict Red-Green-Refactor TDD cycle for new features. Write failing test first, then minimal implementation, then refactor.
---
# /tdd-feature — Red-Green-Refactor Enforcer

## Usage
`/tdd-feature <feature-name> <package-path>`

## Workflow

### Phase 1: RED (Failing Test)
1. Create `<feature>_test.go` or `<feature>.test.ts` with test cases covering happy path, edge cases, and error paths.
2. Run tests -> confirm they FAIL (exit code != 0).
3. If tests pass without implementation -> tests are wrong. Rewrite them.

### Phase 2: GREEN (Minimal Implementation)
1. Write the minimum code to make all tests pass.
2. Run tests -> confirm they PASS (exit code == 0).
3. No optimization, no abstraction. Just make it work.

### Phase 3: REFACTOR
1. Improve code structure while keeping tests green.
2. Run full lint + test suite after each change.
3. Backend: `cd backend && golangci-lint run && go test -race -v ./...`
4. Frontend: `cd frontend && pnpm tsc --noEmit && pnpm test --run`

## Rules
- NEVER skip Phase 1. Writing implementation before tests = immediate stop.
- NEVER modify existing passing tests to make new code pass without user approval.
- Each phase must produce a visible diff before proceeding to the next.
