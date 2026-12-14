-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- ===== taxonomy =====
CREATE TABLE roles (
    id            SERIAL PRIMARY KEY,
    slug          VARCHAR(50)  NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name          VARCHAR(100) NOT NULL,
    display_order SMALLINT     NOT NULL DEFAULT 0,
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE skills (
    id          SERIAL PRIMARY KEY,
    slug        VARCHAR(50)  NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name        VARCHAR(100) NOT NULL,
    category    VARCHAR(30)  NOT NULL CHECK (category IN (
                    'language', 'framework', 'library', 'database', 'cloud', 'devops',
                    'data', 'ml', 'design', 'product', 'testing', 'tool', 'methodology'
                )),
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE skill_aliases (
    id              SERIAL PRIMARY KEY,
    skill_id        INT          NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    alias           VARCHAR(100) NOT NULL,
    case_sensitive  BOOLEAN      NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX uq_skill_aliases_alias ON skill_aliases (LOWER(alias));

CREATE TABLE skill_implications (
    skill_id         INT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    implied_skill_id INT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    PRIMARY KEY (skill_id, implied_skill_id),
    CHECK (skill_id <> implied_skill_id)
);

-- ===== jobs & pipeline =====
CREATE TABLE jobs (
    id                BIGSERIAL PRIMARY KEY,
    external_hash     CHAR(64)     NOT NULL UNIQUE,
    source_platform   VARCHAR(50)  NOT NULL,
    origin_platform   VARCHAR(100),
    source_job_id     VARCHAR(255),
    source_url        TEXT,
    title             VARCHAR(255) NOT NULL,
    company           VARCHAR(150) NOT NULL,
    role_id           INT          NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    experience_level  VARCHAR(10)  NOT NULL DEFAULT 'unknown'
                      CHECK (experience_level IN ('intern', 'entry', 'mid', 'senior', 'unknown')),
    location          VARCHAR(100) NOT NULL DEFAULT 'Unknown',
    location_raw      VARCHAR(255),
    work_mode         VARCHAR(10)  NOT NULL DEFAULT 'Unknown'
                      CHECK (work_mode IN ('WFO', 'Hybrid', 'Remote', 'Unknown')),
    description       TEXT,
    description_hash  CHAR(64),
    posted_at         TIMESTAMPTZ,
    first_seen_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_seen_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CHECK (last_seen_at >= first_seen_at)
);

CREATE TABLE job_skills (
    job_id    BIGINT NOT NULL REFERENCES jobs(id)   ON DELETE CASCADE,
    skill_id  INT    NOT NULL REFERENCES skills(id) ON DELETE RESTRICT,
    PRIMARY KEY (job_id, skill_id)
);

CREATE TABLE sync_logs (
    id               BIGSERIAL PRIMARY KEY,
    started_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at      TIMESTAMPTZ,
    status           VARCHAR(10) NOT NULL DEFAULT 'running'
                     CHECK (status IN ('running', 'success', 'partial', 'failed')),
    jobs_fetched     INT NOT NULL DEFAULT 0,
    jobs_inserted    INT NOT NULL DEFAULT 0,
    jobs_updated     INT NOT NULL DEFAULT 0,
    jobs_skipped     INT NOT NULL DEFAULT 0,
    jobs_reprocessed INT NOT NULL DEFAULT 0,
    mv_refreshed     BOOLEAN NOT NULL DEFAULT FALSE,
    source_stats     JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message    TEXT
);

-- ===== users & workspace =====
CREATE TABLE users (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email                VARCHAR(254) NOT NULL UNIQUE CHECK (email = LOWER(email)),
    password_hash        VARCHAR(100) NOT NULL,
    full_name            VARCHAR(120) NOT NULL,
    password_changed_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE refresh_tokens (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id          UUID        NOT NULL,
    token_hash         CHAR(64)    NOT NULL UNIQUE,
    expires_at         TIMESTAMPTZ NOT NULL,
    family_expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at         TIMESTAMPTZ,
    revoked_reason     VARCHAR(20) CHECK (revoked_reason IN (
                           'rotated', 'logout', 'reuse_detected', 'password_changed'
                       )),
    replaced_by        UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_skills (
    user_id   UUID        NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    skill_id  INT         NOT NULL REFERENCES skills(id) ON DELETE RESTRICT,
    added_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, skill_id)
);

CREATE TABLE user_bookmarks (
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id    INT         NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE user_analysis_history (
    id                       BIGSERIAL PRIMARY KEY,
    user_id                  UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id                  INT          NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    levels                   TEXT[]       NOT NULL DEFAULT '{}',
    top_n                    SMALLINT     NOT NULL,
    match_score              NUMERIC(5,2) NOT NULL CHECK (match_score BETWEEN 0 AND 100),
    input_skill_slugs        TEXT[]       NOT NULL,
    matched_skills           JSONB        NOT NULL,
    missing_priority_skills  JSONB        NOT NULL,
    data_as_of               TIMESTAMPTZ  NOT NULL,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_roles_updated_at  BEFORE UPDATE ON roles  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_skills_updated_at BEFORE UPDATE ON skills FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_users_updated_at  BEFORE UPDATE ON users  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ===== indexes =====
CREATE INDEX idx_jobs_role_last_seen   ON jobs (role_id, last_seen_at DESC);
CREATE INDEX idx_jobs_last_seen        ON jobs (last_seen_at);
CREATE INDEX idx_job_skills_skill      ON job_skills (skill_id);
CREATE INDEX idx_refresh_tokens_user   ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (family_id);
CREATE INDEX idx_history_user_created  ON user_analysis_history (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS user_analysis_history;
DROP TABLE IF EXISTS user_bookmarks;
DROP TABLE IF EXISTS user_skills;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS sync_logs;
DROP TABLE IF EXISTS job_skills;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS skill_implications;
DROP TABLE IF EXISTS skill_aliases;
DROP TABLE IF EXISTS skills;
DROP TABLE IF EXISTS roles;
DROP FUNCTION IF EXISTS set_updated_at();
