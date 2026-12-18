# Spec Delta

## Purpose

Permite que o usuário solicite um período de férias e que o gestor ou ADMIN aprove ou rejeite, com cancelamento antes do início e regras de permissão.

## ADDED Requirements

### Requirement: User requests a vacation period
The system SHALL let an authenticated user create a vacation request with `startDate` and `endDate` (civil dates, `endDate` not before `startDate`) and an optional note, starting in `PENDING`. `startDate` MUST NOT be before today in `America/Sao_Paulo`, and the period MUST NOT exceed 366 days.

#### Scenario: Valid request
- **WHEN** a user requests a period starting tomorrow and ending ten days later
- **THEN** the system stores it as `PENDING` and returns it with HTTP 201

#### Scenario: Start in the past
- **WHEN** a user requests a period whose `startDate` is before today
- **THEN** the system rejects it with a validation error

#### Scenario: Inverted or oversized period
- **WHEN** `endDate` is before `startDate`, or the period spans more than 366 days
- **THEN** the system rejects it with a validation error

### Requirement: No overlapping active vacations
The system MUST allow at most one `PENDING` or `APPROVED` vacation covering any given date for the same user. `REJECTED` and `CANCELLED` requests SHALL be kept and MUST NOT block a new request.

#### Scenario: Overlapping request
- **WHEN** a user already has a `PENDING` or `APPROVED` vacation from the 10th to the 20th and requests one from the 15th to the 25th
- **THEN** the system responds with HTTP 409

#### Scenario: Adjacent periods
- **WHEN** a user has an active vacation ending on the 20th and requests one starting on the 21st
- **THEN** the system accepts the request

#### Scenario: Request after rejection
- **WHEN** the previous overlapping vacation is `REJECTED` or `CANCELLED`
- **THEN** the system accepts the new request and keeps the old one in the history

### Requirement: Approver decides the request
The system SHALL let an approver approve or reject a `PENDING` vacation request, recording `decided_by` and `decided_at`, and an optional note on rejection. The dates MUST NOT be altered by the decision.

#### Scenario: Approval
- **WHEN** an approver approves a `PENDING` request
- **THEN** it becomes `APPROVED` with the approver and decision time recorded

#### Scenario: Rejection
- **WHEN** an approver rejects a `PENDING` request
- **THEN** it becomes `REJECTED`, has no effect on the user's workload and stays visible to the requester

#### Scenario: Already decided
- **WHEN** an approver tries to decide a request that is not `PENDING`
- **THEN** the system responds with HTTP 409

### Requirement: Approval permission follows visibility
The system SHALL allow only a MANAGER over the user's direct team or an ADMIN within the user's creation tree to decide a vacation request. A user MUST NOT decide their own request, except as stated for ADMIN.

#### Scenario: Manager of the team
- **WHEN** a MANAGER decides a request of a direct report
- **THEN** the decision is accepted

#### Scenario: Outside the visibility
- **WHEN** a MANAGER or ADMIN decides a request of a user outside their visibility
- **THEN** the system responds with HTTP 403

#### Scenario: Self decision
- **WHEN** a MANAGER or employee tries to decide their own request
- **THEN** the system responds with HTTP 403

### Requirement: Administrator self-approval
The system SHALL approve automatically a vacation requested by any ADMIN, recording that same user in `decided_by`, regardless of whether the ADMIN has a creator.

#### Scenario: Root administrator
- **WHEN** an ADMIN without creator requests a vacation
- **THEN** the request is created as `APPROVED` with `decided_by` equal to the requester

#### Scenario: Non-root administrator
- **WHEN** an ADMIN created by another ADMIN requests a vacation
- **THEN** the request is created as `APPROVED` with `decided_by` equal to the requester

### Requirement: Requester cancels before the start
The system SHALL let the requester cancel their own `PENDING` or `APPROVED` request while `startDate` is after today, turning it into `CANCELLED`. A request whose period has started MUST NOT be cancelled.

#### Scenario: Cancel before the start
- **WHEN** the requester cancels an `APPROVED` vacation starting tomorrow
- **THEN** it becomes `CANCELLED` and the days return to normal workload

#### Scenario: Period already started
- **WHEN** the requester cancels a vacation whose `startDate` is today or earlier
- **THEN** the system rejects it with a validation error

#### Scenario: Cancel someone else's request
- **WHEN** a user tries to cancel a request that belongs to another user
- **THEN** the system responds with HTTP 403

### Requirement: Listings
The system SHALL let a user list their own requests, newest first, and let a MANAGER or ADMIN list the `PENDING` requests of the users they can decide for.

#### Scenario: Pending queue
- **WHEN** a MANAGER lists pending requests
- **THEN** only `PENDING` requests of their direct team are returned

#### Scenario: Employee without queue
- **WHEN** a user without MANAGER or ADMIN role lists pending requests
- **THEN** the system responds with HTTP 403
