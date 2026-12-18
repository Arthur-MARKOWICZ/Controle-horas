# Spec Delta

## Purpose

Define como férias aprovadas viram dia de folga do usuário no calendário, no saldo, no banco de horas e no histórico, sempre calculados pela API.

## ADDED Requirements

### Requirement: Approved vacation is a day off for the user
The system SHALL treat every date from `startDate` to `endDate`, inclusive, of an `APPROVED` vacation as a day off for that user only, so its effective workload is zero. `PENDING`, `REJECTED` and `CANCELLED` requests MUST NOT change the workload.

#### Scenario: Work day during vacation
- **GIVEN** a user with 480 minutes of daily workload on Mondays and an approved vacation covering a Monday
- **THEN** the effective workload of that Monday is zero

#### Scenario: Pending vacation
- **GIVEN** a past work day without records inside a `PENDING` vacation
- **THEN** the day keeps its full workload and counts as an absence

#### Scenario: Other users unaffected
- **WHEN** one user has an approved vacation on a date
- **THEN** the workload of every other user on that date is unchanged

### Requirement: No absence or debit on vacation days
The system MUST NOT count a vacation day without records as an absence, and its balance, in the daily balance and in the hour bank, SHALL be zero.

#### Scenario: Hour bank across a vacation
- **GIVEN** an approved vacation of five work days with no records
- **WHEN** the hour bank is computed over a period including those days
- **THEN** those days contribute zero to the hour bank

#### Scenario: Day outside the schedule
- **WHEN** a vacation covers a Sunday that is not a work day for the user
- **THEN** the day contributes zero, exactly as before

### Requirement: Work on a vacation day is extra time
The system SHALL count minutes worked on a vacation day as positive balance, as it does for a holiday, and flag the day as worked on a day off.

#### Scenario: Punch during vacation
- **GIVEN** an approved vacation covering a work day
- **WHEN** the user records 120 worked minutes that day
- **THEN** the balance of the day is plus 120 and the day is flagged as worked on a day off

### Requirement: Vacation coexists with holidays
The system MUST keep a date a day off when both a holiday and a vacation apply to it, and SHALL show it as a vacation only when no holiday day off applies.

#### Scenario: Holiday inside vacation
- **WHEN** a holiday day off falls within an approved vacation
- **THEN** the date is a day off and keeps its holiday label

#### Scenario: Moved holiday on a vacation day
- **WHEN** a holiday was moved so its original date is a working day, and an approved vacation covers that date
- **THEN** the date is a day off labelled as a vacation

### Requirement: Vacation days are visible to the user
The system SHALL expose each vacation day in the calendar and in the history as a day with kind `VACATION` and name "Férias", including days without records inside the tracked period.

#### Scenario: History of a vacation day
- **WHEN** the history is requested for a period containing an approved vacation inside the tracked period
- **THEN** each vacation day appears with its day-off label and a balance of zero

#### Scenario: Justification on a vacation day
- **WHEN** a user submits an hour justification for a vacation day
- **THEN** it is rejected because there is no deficit to justify
