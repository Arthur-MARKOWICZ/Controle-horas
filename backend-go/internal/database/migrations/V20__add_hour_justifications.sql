-- Justificativa de horas: o funcionário pede o abono de minutos de um dia e o gestor decide.
-- Rejeitadas ficam guardadas; só uma justificativa ativa (PENDING/APPROVED) existe por usuário e data.
CREATE TABLE hour_justifications (
    id                 UUID PRIMARY KEY,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    justification_date DATE NOT NULL,
    text              VARCHAR(500) NOT NULL,
    requested_minutes INTEGER NOT NULL,
    approved_minutes  INTEGER NULL,
    status            VARCHAR(10) NOT NULL DEFAULT 'PENDING',
    decided_by_id     UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    decided_at        TIMESTAMPTZ NULL,
    decision_note     VARCHAR(500) NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_hour_justifications_status CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED')),
    CONSTRAINT chk_hour_justifications_requested CHECK (requested_minutes > 0),
    CONSTRAINT chk_hour_justifications_approved CHECK (approved_minutes IS NULL OR approved_minutes > 0),
    CONSTRAINT chk_hour_justifications_decision CHECK (
        (status = 'PENDING' AND approved_minutes IS NULL AND decided_at IS NULL)
        OR (status = 'APPROVED' AND approved_minutes IS NOT NULL AND decided_at IS NOT NULL AND decided_by_id IS NOT NULL)
        OR (status = 'REJECTED' AND approved_minutes IS NULL AND decided_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uq_hour_justifications_active
    ON hour_justifications (user_id, justification_date) WHERE status <> 'REJECTED';

CREATE INDEX idx_hour_justifications_pending
    ON hour_justifications (user_id) WHERE status = 'PENDING';
