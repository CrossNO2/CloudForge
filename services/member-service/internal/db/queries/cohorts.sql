-- name: CreateUniversityCohort :one
INSERT INTO university_cohorts (id, club_id, code, label)
VALUES ($1, $2, UPPER(TRIM(sqlc.arg(code)::text)), TRIM(sqlc.arg(label)::text))
RETURNING id, club_id, code, label, created_at;

-- name: ListUniversityCohorts :many
SELECT id, club_id, code, label, created_at
FROM university_cohorts
WHERE club_id = $1
ORDER BY code ASC;

-- name: CreateClubCohort :one
INSERT INTO club_cohorts (id, club_id, code, label)
VALUES ($1, $2, UPPER(TRIM(sqlc.arg(code)::text)), TRIM(sqlc.arg(label)::text))
RETURNING id, club_id, code, label, created_at;

-- name: ListClubCohorts :many
SELECT id, club_id, code, label, created_at
FROM club_cohorts
WHERE club_id = $1
ORDER BY code ASC;
