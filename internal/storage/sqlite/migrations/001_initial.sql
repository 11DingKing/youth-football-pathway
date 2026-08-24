CREATE TABLE centers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    district TEXT NOT NULL,
    timezone TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE(name, district)
);

CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    center_id INTEGER NOT NULL REFERENCES centers(id),
    email TEXT NOT NULL COLLATE NOCASE UNIQUE,
    display_name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('director', 'coach', 'discipline_officer')),
    password_hash TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_user_active ON sessions(user_id, expires_at) WHERE revoked_at IS NULL;

CREATE TABLE athletes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    center_id INTEGER NOT NULL REFERENCES centers(id),
    registration_no TEXT NOT NULL,
    full_name TEXT NOT NULL,
    birth_date TEXT NOT NULL,
    school_name TEXT NOT NULL,
    guardian_name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'active', 'suspended', 'graduated')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(center_id, registration_no)
);
CREATE INDEX idx_athletes_center_status ON athletes(center_id, status, id);

CREATE TABLE education_reviews (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    athlete_id INTEGER NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
    term TEXT NOT NULL,
    attendance_percent INTEGER NOT NULL CHECK (attendance_percent BETWEEN 0 AND 100),
    status TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    notes TEXT NOT NULL DEFAULT '',
    reviewed_by INTEGER REFERENCES users(id),
    reviewed_at TEXT,
    created_at TEXT NOT NULL,
    UNIQUE(athlete_id, term)
);

CREATE TABLE training_plans (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    center_id INTEGER NOT NULL REFERENCES centers(id),
    coach_id INTEGER NOT NULL REFERENCES users(id),
    title TEXT NOT NULL,
    age_group TEXT NOT NULL CHECK (age_group IN ('U10', 'U12', 'U15', 'U18')),
    venue TEXT NOT NULL,
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity BETWEEN 1 AND 80),
    assigned INTEGER NOT NULL DEFAULT 0 CHECK (assigned >= 0 AND assigned <= capacity),
    status TEXT NOT NULL CHECK (status IN ('draft', 'published', 'completed', 'cancelled')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_training_plans_schedule ON training_plans(center_id, venue, starts_at, ends_at);

CREATE TABLE plan_assignments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    plan_id INTEGER NOT NULL REFERENCES training_plans(id) ON DELETE CASCADE,
    athlete_id INTEGER NOT NULL REFERENCES athletes(id),
    status TEXT NOT NULL CHECK (status IN ('enrolled', 'attended', 'excused', 'withdrawn')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(plan_id, athlete_id)
);
CREATE INDEX idx_assignments_athlete ON plan_assignments(athlete_id, status);

CREATE TABLE competitions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    host_center_id INTEGER NOT NULL REFERENCES centers(id),
    name TEXT NOT NULL,
    age_group TEXT NOT NULL CHECK (age_group IN ('U10', 'U12', 'U15', 'U18')),
    registration_deadline TEXT NOT NULL,
    starts_at TEXT NOT NULL,
    team_capacity INTEGER NOT NULL CHECK (team_capacity BETWEEN 2 AND 128),
    registered INTEGER NOT NULL DEFAULT 0 CHECK (registered >= 0 AND registered <= team_capacity),
    status TEXT NOT NULL CHECK (status IN ('draft', 'open', 'locked', 'completed', 'cancelled')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_competitions_status_start ON competitions(status, starts_at);

CREATE TABLE registrations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    competition_id INTEGER NOT NULL REFERENCES competitions(id),
    center_id INTEGER NOT NULL REFERENCES centers(id),
    idempotency_key TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('confirmed', 'frozen', 'withdrawn')),
    created_by INTEGER NOT NULL REFERENCES users(id),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(competition_id, center_id),
    UNIQUE(center_id, idempotency_key)
);

CREATE TABLE discipline_cases (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    center_id INTEGER NOT NULL REFERENCES centers(id),
    athlete_id INTEGER NOT NULL REFERENCES athletes(id),
    competition_id INTEGER REFERENCES competitions(id),
    reason TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'investigating', 'resolved', 'appealed', 'closed')),
    resolution TEXT NOT NULL DEFAULT '',
    opened_by INTEGER NOT NULL REFERENCES users(id),
    resolved_by INTEGER REFERENCES users(id),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_cases_athlete_status ON discipline_cases(athlete_id, status);

CREATE TABLE audit_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_id INTEGER NOT NULL REFERENCES users(id),
    center_id INTEGER NOT NULL REFERENCES centers(id),
    action TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id INTEGER NOT NULL,
    result TEXT NOT NULL,
    request_id TEXT NOT NULL,
    metadata TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);
CREATE INDEX idx_audit_center_created ON audit_events(center_id, created_at DESC, id DESC);
CREATE INDEX idx_audit_object ON audit_events(object_type, object_id, id);

CREATE TABLE outbox_jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    payload TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'leased', 'delivered', 'dead')),
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TEXT NOT NULL,
    lease_until TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_outbox_claim ON outbox_jobs(status, available_at, lease_until, id);

CREATE TABLE idempotency_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    center_id INTEGER NOT NULL REFERENCES centers(id),
    scope TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE(center_id, scope, idempotency_key)
);
