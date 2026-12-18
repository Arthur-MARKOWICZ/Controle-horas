# AI Instructions

Antes de gerar código, consulte:

- ai-docs/architecture.mdc
- ai-docs/backend.mdc
- ai-docs/frontend.mdc
- ai-docs/coding-standards.mdc
- ai-docs/AI_STUDY_GUARDRAILS.md

Regras gerais:

- Clean Architecture
- Go 1.22 (`net/http`, SQL explícito com `pgx`)
- TypeScript strict no frontend
- React
- PostgreSQL 16
- JWT access/refresh com rotação

OpenSpec (spec-driven): skills `openspec-*` em `.cursor/skills/`, `.claude/skills/` e `.agents/skills/` — propor/aplicar/verificar/arquivar mudanças; artefatos em `openspec/` (CLI: `openspec`). Artefatos em português.
