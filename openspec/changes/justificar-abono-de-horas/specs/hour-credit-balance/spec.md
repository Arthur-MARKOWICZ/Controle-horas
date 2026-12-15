# Spec Delta

## Purpose

Define como os minutos abonados por justificativas aprovadas entram no saldo do dia, no banco de horas e no histórico, sempre calculados pela API.

## ADDED Requirements

### Requirement: Approved minutes credit the day
The system SHALL add the `approvedMinutes` of an `APPROVED` justification to the worked minutes of its date when computing the daily balance, so that balance equals worked plus credit minus effective workload.

#### Scenario: Full-day absence
- **GIVEN** a past work day without records and an effective workload of 480 minutes
- **WHEN** a justification of 480 approved minutes exists for that date
- **THEN** the balance of that day is zero instead of minus 480

#### Scenario: Partial deficit
- **GIVEN** a day with 420 worked minutes and an effective workload of 480
- **WHEN** a justification of 60 approved minutes exists
- **THEN** the balance of that day is zero

### Requirement: Credit never exceeds the deficit
The system MUST cap the credit of a day at its deficit, `max(0, effective workload - worked minutes)`, when computing balances, so a justification can never produce a positive balance.

#### Scenario: Worked time grew after approval
- **GIVEN** a justification approved for 120 minutes
- **WHEN** an administrative adjustment later makes the day deficit 30 minutes
- **THEN** only 30 minutes are credited

#### Scenario: Day with no deficit
- **WHEN** the worked minutes already reach the effective workload
- **THEN** the credit of that day is zero

### Requirement: Hour bank includes credits
The system SHALL include the credit of every counted date in the accumulated hour bank, in the daily balance of the dashboard and in the history, and MUST expose the credited minutes in those responses.

#### Scenario: Accumulated balance
- **WHEN** the hour bank is computed for a period containing an approved justification
- **THEN** the total equals the previous total plus the capped credit of that date

#### Scenario: Rejected or pending
- **WHEN** a justification is `PENDING` or `REJECTED`
- **THEN** it contributes no credit to any balance

### Requirement: Calculation stays in the API
The system MUST compute credits only in the API; web and Android SHALL only display the values returned.

#### Scenario: Client display
- **WHEN** a client renders the balance of a day with a justification
- **THEN** it shows the values from the API response without recomputing them
