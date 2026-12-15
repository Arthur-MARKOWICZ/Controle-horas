# Spec Delta

## Purpose

Permite que o funcionário justifique minutos de déficit em um dia e que o gestor aprove, ajuste ou rejeite o pedido, com histórico e regras de permissão.

## ADDED Requirements

### Requirement: Employee submits a justification
The system SHALL let an authenticated user create a justification for a past or current date with a text and `requestedMinutes` greater than zero, starting in `PENDING`.

#### Scenario: Valid submission
- **WHEN** a user submits a justification for a work day with text and `requestedMinutes` of 120
- **THEN** the system stores it as `PENDING` and returns it with HTTP 201

#### Scenario: Future date
- **WHEN** a user submits a justification for a date after today in `America/Sao_Paulo`
- **THEN** the system rejects it with a validation error

#### Scenario: Day without workload
- **WHEN** a user submits a justification for a day whose effective workload is zero (outside the schedule or holiday)
- **THEN** the system rejects it with a validation error

#### Scenario: Minutes above the day deficit
- **WHEN** `requestedMinutes` is greater than the deficit of that day
- **THEN** the system rejects it with a validation error

### Requirement: One active justification per user and date
The system MUST allow at most one justification in `PENDING` or `APPROVED` per user and date. Rejected ones SHALL be kept and MUST NOT block a new submission.

#### Scenario: Duplicate active justification
- **WHEN** a user already has a `PENDING` or `APPROVED` justification for a date and submits another
- **THEN** the system responds with HTTP 409

#### Scenario: Resubmission after rejection
- **WHEN** the previous justification for that date is `REJECTED` and the user submits a new one
- **THEN** the system creates a new `PENDING` justification and keeps the rejected one in the history

### Requirement: Approver decides with adjustment
The system SHALL let an approver approve a `PENDING` justification informing `approvedMinutes` between 1 and the day deficit, which may differ from `requestedMinutes`, or reject it with an optional note. The decision MUST record `decided_by` and `decided_at`.

#### Scenario: Approval with adjusted minutes
- **WHEN** an approver approves a request of 120 minutes with `approvedMinutes` of 90
- **THEN** the justification becomes `APPROVED` with 90 approved minutes and the requested value preserved

#### Scenario: Rejection
- **WHEN** an approver rejects a `PENDING` justification
- **THEN** it becomes `REJECTED`, grants no credit and stays visible to the employee

#### Scenario: Already decided
- **WHEN** an approver tries to decide a justification that is not `PENDING`
- **THEN** the system responds with HTTP 409

### Requirement: Approval permission follows visibility
The system SHALL allow only a MANAGER over the user's direct team or an ADMIN within the user's creation tree to decide a justification. A user MUST NOT decide their own justification, except as stated for the root ADMIN.

#### Scenario: Manager of the team
- **WHEN** a MANAGER decides a justification of a direct report
- **THEN** the decision is accepted

#### Scenario: Outside the visibility
- **WHEN** a MANAGER or ADMIN decides a justification of a user outside their visibility
- **THEN** the system responds with HTTP 403

#### Scenario: Self decision
- **WHEN** a non-root user tries to decide their own justification
- **THEN** the system responds with HTTP 403

### Requirement: Root administrator auto-approval
The system SHALL approve automatically, for the full requested minutes limited to the day deficit, a justification created by an ADMIN with no creator (`created_by` null), recording that same user in `decided_by`.

#### Scenario: Root admin submits
- **WHEN** a root ADMIN submits a justification
- **THEN** it is stored as `APPROVED` with `decided_by` equal to their own id

### Requirement: Listing justifications
The system SHALL let a user list their own justifications, and let an approver list the `PENDING` ones of the users within their visibility.

#### Scenario: Pending queue
- **WHEN** a MANAGER requests the pending queue
- **THEN** the system returns only `PENDING` justifications of the direct team

#### Scenario: Own history
- **WHEN** a user lists their justifications
- **THEN** the system returns all of theirs, including rejected ones, newest first
