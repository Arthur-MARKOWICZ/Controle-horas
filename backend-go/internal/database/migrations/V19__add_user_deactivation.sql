-- Desativação de usuário: o cadastro e o histórico de ponto são preservados
-- (guarda legal dos registros); a conta apenas deixa de autenticar.
ALTER TABLE users ADD COLUMN deactivated_at TIMESTAMPTZ NULL;

CREATE INDEX idx_users_active_manager
    ON users(manager_id)
    WHERE deactivated_at IS NULL;
