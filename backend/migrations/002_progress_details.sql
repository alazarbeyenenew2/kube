-- Guided-exercise and knowledge-check progress per lesson.
ALTER TABLE user_lesson_progress
    ADD COLUMN exercises_done JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN check_passed   BOOLEAN NOT NULL DEFAULT false;

-- Commands run since the lab was created or last reset (for efficiency scoring)
-- are tracked inside the cluster snapshot; record resets for analytics.
ALTER TABLE lab_sessions
    ADD COLUMN reset_count INT NOT NULL DEFAULT 0;

CREATE INDEX challenge_attempts_challenge ON challenge_attempts (challenge_id, created_at DESC);
CREATE INDEX user_lesson_progress_user ON user_lesson_progress (user_id, completed_at);
CREATE INDEX audit_events_created ON audit_events (created_at DESC);
CREATE INDEX user_sessions_expiry ON user_sessions (expires_at);
