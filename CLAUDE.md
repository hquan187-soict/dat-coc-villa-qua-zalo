@AGENTS.md

## Claude Code Harness Directives
- Context Hygiene: Delegate multi-file exploration, log triage, and test execution to specialist subagents in `.claude/agents/`.
- Parallel Isolation: When modifying both `backend/` and `frontend/` simultaneously, spawn subagents with `isolation: worktree` to prevent file lock conflicts.
- Session Checkpoints: Run `/diff` and ensure all `PostToolUse` hooks exit 0 before summarizing task completion.
