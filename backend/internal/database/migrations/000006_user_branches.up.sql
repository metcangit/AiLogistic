BEGIN;

CREATE SEQUENCE user_branches_code_seq;
CREATE TABLE user_branches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT ('UBR-' || lpad(nextval('user_branches_code_seq')::text, 6, '0')),
    user_code TEXT NOT NULL,
    branch_code TEXT NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT false,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT user_branches_code_format CHECK (code ~ '^UBR-[0-9]{6,}$'),
    CONSTRAINT user_branches_user_code_branch_code_key UNIQUE (user_code, branch_code)
);
CREATE INDEX user_branches_branch_code_idx ON user_branches (branch_code);
CREATE UNIQUE INDEX user_branches_one_default_idx ON user_branches (user_code) WHERE is_default = true;

CREATE TRIGGER user_branches_code_immutable
    BEFORE UPDATE ON user_branches FOR EACH ROW EXECUTE FUNCTION reject_code_change();

COMMIT;
