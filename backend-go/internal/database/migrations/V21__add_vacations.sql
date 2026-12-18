-- Férias: o usuário pede um período e o gestor decide. Só férias APPROVED zeram a carga dos dias.
-- Cancelada/rejeitada fica guardada; dois períodos ativos (PENDING/APPROVED) do mesmo usuário não se sobrepõem.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE vacations (
    id            UUID PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_date    DATE NOT NULL,
    end_date      DATE NOT NULL,
    note          VARCHAR(500) NULL,
    status        VARCHAR(10) NOT NULL DEFAULT 'PENDING',
    decided_by_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    decided_at    TIMESTAMPTZ NULL,
    decision_note VARCHAR(500) NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_vacations_status CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    CONSTRAINT chk_vacations_period CHECK (end_date >= start_date),
    CONSTRAINT chk_vacations_decision CHECK (
        (status = 'PENDING' AND decided_at IS NULL)
        OR (status = 'APPROVED' AND decided_at IS NOT NULL AND decided_by_id IS NOT NULL)
        OR status IN ('REJECTED', 'CANCELLED')
    ),
    CONSTRAINT ex_vacations_no_overlap EXCLUDE USING gist (
        user_id WITH =, daterange(start_date, end_date, '[]') WITH &&
    ) WHERE (status IN ('PENDING', 'APPROVED'))
);

CREATE INDEX idx_vacations_approved ON vacations (user_id, start_date, end_date) WHERE status = 'APPROVED';
CREATE INDEX idx_vacations_pending ON vacations (user_id) WHERE status = 'PENDING';
