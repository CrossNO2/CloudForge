# ClubHub — Authorization Matrix (RBAC + Data Scope, v3.0)

ClubHub v3.0 is an **admin-only internal management system** enforcing **RBAC + Tenant/Department Data Scope** strictly on the backend.

---

## 1. MVP Login Scope Rules

- Only **four administrative roles** can hold login accounts in MVP: `SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`.
- Ordinary club members (`MEMBER`) and applicants (`APPLICANT`) **do not have login accounts** in MVP and are excluded from system authentication.
- `club_id` and `department_id` access scopes are resolved from verified backend role assignments—never trusted from client request bodies.
- Organizational `Position` (`organization-service`) never grants system authorization `Role` (`identity-service`).

---

## 2. Permission Matrix

Legend: `All` = platform-wide | `Club` = own `club_id` | `Dept` = own `club_id` + `department_id` | `Self` = own admin account | `—` = Denied (`403 Forbidden`)

| Module & Action | `SUPER_ADMIN` | `CLUB_ADMIN` | `BOARD_MEMBER` | `DEPARTMENT_LEADER` |
|---|---|---|---|---|
| **Identity & Access** | | | | |
| Login / Refresh / Logout / View Own Profile | Self | Self | Self | Self |
| Create Club / Provision `CLUB_ADMIN` | All | — | — | — |
| Create Club Admin Account (`BOARD_MEMBER` / `DEPARTMENT_LEADER`) & Assign Roles | All | Club | — | — |
| Revoke Sessions / Disable Admin Account | All | Club | — | — |
| **Members** | | | | |
| Create / Update Member Profile | All | Club | Club | Dept *(allowed fields)* |
| Search / Filter / View Members & History | All | Club | Club | Dept |
| Change Member Lifecycle Status | All | Club | Club | — |
| **Spreadsheet Synchronization** | | | | |
| Configure Data Sources & Column Mappings | All | Club | Club | — |
| Upload / Preview / Confirm Sync & Resolve Conflicts | All | Club | Club | — |
| View Sync History | All | Club | Club | — |
| **Organization** | | | | |
| Create / Update Departments & Positions | All | Club | Club | — |
| View Departments & Positions | All | Club | Club | Club |
| Assign / Transfer Member Department | All | Club | Club | — |
| Appoint / Revoke `CLUB` Position | All | Club | Club | — |
| Appoint / Revoke `DEPARTMENT` Position | All | Club | Club | Dept |
| **Events** | | | | |
| Create / Update / Publish / Cancel / Complete Event | All | Club | Club | Dept |
| Add / Remove Event Participants | All | Club | Club | Dept |
| List Events & Participants | All | Club | Club | Dept |
| **Admin-Managed Attendance** | | | | |
| Create / Open / Close Attendance Session | All | Club | Club | Dept |
| Record Single / Bulk / Import Attendance | All | Club | Club | Dept |
| Correct Existing Attendance Status (with reason) | All | Club | Club | — |
| View Attendance Records & Change History | All | Club | Club | Dept |
| **Dashboard & Audit** | | | | |
| View Club / Department Dashboard & Reports | All | Club | Club | Dept |
| View Operational Audit Logs | All | Club | — | — |

> **MVP Permission Policy (D3A)**: MVP uses deterministic default permissions bound to the four administrative roles above. Per-account permission overrides (`account_club_permissions`) are deferred until clubs demonstrate an operational need for fine-grained per-user overrides.

---

## 3. Mandatory Security & Anti-Escalation Test Cases

Every service test suite (`M2`–`M9`) must include negative authorization tests for:
1. **Unauthenticated Access**: Missing or malformed Bearer JWT → `401 Unauthorized`.
2. **Invalid / Reused Refresh Token**: Expired or reused refresh token revokes token family → `401 Unauthorized`.
3. **Brute-Force Login Protection**: Repeated failed login attempts trigger rate limit / temporary lockout (`429 Too Many Requests` / `403 Forbidden`).
4. **Cross-Club Isolation**: `CLUB_ADMIN` of Club A accessing `/api/v1/clubs/{club_B_id}/...` → `403 Forbidden`.
5. **Cross-Department Isolation**: `DEPARTMENT_LEADER` of Dept X reading or modifying Dept Y members/events → `403 Forbidden`.
6. **Privilege Escalation**: `DEPARTMENT_LEADER` attempting to create admin accounts, assign `CLUB_ADMIN`, or view global audit logs → `403 Forbidden`.
7. **Position ≠ Role Enforcement**: A `Member` holding organizational position *Department Head* has zero system login/access unless explicitly granted an admin `Account` and `Role`.
