# Documentation standards

## Ownership and hierarchy

Source code is authoritative. Historical proposals under `docs/prompt/`, research and review notes provide context, not evidence of implemented behavior. [Documentation index](../README.md) assigns canonical owners. Keep module rules beside their module; keep cross-module protocols and operations in their existing system documents. Summarize and link instead of independently duplicating contracts.

## Templates

Root README sections: Overview; Technology Stack; Getting Started; System Architecture; Repository Structure; Module Design; Runtime Processes; Database and Migrations; API Documentation; Development and Testing; Documentation Index.

Module README sections: Overview; Terminology; Design; Data Model; Workflows; Algorithms and Business Rules; API Reference; Integration; Consistency and Reliability; Configuration; Limitations; References. Omit genuinely inapplicable sections. API inventories use Method, Path, Access, Operation, including `/v1` and actual parameter names.

A justified technical specification uses Context and Scope; Design Objectives; Terminology and Definitions; Technical Model; Algorithm or Protocol; Constraints and Invariants; Failure Scenarios; Design Rationale and Trade-offs; Limitations; References. Do not create separate specifications for ordinary CRUD.

## Evidence and change validation

Verify routes against registration, permission rules against services/repositories, schema guarantees against models AND migration steps, timing against worker implementations, and configuration against code and `.env.example`. Distinguish database constraints from transactional validation. Cite relative source links and tests. Document discrepancies; do not fix production code during documentation work.

Maintain English prose, exact identifiers and units. Use GitHub-compatible Mermaid fences for architecture, sequence, ER and lifecycle graphs; do not add generated images. Separate schema relationships from deployment diagrams. Check relative links, anchors, API inventories, diagram structure and the changed-file scope. Do not manually change generated Swagger: use `go generate .` when schema regeneration is required.

## Operations and progress

For each worker identify its host, schedule, acquisition method, retry/cancellation behavior, restart handling and progress signals. Health checks do not establish worker progress. Keep credentials out of examples. Separate Implemented, In Progress, Planned, Known Limitations, Technical Debt, and Dependencies and Blockers in progress documentation; absence of a feature is not an inferred commitment.

Preserve canonical ownership and validated algorithm detail when consolidating old documents. Update inbound links on moves. Do not delete historical designs, operational assets or unrelated documentation. External references must be relevant, authoritative and verifiable; source links are preferable for repository-specific claims. Never change code, configuration, migrations or runtime dependencies merely to match documentation.
