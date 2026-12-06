-- name: CreateMember :one
INSERT INTO members (
    id,
    club_id,
    account_id,
    member_code,
    full_name,
    date_of_birth,
    email,
    phone,
    gender,
    hometown,
    university_cohort_id,
    club_cohort_id,
    current_department_id,
    status,
    joined_at
) VALUES (
    $1, $2, $3, TRIM(sqlc.arg(member_code)::text), TRIM(sqlc.arg(full_name)::text), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
RETURNING id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at;

-- name: GetMemberByID :one
SELECT id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at
FROM members
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: GetMemberByCode :one
SELECT id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at
FROM members
WHERE club_id = $1
  AND member_code = TRIM(sqlc.arg(member_code)::text)
LIMIT 1;

-- name: SetMemberMissingFromSource :execrows
UPDATE members
SET missing_from_source = $3,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2;

-- name: UpdateMemberProfile :one
UPDATE members
SET full_name = COALESCE(sqlc.narg(full_name)::text, full_name),
    date_of_birth = COALESCE(sqlc.narg(date_of_birth)::date, date_of_birth),
    email = COALESCE(sqlc.narg(email)::text, email),
    phone = COALESCE(sqlc.narg(phone)::text, phone),
    gender = COALESCE(sqlc.narg(gender)::text, gender),
    hometown = COALESCE(sqlc.narg(hometown)::text, hometown),
    university_cohort_id = COALESCE(sqlc.narg(university_cohort_id)::uuid, university_cohort_id),
    club_cohort_id = COALESCE(sqlc.narg(club_cohort_id)::uuid, club_cohort_id),
    joined_at = COALESCE(sqlc.narg(joined_at)::date, joined_at),
    updated_at = NOW()
WHERE club_id = sqlc.arg(club_id)
  AND id = sqlc.arg(id)
RETURNING id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at;

-- name: UpdateMemberStatus :one
UPDATE members
SET status = $3,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2
RETURNING id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at;

-- name: UpdateMemberDepartmentProjection :execrows
UPDATE members
SET current_department_id = $3,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2;

-- name: CountMembers :one
SELECT COUNT(*)::bigint
FROM members
WHERE club_id = sqlc.arg(club_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(department_id)::uuid IS NULL OR current_department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(missing_from_source)::boolean IS NULL OR missing_from_source = sqlc.narg(missing_from_source)::boolean)
  AND (sqlc.narg(university_cohort_id)::uuid IS NULL OR university_cohort_id = sqlc.narg(university_cohort_id)::uuid)
  AND (sqlc.narg(club_cohort_id)::uuid IS NULL OR club_cohort_id = sqlc.narg(club_cohort_id)::uuid)
  AND (
      sqlc.narg(query_text)::text IS NULL
      OR full_name ILIKE '%' || sqlc.narg(query_text)::text || '%'
      OR member_code ILIKE '%' || sqlc.narg(query_text)::text || '%'
      OR COALESCE(email, '') ILIKE '%' || sqlc.narg(query_text)::text || '%'
  );

-- name: ListMembers :many
SELECT id, club_id, account_id, member_code, full_name, date_of_birth, email, phone, gender, hometown, university_cohort_id, club_cohort_id, current_department_id, status, joined_at, missing_from_source, created_at, updated_at
FROM members
WHERE club_id = sqlc.arg(club_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(department_id)::uuid IS NULL OR current_department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(missing_from_source)::boolean IS NULL OR missing_from_source = sqlc.narg(missing_from_source)::boolean)
  AND (sqlc.narg(university_cohort_id)::uuid IS NULL OR university_cohort_id = sqlc.narg(university_cohort_id)::uuid)
  AND (sqlc.narg(club_cohort_id)::uuid IS NULL OR club_cohort_id = sqlc.narg(club_cohort_id)::uuid)
  AND (
      sqlc.narg(query_text)::text IS NULL
      OR full_name ILIKE '%' || sqlc.narg(query_text)::text || '%'
      OR member_code ILIKE '%' || sqlc.narg(query_text)::text || '%'
      OR COALESCE(email, '') ILIKE '%' || sqlc.narg(query_text)::text || '%'
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: InsertMemberStatusHistory :one
INSERT INTO member_status_history (
    id,
    club_id,
    member_id,
    from_status,
    to_status,
    reason,
    changed_by_account_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, club_id, member_id, from_status, to_status, reason, changed_by_account_id, changed_at;

-- name: ListMemberStatusHistory :many
SELECT id, club_id, member_id, from_status, to_status, reason, changed_by_account_id, changed_at
FROM member_status_history
WHERE club_id = $1
  AND member_id = $2
ORDER BY changed_at DESC;
