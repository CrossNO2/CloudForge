# ClubHub — Authorization Matrix (RBAC + Data Scope)

ClubHub enforces **Role-Based Access Control (RBAC)** combined with **Tenant & Department Data Scope** strictly on the backend.

---

## 1. Scope Enforcement Model

Every authenticated JWT carries `account_id` and scoped role claims (or resolved scope via Identity):
- **Platform Scope (`SUPER_ADMIN`)**: Permitted across clubs for club provisioning and top-level admin assignment.
- **Club Scope (`club_id`)**: Required for `CLUB_ADMIN`, `BOARD_MEMBER`, `MEMBER`. Queries and mutations must match the target `club_id`.
- **Department Scope (`club_id` + `department_id`)**: Required for `DEPARTMENT_LEADER`. Operations are restricted to records belonging to their assigned `department_id` within `club_id`.
- **Self Scope**: `MEMBER` / `APPLICANT` actions such as viewing own profile, registering self for an event, or checking self in via QR.

> **Frontend Rule**: UI visibility is purely cosmetic. Every service endpoint must validate role permissions and `club_id` / `department_id` ownership independently.

---

## 2. Permission Matrix

Legend: `All` = platform-wide | `Club` = own `club_id` | `Dept` = own `club_id` + `department_id` | `Self` = own record only | `Pub` = published/public only | `—` = Denied (`403 Forbidden`)

| Service & Action | `SUPER_ADMIN` | `CLUB_ADMIN` | `BOARD_MEMBER` | `DEPARTMENT_LEADER` | `MEMBER` | `APPLICANT` |
|---|---|---|---|---|---|---|
| **Identity** | | | | | | |
| Register / Login / Refresh / Logout | Self | Self | Self | Self | Self | Self |
| Create Club / Assign `CLUB_ADMIN` | All | — | — | — | — | — |
| Assign/Revoke Club Roles (`BOARD`, `DEPT_LEADER`, `MEMBER`) | All | Club | — | — | — | — |
| **Member** | | | | | | |
| Create / Update Member Profile | All | Club | Club | Dept | — | — |
| Read / Search Members | All | Club | Club | Dept | Self | — |
| Change Member Lifecycle Status | All | Club | Club | — | — | — |
| View Member Status History | All | Club | Club | Dept | Self | — |
| Manage Cohorts (`University` / `Club`) | All | Club | Club | — | — | — |
| **Organization** | | | | | | |
| Create / Update Club | All | Club (Read/Update) | — | — | — | — |
| Create / Update Departments & Positions | All | Club | Club | — | — | — |
| View Departments & Positions | All | Club | Club | Club | Club | — |
| Assign / Transfer Member Department | All | Club | Club | — | — | — |
| Appoint / Revoke `CLUB` Position | All | Club | Club | — | — | — |
| Appoint / Revoke `DEPARTMENT` Position | All | Club | Club | Dept | — | — |
| **Event** | | | | | | |
| Create / Update / Publish / Cancel Event | All | Club | Club | Dept | — | — |
| View Published Events | All | Club | Club | Club | Club | Pub |
| Register / Cancel Event Participation | All | Self | Self | Self | Self | — |
| List Event Registrations | All | Club | Club | Dept | — | — |
| **Attendance** | | | | | | |
| Create / Open / Close Attendance Session | All | Club | Club | Dept | — | — |
| Rotate / Revoke QR Token | All | Club | Club | Dept | — | — |
| QR Check-In | — | Self | Self | Self | Self | — |
| Manual Attendance Fallback | All | Club | Club | Dept | — | — |
| View Attendance Records | All | Club | Club | Dept | Self | — |

---

## 3. Mandatory Security & Anti-Escalation Test Cases

Every service test suite (`M2`–`M6`) must include negative authorization tests for:
1. **Unauthenticated Request**: Missing or malformed Bearer token → `401 Unauthorized`.
2. **Expired / Revoked Token**: Expired JWT or revoked refresh token reuse → `401 Unauthorized`.
3. **Cross-Club Access**: `CLUB_ADMIN` of Club A calling `/api/v1/clubs/{club_B_id}/...` → `403 Forbidden`.
4. **Cross-Department Access**: `DEPARTMENT_LEADER` of Dept X modifying Dept Y's event/session → `403 Forbidden`.
5. **Privilege Escalation**: `MEMBER` attempting to assign themselves `CLUB_ADMIN` or approve manual attendance → `403 Forbidden`.
6. **Position vs. Role Confusion**: Member holding organizational `Position = "Department Head"` with `Role = MEMBER` attempting admin write endpoints → `403 Forbidden`.
