-- Idempotent synthetic local development seed data (for Docker Compose local stack only).
-- Never run against production environments.

\connect organization_db

INSERT INTO clubs (id, code, name, description, status)
VALUES (
    '11111111-1111-4111-8111-111111111101',
    'CLOUDFORGE',
    'CloudForge Innovation Club',
    'Student cloud engineering, backend architecture, and DevOps community.',
    'ACTIVE'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO departments (id, club_id, code, name, description, status)
VALUES
    ('11111111-1111-4111-8111-111111111201', '11111111-1111-4111-8111-111111111101', 'TECH', 'Engineering & Cloud', 'Backend services, distributed systems, and cloud infrastructure.', 'ACTIVE'),
    ('11111111-1111-4111-8111-111111111202', '11111111-1111-4111-8111-111111111101', 'MEDIA', 'Media & Operations', 'Event coordination, design, and member communications.', 'ACTIVE')
ON CONFLICT (id) DO NOTHING;

INSERT INTO positions (id, club_id, code, name, scope)
VALUES
    ('11111111-1111-4111-8111-111111111301', '11111111-1111-4111-8111-111111111101', 'CLUB_PRESIDENT', 'Club President', 'CLUB'),
    ('11111111-1111-4111-8111-111111111302', '11111111-1111-4111-8111-111111111101', 'DEPT_LEAD', 'Department Lead', 'DEPARTMENT')
ON CONFLICT (id) DO NOTHING;

\connect member_db

INSERT INTO university_cohorts (id, club_id, code, label)
VALUES
    ('11111111-1111-4111-8111-111111111401', '11111111-1111-4111-8111-111111111101', 'K18', 'University Cohort K18'),
    ('11111111-1111-4111-8111-111111111402', '11111111-1111-4111-8111-111111111101', 'K19', 'University Cohort K19')
ON CONFLICT (id) DO NOTHING;

INSERT INTO club_cohorts (id, club_id, code, label)
VALUES
    ('11111111-1111-4111-8111-111111111501', '11111111-1111-4111-8111-111111111101', 'GEN4', 'Generation 4'),
    ('11111111-1111-4111-8111-111111111502', '11111111-1111-4111-8111-111111111101', 'GEN5', 'Generation 5')
ON CONFLICT (id) DO NOTHING;

INSERT INTO members (
    id, club_id, member_code, full_name, email, university_cohort_id, club_cohort_id, current_department_id, status, joined_at
)
VALUES
    (
        '11111111-1111-4111-8111-111111111601',
        '11111111-1111-4111-8111-111111111101',
        'CF-2026-001',
        'Nguyen Van An',
        'an.nguyen@cloudforge.local',
        '11111111-1111-4111-8111-111111111401',
        '11111111-1111-4111-8111-111111111501',
        '11111111-1111-4111-8111-111111111201',
        'ACTIVE',
        '2025-09-01'
    ),
    (
        '11111111-1111-4111-8111-111111111602',
        '11111111-1111-4111-8111-111111111101',
        'CF-2026-002',
        'Tran Thi Binh',
        'binh.tran@cloudforge.local',
        '11111111-1111-4111-8111-111111111402',
        '11111111-1111-4111-8111-111111111502',
        '11111111-1111-4111-8111-111111111201',
        'ACTIVE',
        '2026-01-15'
    ),
    (
        '11111111-1111-4111-8111-111111111603',
        '11111111-1111-4111-8111-111111111101',
        'CF-2026-003',
        'Le Minh Chau',
        'chau.le@cloudforge.local',
        '11111111-1111-4111-8111-111111111402',
        '11111111-1111-4111-8111-111111111502',
        '11111111-1111-4111-8111-111111111202',
        'ACTIVE',
        '2026-02-01'
    )
ON CONFLICT (id) DO NOTHING;

\connect organization_db

INSERT INTO member_department_assignments (
    id, club_id, member_id, department_id, assigned_by_account_id, note
)
VALUES
    (
        '11111111-1111-4111-8111-111111111701',
        '11111111-1111-4111-8111-111111111101',
        '11111111-1111-4111-8111-111111111601',
        '11111111-1111-4111-8111-111111111201',
        '00000000-0000-4000-8000-000000000001',
        'Initial synthetic seed assignment'
    ),
    (
        '11111111-1111-4111-8111-111111111702',
        '11111111-1111-4111-8111-111111111101',
        '11111111-1111-4111-8111-111111111602',
        '11111111-1111-4111-8111-111111111201',
        '00000000-0000-4000-8000-000000000001',
        'Initial synthetic seed assignment'
    ),
    (
        '11111111-1111-4111-8111-111111111703',
        '11111111-1111-4111-8111-111111111101',
        '11111111-1111-4111-8111-111111111603',
        '11111111-1111-4111-8111-111111111202',
        '00000000-0000-4000-8000-000000000001',
        'Initial synthetic seed assignment'
    )
ON CONFLICT (id) DO NOTHING;

\connect event_db

INSERT INTO event_categories (id, club_id, code, name)
VALUES
    ('22222222-2222-4222-8222-222222222101', '11111111-1111-4111-8111-111111111101', 'WORKSHOP', 'Technical Workshop'),
    ('22222222-2222-4222-8222-222222222102', '11111111-1111-4111-8111-111111111101', 'MEETING', 'Club All-Hands')
ON CONFLICT (id) DO NOTHING;

INSERT INTO events (
    id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id
)
VALUES (
    '22222222-2222-4222-8222-222222222201',
    '11111111-1111-4111-8111-111111111101',
    '11111111-1111-4111-8111-111111111201',
    '22222222-2222-4222-8222-222222222101',
    'Cloud Architecture Kickoff 2026',
    'Hands-on walkthrough of microservices, Docker Compose, and observability.',
    'Room B1-302',
    '2026-12-20T09:00:00Z',
    '2026-12-20T16:30:00Z',
    50,
    2,
    'PUBLISHED',
    '00000000-0000-4000-8000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO event_participants (
    id, club_id, event_id, member_id, status, added_by_account_id
)
VALUES
    (
        '22222222-2222-4222-8222-222222222301',
        '11111111-1111-4111-8111-111111111101',
        '22222222-2222-4222-8222-222222222201',
        '11111111-1111-4111-8111-111111111601',
        'REGISTERED',
        '00000000-0000-4000-8000-000000000001'
    ),
    (
        '22222222-2222-4222-8222-222222222302',
        '11111111-1111-4111-8111-111111111101',
        '22222222-2222-4222-8222-222222222201',
        '11111111-1111-4111-8111-111111111602',
        'REGISTERED',
        '00000000-0000-4000-8000-000000000001'
    )
ON CONFLICT (id) DO NOTHING;

\connect attendance_db

INSERT INTO attendance_sessions (
    id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id
)
VALUES (
    '33333333-3333-4333-8333-333333333101',
    '11111111-1111-4111-8111-111111111101',
    '22222222-2222-4222-8222-222222222201',
    'Morning Opening Session',
    'MORNING',
    '2026-12-20T09:00:00Z',
    '2026-12-20T12:00:00Z',
    'OPEN',
    '00000000-0000-4000-8000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO attendance_records (
    id, club_id, session_id, event_id, member_id, status, recorded_by_account_id, note
)
VALUES (
    '44444444-4444-4444-8444-444444444101',
    '11111111-1111-4111-8111-111111111101',
    '33333333-3333-4333-8333-333333333101',
    '22222222-2222-4222-8222-222222222201',
    '11111111-1111-4111-8111-111111111601',
    'PRESENT',
    '00000000-0000-4000-8000-000000000001',
    'Synthetic local seed check-in'
)
ON CONFLICT (id) DO NOTHING;
