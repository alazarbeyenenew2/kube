-- Identity ------------------------------------------------------------------
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'learner' CHECK (role IN ('learner', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower ON users (lower(email));

CREATE TABLE user_sessions (
    token_hash  TEXT PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX user_sessions_user ON user_sessions (user_id);

-- Course content --------------------------------------------------------------
CREATE TABLE courses (
    id           TEXT PRIMARY KEY,
    title        TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    level        TEXT NOT NULL DEFAULT 'Beginner → Advanced',
    est_hours    INT  NOT NULL DEFAULT 0,
    published    BOOLEAN NOT NULL DEFAULT false,
    position     INT  NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE modules (
    id           TEXT PRIMARY KEY,
    course_id    TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    position     INT  NOT NULL,
    title        TEXT NOT NULL,
    goal         TEXT NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    coming_soon  BOOLEAN NOT NULL DEFAULT false,
    planned      JSONB NOT NULL DEFAULT '[]',
    published    BOOLEAN NOT NULL DEFAULT false,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX modules_course ON modules (course_id, position);

CREATE TABLE lessons (
    id           TEXT PRIMARY KEY,
    module_id    TEXT NOT NULL REFERENCES modules(id) ON DELETE CASCADE,
    position     INT  NOT NULL,
    title        TEXT NOT NULL,
    est_minutes  INT  NOT NULL DEFAULT 10,
    body         JSONB NOT NULL,
    published    BOOLEAN NOT NULL DEFAULT false,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX lessons_module ON lessons (module_id, position);

CREATE TABLE challenges (
    id           TEXT PRIMARY KEY,
    module_id    TEXT NOT NULL REFERENCES modules(id) ON DELETE CASCADE,
    position     INT  NOT NULL,
    title        TEXT NOT NULL,
    body         JSONB NOT NULL,
    published    BOOLEAN NOT NULL DEFAULT false,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX challenges_module ON challenges (module_id, position);

-- Learning progress -------------------------------------------------------------
CREATE TABLE user_lesson_progress (
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    lesson_id        TEXT NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    started_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at     TIMESTAMPTZ,
    time_spent_sec   INT NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, lesson_id)
);

CREATE TABLE challenge_hint_usage (
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    challenge_id   TEXT NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    hints_revealed INT  NOT NULL DEFAULT 0,
    started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, challenge_id)
);

CREATE TABLE challenge_attempts (
    id             BIGSERIAL PRIMARY KEY,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    challenge_id   TEXT NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    score          INT NOT NULL,
    passed         BOOLEAN NOT NULL,
    hints_used     INT NOT NULL DEFAULT 0,
    commands_count INT NOT NULL DEFAULT 0,
    breakdown      JSONB NOT NULL,
    results        JSONB NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX challenge_attempts_user ON challenge_attempts (user_id, challenge_id, created_at DESC);

-- Lab state ------------------------------------------------------------------------
CREATE TABLE lab_sessions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    context      TEXT NOT NULL,
    template     TEXT NOT NULL,
    state        JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX lab_sessions_user_context ON lab_sessions (user_id, context);
CREATE INDEX lab_sessions_expiry ON lab_sessions (expires_at);

CREATE TABLE lab_command_history (
    id         BIGSERIAL PRIMARY KEY,
    lab_id     UUID NOT NULL REFERENCES lab_sessions(id) ON DELETE CASCADE,
    command    TEXT NOT NULL,
    is_error   BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX lab_command_history_lab ON lab_command_history (lab_id, id DESC);

-- Audit ----------------------------------------------------------------------------
CREATE TABLE audit_events (
    id         BIGSERIAL PRIMARY KEY,
    actor_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    action     TEXT NOT NULL,
    target     TEXT NOT NULL,
    detail     JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
