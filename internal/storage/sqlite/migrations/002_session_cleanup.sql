CREATE INDEX idx_sessions_expiry ON sessions(expires_at, revoked_at);
CREATE INDEX idx_education_reviews_status ON education_reviews(status, athlete_id);
