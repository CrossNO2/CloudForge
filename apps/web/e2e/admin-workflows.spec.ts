import { expect, test } from "@playwright/test";

const CLUB_ID = "11111111-1111-4111-8111-111111111111";
const DEPT_ART_ID = "22222222-2222-4222-8222-222222222222";
const SOURCE_ID = "33333333-3333-4333-8333-333333333333";
const RUN_ID = "44444444-4444-4444-8444-444444444444";
const CONFLICT_ID = "55555555-5555-4555-8555-555555555555";
const MEMBER_ID = "66666666-6666-4666-8666-666666666666";

test.describe("ClubHub Admin Console Workflows", () => {
  test("CLUB_ADMIN logs in (VI default), inspects dashboard, creates & edits member detail, and completes sync workflow", async ({
    page,
  }) => {
    const membersList = [
      {
        id: MEMBER_ID,
        club_id: CLUB_ID,
        member_code: "CF001",
        full_name: "Nguyen Van A",
        email: "a.club@hau.edu.vn",
        phone: "0901234567",
        hometown: "Ha Noi",
        status: "ACTIVE",
        missing_from_source: false,
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      },
    ];

    let loggedIn = false;
    const adminAccount = {
      id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
      email: "admin@clubhub.edu",
      full_name: "Chu Nhiem CLB Ve",
      status: "ACTIVE",
      created_at: new Date().toISOString(),
    };
    const adminRoles = [{ role_code: "CLUB_ADMIN", club_id: CLUB_ID }];

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = req.url();
      const method = req.method();

      if (url.endsWith("/api/auth/session") && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(
            loggedIn
              ? { authenticated: true, account: adminAccount, roles: adminRoles, activeClubId: CLUB_ID }
              : { authenticated: false },
          ),
        });
      }

      if (url.endsWith("/api/auth/login") && method === "POST") {
        expect(req.headers()["x-requested-with"]).toBe("ClubHub-BFF");
        loggedIn = true;
        await page.context().addCookies([
          { name: "clubhub_sid", value: "e2e-mock-sid", url: "http://127.0.0.1:3000", httpOnly: true, sameSite: "Lax" },
          { name: "clubhub_csrf", value: "e2e-mock-csrf", url: "http://127.0.0.1:3000", httpOnly: false, sameSite: "Lax" },
        ]);
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            authenticated: true,
            account: adminAccount,
            roles: adminRoles,
            activeClubId: CLUB_ID,
          }),
        });
      }

      if (url.includes("/dashboard/overview")) {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            club_id: CLUB_ID,
            generated_at: new Date().toISOString(),
            members: {
              total: 42,
              active: 38,
              inactive: 2,
              alumni: 2,
              on_leave: 0,
              suspended: 0,
              rejoined: 0,
              missing_from_source: 1,
            },
            department_breakdown: [
              { department_id: DEPT_ART_ID, department_name: "Ban My Thuat", member_count: 25 },
            ],
            university_cohorts: [{ code: "K24", label: "Khoa 2024", member_count: 30 }],
            club_cohorts: [{ code: "GEN12", label: "The he 12", member_count: 20 }],
            organization: { active_departments: 3, positions_count: 5 },
            events: {
              total: 6,
              draft: 1,
              published: 3,
              completed: 2,
              cancelled: 0,
              registered_participations: 75,
            },
            attendance: {
              total_sessions: 4,
              present_count: 60,
              absent_count: 10,
              excused_count: 5,
              attendance_rate: 0.8,
            },
          }),
        });
      }

      if (url.endsWith(`/clubs/${CLUB_ID}/members/${MEMBER_ID}/status-history`) && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            data: [
              {
                id: "99999999-9999-4999-8999-999999999999",
                club_id: CLUB_ID,
                member_id: MEMBER_ID,
                from_status: null,
                to_status: "ACTIVE",
                reason: "Initial registration",
                changed_by_account_id: adminAccount.id,
                changed_at: new Date().toISOString(),
              },
            ],
          }),
        });
      }

      if (url.endsWith(`/clubs/${CLUB_ID}/members/${MEMBER_ID}/organization-history`) && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            club_id: CLUB_ID,
            member_id: MEMBER_ID,
            department_assignments: [
              {
                id: "abababab-abab-4bab-8bab-abababababab",
                department_id: DEPT_ART_ID,
                start_date: new Date().toISOString(),
              },
            ],
            position_appointments: [],
          }),
        });
      }

      if (url.endsWith(`/clubs/${CLUB_ID}/members/${MEMBER_ID}`) && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(membersList[0]),
        });
      }

      if (url.endsWith(`/clubs/${CLUB_ID}/members/${MEMBER_ID}`) && method === "PATCH") {
        const body = req.postDataJSON() as { full_name?: string; hometown?: string };
        membersList[0] = {
          ...membersList[0],
          full_name: body.full_name ?? membersList[0].full_name,
          hometown: body.hometown ?? membersList[0].hometown,
          updated_at: new Date().toISOString(),
        };
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(membersList[0]),
        });
      }

      if (url.includes(`/clubs/${CLUB_ID}/members`) && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            data: membersList,
            pagination: { page: 1, page_size: 50, total_items: membersList.length, total_pages: 1 },
          }),
        });
      }

      if (url.includes(`/clubs/${CLUB_ID}/members`) && method === "POST") {
        expect(req.headers()["x-requested-with"]).toBe("ClubHub-BFF");
        const body = req.postDataJSON() as { member_code: string; full_name: string; email?: string };
        const created = {
          id: "77777777-7777-4777-8777-777777777777",
          club_id: CLUB_ID,
          member_code: body.member_code,
          full_name: body.full_name,
          email: body.email ?? "",
          phone: "",
          hometown: "",
          status: "ACTIVE",
          missing_from_source: false,
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        };
        membersList.push(created);
        return route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify(created) });
      }

      if (url.endsWith("/sync/sources") && method === "GET") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            data: [
              {
                id: SOURCE_ID,
                club_id: CLUB_ID,
                source_type: "CSV",
                source_name: "CLB Ve Roster",
                status: "ACTIVE",
                created_at: new Date().toISOString(),
              },
            ],
          }),
        });
      }

      if (url.endsWith("/sync/runs") && method === "GET") {
        return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ data: [] }) });
      }

      if (url.endsWith("/sync/imports/preview") && method === "POST") {
        return route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify({
            sync_run: {
              id: RUN_ID,
              club_id: CLUB_ID,
              data_source_id: SOURCE_ID,
              triggered_by_account_id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
              status: "PENDING",
              total_read: 1,
              created_count: 0,
              updated_count: 0,
              unchanged_count: 0,
              error_count: 0,
              conflict_count: 1,
              missing_from_source_count: 0,
              started_at: new Date().toISOString(),
            },
            conflicts: [
              {
                id: CONFLICT_ID,
                sync_run_id: RUN_ID,
                member_id: MEMBER_ID,
                field_name: "email",
                clubhub_value: "a.club@hau.edu.vn",
                source_value: "a.new@hau.edu.vn",
                resolution_status: "OPEN",
              },
            ],
            items: [
              {
                id: "88888888-8888-4888-8888-888888888888",
                row_number: 2,
                member_id: MEMBER_ID,
                classification: "CONFLICT",
                raw_payload: { member_code: "CF001", email: "a.new@hau.edu.vn" },
              },
            ],
          }),
        });
      }

      if (url.endsWith(`/conflicts/${CONFLICT_ID}/resolve`) && method === "POST") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            id: CONFLICT_ID,
            sync_run_id: RUN_ID,
            member_id: MEMBER_ID,
            field_name: "email",
            clubhub_value: "a.club@hau.edu.vn",
            source_value: "a.new@hau.edu.vn",
            resolution_status: "KEEP_CLUBHUB",
          }),
        });
      }

      if (url.endsWith(`/sync/runs/${RUN_ID}/confirm`) && method === "POST") {
        expect(req.headers()["idempotency-key"]).toBeTruthy();
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            sync_run: {
              id: RUN_ID,
              club_id: CLUB_ID,
              data_source_id: SOURCE_ID,
              triggered_by_account_id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
              idempotency_key: req.headers()["idempotency-key"],
              status: "COMPLETED",
              total_read: 1,
              created_count: 0,
              updated_count: 0,
              unchanged_count: 1,
              error_count: 0,
              conflict_count: 1,
              started_at: new Date().toISOString(),
            },
            conflicts: [],
            items: [],
          }),
        });
      }

      return route.fulfill({ status: 404, contentType: "application/json", body: "{}" });
    });

    await page.goto("/login");
    await expect(page.locator("html")).toHaveAttribute("lang", "vi");
    await page.getByLabel("Email quản trị").fill("admin@clubhub.edu");
    await page.getByLabel("Mật khẩu").fill("SecureAdminPass123!");
    await page.getByRole("button", { name: "Đăng nhập vào Admin Console" }).click();

    await expect(page).toHaveURL(/\/dashboard$/);
    // Zero-token-storage invariant: browser localStorage must never store JWTs or refresh tokens.
    expect(await page.evaluate(() => window.localStorage.getItem("cloudforge_admin_session_v1"))).toBeNull();
    expect(await page.evaluate(() => window.localStorage.length)).toBe(0);
    await expect(page.getByText("42")).toBeVisible();
    await expect(page.getByText("80.0%")).toBeVisible();
    await expect(page.getByText("Ban My Thuat").first()).toBeVisible();

    // Navigate to Members & test creation
    await page.getByRole("link", { name: "Thành viên" }).click();
    await expect(page).toHaveURL(/\/members$/);
    await expect(page.getByText("CF001")).toBeVisible();

    await page.getByLabel("Mã thành viên").fill("CF002");
    await page.getByLabel("Họ và tên").fill("Tran Thi B");
    await page.getByLabel("Email").fill("b@hau.edu.vn");
    await page.getByRole("button", { name: "Tạo thành viên" }).click();
    await expect(page.getByText("CF002")).toBeVisible();

    // Navigate to Member Detail /members/[memberId] and verify profile + org history + inline edit
    await page.getByRole("link", { name: "Chi tiết" }).first().click();
    await expect(page).toHaveURL(new RegExp(`/members/${MEMBER_ID}$`));
    await expect(page.getByText("Hồ sơ thành viên")).toBeVisible();
    await expect(page.getByText("Lịch sử tổ chức")).toBeVisible();
    await page.getByLabel("Quê quán").fill("Hai Phong");
    await page.getByRole("button", { name: "Lưu thay đổi" }).click();
    await expect(page.getByText("Đã cập nhật hồ sơ thành viên.")).toBeVisible();

    // Navigate to Spreadsheet Sync & resolve conflict -> confirm
    await page.getByRole("link", { name: "Đồng bộ bảng tính" }).click();
    await expect(page).toHaveURL(/\/sync$/);
    await page.getByLabel("Select Data Source").selectOption(SOURCE_ID);
    await page.locator('input[type="file"]').setInputFiles({
      name: "roster.csv",
      mimeType: "text/csv",
      buffer: Buffer.from("MSSV,Ho Ten,Email\nCF001,Nguyen Van A,a.new@hau.edu.vn\n"),
    });
    await page.getByRole("button", { name: "Tải lên & Xem trước" }).click();
    await expect(page.getByText("Xung đột phát hiện")).toBeVisible();
    await page.getByRole("button", { name: "Giữ ClubHub" }).click();
    await page.getByRole("button", { name: "Xác nhận đồng bộ" }).click();
    await expect(page.getByText("Đã xác nhận đồng bộ: trạng thái COMPLETED.")).toBeVisible();
  });

  test("DEPARTMENT_LEADER sees scoped navigation and is denied Audit Logs", async ({ page }) => {
    let loggedIn = false;
    const leaderAccount = {
      id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
      email: "leader@clubhub.edu",
      full_name: "Truong Ban My Thuat",
      status: "ACTIVE",
      created_at: new Date().toISOString(),
    };
    const leaderRoles = [{ role_code: "DEPARTMENT_LEADER", club_id: CLUB_ID, department_id: DEPT_ART_ID }];

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      if (req.url().endsWith("/api/auth/session")) {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(
            loggedIn
              ? { authenticated: true, account: leaderAccount, roles: leaderRoles, activeClubId: CLUB_ID }
              : { authenticated: false },
          ),
        });
      }
      if (req.url().endsWith("/api/auth/login")) {
        loggedIn = true;
        await page.context().addCookies([
          { name: "clubhub_sid", value: "e2e-leader-sid", url: "http://127.0.0.1:3000", httpOnly: true, sameSite: "Lax" },
          { name: "clubhub_csrf", value: "e2e-leader-csrf", url: "http://127.0.0.1:3000", httpOnly: false, sameSite: "Lax" },
        ]);
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            authenticated: true,
            account: leaderAccount,
            roles: leaderRoles,
            activeClubId: CLUB_ID,
          }),
        });
      }
      if (req.url().includes("/dashboard/overview")) {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            club_id: CLUB_ID,
            scoped_department_id: DEPT_ART_ID,
            generated_at: new Date().toISOString(),
            members: {
              total: 15,
              active: 15,
              inactive: 0,
              alumni: 0,
              on_leave: 0,
              suspended: 0,
              rejoined: 0,
              missing_from_source: 0,
            },
            department_breakdown: [],
            university_cohorts: [],
            club_cohorts: [],
            organization: { active_departments: 3, positions_count: 5 },
            events: { total: 2, draft: 0, published: 2, completed: 0, cancelled: 0, registered_participations: 20 },
            attendance: { total_sessions: 2, present_count: 18, absent_count: 2, excused_count: 0, attendance_rate: 0.9 },
          }),
        });
      }
      return route.fulfill({ status: 200, contentType: "application/json", body: "{}" });
    });

    await page.goto("/login");
    await page.getByLabel("Email quản trị").fill("leader@clubhub.edu");
    await page.getByLabel("Mật khẩu").fill("LeaderPass123!");
    await page.getByRole("button", { name: "Đăng nhập vào Admin Console" }).click();

    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByText(`Department Scoped: ${DEPT_ART_ID}`)).toBeVisible();
    await expect(page.getByRole("link", { name: "Nhật ký kiểm toán" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Đồng bộ bảng tính" })).toHaveCount(0);

    await page.goto("/audit-logs");
    await expect(page.getByText("Từ chối truy cập")).toBeVisible();
  });

  test("User can toggle Vietnamese (default) / English language and Dark / Light color theme", async ({
    page,
  }) => {
    await page.route("**/api/auth/session", async (route) => {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ authenticated: false }),
      });
    });
    await page.goto("/login");

    // Default html has dark class and vi locale
    await expect(page.locator("html")).toHaveClass(/\bdark\b/);
    await expect(page.locator("html")).toHaveAttribute("lang", "vi");
    await expect(page.getByRole("button", { name: "Đăng nhập vào Admin Console" })).toBeVisible();

    // Toggle to English & Light mode
    await page.getByRole("button", { name: "Toggle language" }).click();
    await expect(page.getByRole("button", { name: "Sign in to Admin Console" })).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");

    await page.getByRole("button", { name: "Toggle color theme" }).click();
    await expect(page.locator("html")).not.toHaveClass(/\bdark\b/);

    // Toggle back to Vietnamese & Dark mode
    await page.getByRole("button", { name: "Toggle language" }).click();
    await page.getByRole("button", { name: "Toggle color theme" }).click();
    await expect(page.locator("html")).toHaveClass(/\bdark\b/);
    await expect(page.locator("html")).toHaveAttribute("lang", "vi");
    await expect(page.getByRole("button", { name: "Đăng nhập vào Admin Console" })).toBeVisible();
  });
});
