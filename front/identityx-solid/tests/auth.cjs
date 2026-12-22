// Run against the local Vite server. The browser BFF responses are synthetic.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium } = require("playwright");

test("IdentityX home, auth and dashboard with the UI library", async (t) => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH,
  });
  t.after(() => browser.close());
  const origin = "http://localhost:3000";
  const page = await browser.newPage({
    baseURL: origin,
    colorScheme: "light",
    viewport: { width: 320, height: 720 },
  });
  const errors = [];
  page.on("console", (msg) => {
    if (
      msg.text().includes("EFFECT_RELAY_TEAR") &&
      msg.text().includes("ProjectLayout")
    )
      errors.push("ProjectLayout effect relay");
  });
  const created = {};
  const authRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const proxiedPaths = new Set();
  let session = null;
  const pendingRoutes = new Map();
  let uploadedPhoto;
  const photoPath =
    "/storage/avatars/12345678-1234-1234-1234-123456789abc.webp";
  const organizations = [];
  const projects = [
    {
      id: "other",
      name: "Second app",
      brand_slug: "second-app",
      domain: "studio.example.org",
      created_at: "2026-09-01",
    },
  ];
  projects.push(
    ...Array.from({ length: 9 }, (_, i) => ({
      id: "sample" + i,
      name: "Workspace " + i,
      brand_slug: "workspace-" + i,
      created_at: "2026-08-01",
    })),
  );
  const secondProject = Promise.withResolvers();
  let profile = {
    actor_id: "demo",
    handle: "demo",
    profile: { locale: "pt-BR" },
  };
  let failOnce = true;
  let needsPassword = false;
  let setupOpen = false;
  await page.route("**/*", async (browserRoute) => {
    const request = browserRoute.request();
    const { origin: host, pathname: browserPath } = new URL(request.url());
    if (host !== origin) return browserRoute.abort();
    if (browserPath === "/storage/image/preprocess") {
      assert.ok(session);
      assert.equal(request.headers().authorization, undefined);
      const body = await new Response(request.postDataBuffer(), {
        headers: { "Content-Type": request.headers()["content-type"] },
      }).formData();
      assert.equal(body.get("field"), "pfpUrl");
      const file = body.get("file");
      assert.equal(file.type, "image/webp");
      return browserRoute.fulfill({
        json: {
          approved: true,
          key: photoPath,
          uploadUrl: origin + "/signed-avatar-test",
          headers: { "Content-Type": "image/webp" },
        },
      });
    }
    if (browserPath === "/signed-avatar-test") {
      assert.equal(request.method(), "PUT");
      assert.equal(request.headers()["content-type"], "image/webp");
      uploadedPhoto = request.postDataBuffer();
      return browserRoute.fulfill({ status: 200 });
    }
    if (browserPath === photoPath)
      return browserRoute.fulfill({ contentType: "image/webp", body: uploadedPhoto });
    if (browserPath !== "/auth/bff") return browserRoute.continue();

    const { op, input } = request.postDataJSON();
    if (op === "restore") {
      return browserRoute.fulfill({
        json: { isAuthenticated: Boolean(session), profile: session },
      });
    }
    if (op === "logout") {
      session = null;
      return browserRoute.fulfill({ json: { success: true, code: 204 } });
    }

    const directOperation = {
      isSetupDone: "/auth/setup",
      setup: "/auth/setup",
      login: "/auth/login",
      setPassword: "/auth/set-password",
      completeProviderLogin: `/auth/${input?.provider}/callback`,
    }[op];
    const upstreamURL = new URL(op === "request" ? input.path : directOperation, origin);
    const pathname = upstreamURL.pathname;
    const method = op === "request" ? input.method ?? "GET" : op === "isSetupDone" ? "GET" : "POST";
    proxiedPaths.add(pathname);

    // Model the Worker envelope while keeping the upstream fixtures below.
    const route = {
      request: () => ({
        url: () => upstreamURL.href,
        method: () => method,
        postDataJSON: () => op === "request" ? input.body : input,
      }),
      fulfill: ({ status = 200, json } = {}) => browserRoute.fulfill({
        json: status < 400
          ? { success: true, code: status, data: json }
          : { success: false, code: status, message: json?.title },
      }),
    };
    const override = pendingRoutes.get(pathname);
    if (override) {
      pendingRoutes.delete(pathname);
      const response = await override();
      if (response) return route.fulfill(response);
    }
    if (pathname === "/actors/demo/profile") {
      if (route.request().method() === "PUT")
        profile = { ...profile, ...route.request().postDataJSON() };
      return route.fulfill({ json: profile });
    }
    if (
      pathname === "/projects" &&
      new URL(route.request().url()).searchParams.get("organization_id") ===
        "org"
    )
      return route.fulfill({
        json: {
          items: [
            {
              id: "team",
              name: "Team project",
              brand_slug: "team",
              created_at: "2026-09-01",
            },
          ],
        },
      });
    if (pathname === "/projects/team/actors")
      return route.fulfill({ json: { items: [] } });
    if (pathname === "/projects/team/members")
      return route.fulfill({ json: { items: [] } });
    if (
      pathname.startsWith("/projects/prj/") &&
      route.request().method() === "POST"
    ) {
      const kind = pathname.split("/").pop();
      created[kind] = route.request().postDataJSON();
      return route.fulfill({
        status: 201,
        json:
          kind === "api_keys"
            ? { raw_key: "one-time-test-value" }
            : { id: "created" },
      });
    }
    if (pathname === "/projects/other/actors") {
      await secondProject.promise;
      return route.fulfill({ json: { items: [] } });
    }
    if (pathname === "/projects/other/profile-schema")
      return route.fulfill({ status: 404, json: { title: "Not Found" } });
    if (pathname === "/projects/other/api_keys")
      return route.fulfill({ status: 403, json: { title: "Forbidden" } });
    if (pathname === "/projects/prj/actors")
      return route.fulfill({
        json: {
          items: [
            {
              id: "b1",
              metadata: { name: "Leo Martins" },
              type: "human",
              auth_method: "github_auth",
              created_at: "2026-09-01",
            },
            {
              id: "s2",
              metadata: { name: "billing-worker" },
              type: "service",
              auth_method: "api_key",
              created_at: "2026-08-31",
            },
            {
              id: "a3",
              metadata: { name: "Ana Kim" },
              type: "human",
              auth_method: "google_auth",
              created_at: "2026-08-03",
            },
            {
              id: "s4",
              metadata: { name: "deploy-bot" },
              type: "service",
              auth_method: "api_key",
              created_at: "2026-07-04",
            },
          ],
        },
      });
    if (pathname === "/me/organizations")
      return route.fulfill({ json: { items: organizations } });
    if (pathname === "/organizations/org")
      return route.fulfill({ json: organizations[0] });
    if (pathname === "/me/notifications")
      return route.fulfill({ json: { items: [], unread_count: 0 } });
    if (
      pathname === "/profiles:batch" ||
      (pathname.endsWith("/invitations") && route.request().method() === "GET")
    )
      return route.fulfill({ json: { items: [] } });
    if (pathname.endsWith(":available"))
      return route.fulfill({ json: { available: true } });
    if (pathname === "/organizations" || pathname === "/projects") {
      const items = pathname === "/organizations" ? organizations : projects;
      if (!session)
        return route.fulfill({ status: 401 });
      if (pathname === "/projects" && failOnce) {
        failOnce = false;
        return route.fulfill({ status: 500, json: { title: "Unavailable" } });
      }
      if (route.request().method() === "POST") {
        const item = {
          owner_id: "demo",
          role: "owner",
          visibility: "private",
          id: items === projects ? "prj" : "org",
          created_at: "2026-09-02",
          ...route.request().postDataJSON(),
        };
        items.push(item);
        return route.fulfill({ status: 201, json: item });
      }
      return route.fulfill({ json: { items } });
    }
    if (pathname === "/organizations/org/members")
      return route.fulfill({
        json: {
          items: [
            {
              actor_id: "demo",
              role: "admin",
              email: "org-member@example.org",
              handle: "org-member",
            },
          ],
        },
      });
    if (pathname === "/projects/prj/api_keys")
      return route.fulfill({
        json: {
          items: [
            { name: "Integration key", display_prefix: "demo" },
            ...Array.from({ length: 10 }, (_, i) => ({
              name: "Test key " + i,
              display_prefix: "prefix" + i,
            })),
          ],
        },
      });
    if (pathname === "/projects/prj/oauth-providers")
      return route.fulfill({
        json: {
          items: [
            {
              provider: "github",
              callback_url: "https://example.org/callback",
              enabled: true,
            },
          ],
        },
      });
    if (pathname === "/projects/prj/profile-schema")
      return route.fulfill({
        json: { version: 3, active: true, schema: { type: "object" } },
      });
    if (pathname === "/projects/prj/email-templates")
      return route.fulfill({
        json: {
          items: [
            {
              kind: "verify",
              subject: "Verify email",
              source: "default",
              body: "Hello",
            },
          ],
        },
      });
    if (pathname === "/projects/prj/members")
      return route.fulfill({
        json: {
          items: [
            {
              actor_id: "demo",
              role: "owner",
              email: "demo-member@example.org",
              handle: "demo-member",
            },
          ],
        },
      });
    if (pathname === "/auth/setup" && route.request().method() === "GET")
      return route.fulfill(
        setupOpen
          ? { status: 204 }
          : { status: 409, json: { title: "Setup complete" } },
      );
    if (pathname.startsWith("/auth/")) authRequests.push(pathname);
    if (pathname === "/auth/oauth-providers")
      return route.fulfill({
        json: { items: [{ provider: "google" }, { provider: "github" }] },
      });
    if (pathname === "/invitations:preview")
      return route.fulfill({
        json: {
          target_name: "Example Studio",
          target_kind: "organization",
          role: "member",
          expires_at: "2030-01-01",
        },
      });
    if (pathname === "/auth/set-password") needsPassword = false;
    if (
      pathname === "/auth/setup" ||
      pathname === "/auth/login" ||
      pathname === "/auth/set-password"
    ) {
      session = {
        id: "demo",
        email: "demo@example.org",
        project_id: null,
        has_password: !needsPassword,
      };
      return browserRoute.fulfill({
        json: { success: true, code: 200, profile: session, has_password: !needsPassword },
      });
    }
    return route.fulfill({
      status: pathname.endsWith("/callback") ? 400 : 204,
    });
  });
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  const clickCreateRow = async (name) => {
    const button = page
      .locator("main table tbody tr:first-child td[colspan]")
      .getByRole("button", { name, exact: true });
    assert.equal(
      await button.evaluate(
        (el) => el.offsetWidth >= el.closest("table").offsetWidth - 2,
      ),
      true,
    );
    const heights = await button.evaluate((el) => {
      const row = el.closest("tr");
      return [row.offsetHeight, row.nextElementSibling?.offsetHeight];
    });
    if (
      heights[1] &&
      (await button.evaluate(
        (el) => getComputedStyle(el.closest("tr")).display === "table-row",
      ))
    )
      assert.equal(heights[0], heights[1]);
    else assert.ok(heights[0] >= 44);
    await button.click();
  };
  const visible = (text) => page.getByText(text).first().waitFor();
  const email = page.locator("input[name=email]");
  await page.goto("/");
  await click("Preview");
  assert.equal(await page.locator("main").count(), 1);
  await click("Continue with GitHub");
  await visible("GitHub sign-in preview complete");
  await click("Try again");
  await email.fill("preview@example.org");
  await click("Continue");
  const fieldStyle = (field) =>
    field.evaluate((element) => {
      const style = getComputedStyle(element);
      return [
        style.height,
        style.borderRadius,
        style.borderColor,
        style.backgroundColor,
      ];
    });
  const summary = page
    .locator("form article")
    .filter({ hasText: "preview@example.org" });
  assert.deepEqual(
    await fieldStyle(summary),
    await fieldStyle(page.locator("input[name=password]")),
  );
  await click("Change");
  await email.waitFor();
  assert.equal(await email.inputValue(), "preview@example.org");
  await click("Continue");
  await page.locator("input[name=password]").fill("sample-only");
  await click("Sign in");
  await visible("Sign-in preview complete");
  await click("Try again");
  await click("Sign up");
  await visible("Create your account");
  await email.fill("preview@example.org");
  await click("Continue");
  await page.locator("input[name=password]").fill("sample-only");
  await page.locator("input[name=confirmPassword]").fill("sample-only");
  await click("Create account");
  await visible("Sign-up preview complete");
  await click("Try again");
  await email.fill("preview@example.org");
  await click("Continue");
  await click("Forgot password?");
  await visible("Forgot your password?");
  await email.fill("preview@example.org");
  await click("Send reset link");
  await visible("Password reset preview complete");
  assert.deepEqual(authRequests, []);
  await click("Toggle color theme");
  await page.goto("/auth");
  await visible("Continue with Google");
  assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  assert.equal(await page.locator("main").count(), 1);
  const form = page.locator("form");
  const fullForm = await form.innerText();
  assert.match(fullForm, /Email.*Password.*Sign in.*Google.*GitHub/s);
  // Old preview links must render the same login page.
  await page.goto("/auth?compact&card");
  await visible("Continue with Google");
  assert.equal(await form.innerText(), fullForm);
  await click("Sign in");
  await page.getByRole("alert").first().waitFor();
  await click("Show password");
  await page.locator("input[name=password][type=text]").waitFor();
  await click("Sign up");
  await visible("Create your account");
  await email.fill("demo@example.org");
  await click("Create account");
  await visible("Use at least 8 characters");

  await page.goto("/auth");
  await click("Forgot password?");
  await visible("Forgot your password?");
  await email.fill("demo@example.org");
  await click("Send reset link");
  await visible("Check your email for a reset link.");
  for (const [path, title] of Object.entries({
    "verify?token=demo": "Email verified",
    "verify-email": "Invalid or incomplete link",
    "reset-password?token=demo": "Reset password",
    "resend-verification": "Resend verification email",
    "github/callback?code=demo&state=demo": "Welcome back",
  })) {
    await page.goto("/auth/" + path);
    await visible(title);
    assert.equal(await page.locator("main").count(), 1);
  }
  await page.goto("/auth/setup");
  await page.waitForURL((url) => url.pathname === "/auth");
  setupOpen = true;
  await page.goto("/auth?redirect=%2Faccount");
  await visible("Initial setup");
  setupOpen = false;
  assert.equal(new URL(page.url()).searchParams.get("redirect"), "/account");
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  await page.locator("input[name=repeat]").fill("example-only");
  await click("Create admin account");
  await page.waitForURL(origin + "/account");
  await visible("Active sessions");
  await page.goto("/admin");
  await click("Account menu");
  await click("Sign out");
  await page.waitForURL(origin + "/");
  await page.goto("/auth?redirect=%2F%23faq");
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  await click("Sign in");
  await page.waitForURL(origin + "/#faq");
  await page.goto("/admin");
  await visible("No organizations yet");
  assert.equal(await page.getByRole("searchbox").count(), 0);
  let header = await page.locator("header").first().elementHandle();
  await click("Account menu");
  await click("Edit profile");
  await page.locator("input[name=display_name]").fill("Demo User");
  const upload = page.locator("input[type=file]");
  await upload.setInputFiles({
    name: "test.png",
    mimeType: "image/png",
    buffer: Buffer.from("invalid"),
  });
  await visible("Could not read this image");
  const png = await page.evaluate(() =>
    document.createElement("canvas").toDataURL(),
  );
  await upload.setInputFiles({
    name: "test.png",
    mimeType: "image/png",
    buffer: Buffer.from(png.split(",")[1], "base64"),
  });
  await visible("Change photo");
  assert.equal(uploadedPhoto, undefined);
  await click("Save changes");
  const avatar = page.locator('header [aria-label="Account menu"] img');
  await avatar.waitFor();
  assert.equal(profile.pfp_url, photoPath);
  await avatar.evaluate((image) => image.decode());
  assert.equal(profile.handle, "demo");
  assert.deepEqual(profile.profile, {
    locale: "pt-BR",
    display_name: "Demo User",
  });
  async function create(kind, name, slug) {
    await click("New " + kind);
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Name", { exact: false }).first().waitFor();
    await click("Create " + kind);
    await visible("Enter at least 3 characters.");
    await page.locator("input[name=name]").fill(name);
    assert.equal(
      await page.locator("input[name=slug]").inputValue(),
      name.toLowerCase().replaceAll(" ", "-"),
    );
    await page.locator("input[name=slug]").fill(slug);
    await click("Create " + kind);
    if (kind === "project")
      await page.getByRole("searchbox", { name: "Search projects" }).fill(name);
    await page.getByRole("link", { name: new RegExp(name) }).click();
  }
  await create("organization", "Test Studio", "studio");
  const projectsTab = page.getByRole("tab", { name: /^Projects/ });
  const membersTab = page.getByRole("tab", { name: /^Members/ });
  await projectsTab.waitFor();
  assert.equal(await projectsTab.getAttribute("aria-selected"), "true");
  await page.getByRole("link", { name: "Team project" }).click();
  async function emptyTableGap(name) {
    const table = page.getByRole("table", { name, exact: true });
    await table.waitFor();
    assert.equal(await table.locator("tbody tr").count(), 1);
    assert.equal(await table.getByRole("status").count(), 0);
    return table.evaluate((el) =>
      Math.round(
        el.getBoundingClientRect().top -
          el.closest("section").querySelector("h1").getBoundingClientRect()
            .bottom,
      ),
    );
  }
  const actorGap = await emptyTableGap("Actors");
  await clickCreateRow("New actor");
  await click("Cancel");
  await click("Open navigation");
  await page.getByRole("link", { name: "Members", exact: true }).click();
  assert.equal(await emptyTableGap("Members"), actorGap);
  assert.equal(new URL(page.url()).searchParams.get("org"), "org");
  assert.equal(await header.evaluate((el) => el.isConnected), true);
  const membersUrl = page.url();
  await click("Account menu");
  await page.getByRole("link", { name: "Security & privacy" }).click();
  await visible("Active sessions");
  await page.getByRole("link", { name: "Workspace", exact: true }).click();
  await projectsTab.waitFor();
  assert.equal(new URL(page.url()).pathname, "/admin/org");
  await page.goto(membersUrl);
  header = await page.locator("header").first().elementHandle();
  assert.equal(await emptyTableGap("Members"), actorGap);
  await click("Open navigation");
  await page.getByRole("link", { name: "Organization projects" }).click();
  await membersTab.click();
  await visible("@org-member");
  const memberSearch = page.getByRole("searchbox", {
    name: "Search organization members",
  });
  await page.getByLabel("Filter by role").click();
  await page.getByRole("option", { name: "Owner" }).click();
  await visible("No members match your filters.");
  await memberSearch.fill("missing");
  await click("Clear filters");
  await visible("@org-member");
  assert.equal(await memberSearch.inputValue(), "");
  await memberSearch.fill("missing");
  await visible("No members match your filters.");
  await page.getByRole("button", { name: /^Invite by email/ }).click();
  await page.getByRole("dialog").waitFor();
  const memberRole = page.getByLabel("Member role");
  await memberRole.click();
  await page.getByRole("option", { name: /^Admin/ }).click();
  assert.match(await memberRole.innerText(), /Admin/);
  await page.keyboard.press("Escape");
  await projectsTab.click();
  await click("Toggle color theme");
  assert.equal(await page.locator("html").getAttribute("data-theme"), "light");
  await click("Account menu");
  await page
    .locator('nav[aria-label="Switch profile"] a[href="/admin/projects"]')
    .click();
  await page
    .getByRole("searchbox", { name: "Search projects", exact: true })
    .waitFor();
  await create("project", "Test App", "testapp");
  await visible("Leo Martins");
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  await clickCreateRow("New actor");
  await page
    .getByRole("dialog")
    .locator("input[name=email]")
    .fill("service@example.org");
  await click("Create actor");
  await page.getByRole("dialog").waitFor({ state: "hidden" });
  assert.deepEqual(created.actors, {
    email: "service@example.org",
    type: "service",
    auth_method: "api_key",
  });
  await click("Filter by actor type");
  await page.getByRole("option", { name: "Service", exact: true }).click();
  await visible("billing-worker");
  const actorSearch = page.getByRole("searchbox", { name: "Search actors" });
  await actorSearch.fill("Leo");
  await visible("No results");
  await actorSearch.fill("");
  await visible("billing-worker");
  await page.getByText("Leo Martins").waitFor({ state: "hidden" });
  await page.setViewportSize({ width: 320, height: 635 });
  await click("Open navigation");
  const drawer = page.getByRole("dialog");
  assert.equal(
    await drawer
      .getByRole("navigation", { name: "Project navigation" })
      .locator('a[aria-current="page"]')
      .innerText(),
    "Actors",
  );
  await drawer.getByRole("link", { name: "All projects" }).waitFor();
  assert.equal(
    await drawer.evaluate((element) => {
      const sidebar = element.querySelector("aside");
      return (
        element.scrollHeight <= element.clientHeight &&
        sidebar.scrollHeight <= sidebar.clientHeight &&
        sidebar.scrollWidth <= sidebar.clientWidth
      );
    }),
    true,
  );
  await page.getByRole("link", { name: "Members", exact: true }).click();
  await visible("@demo-member");
  assert.equal(
    await page
      .locator(".ix-members")
      .evaluate((el) => el.scrollWidth <= el.clientWidth),
    true,
  );
  await clickCreateRow("Invite by email");
  await page
    .getByRole("dialog")
    .locator("input[name=email]")
    .fill("member@example.org");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Invite by email" })
    .click();
  await page.getByRole("dialog").waitFor({ state: "hidden" });
  assert.deepEqual(created.invitations, {
    email: "member@example.org",
    role: "member",
  });
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  await click("Open navigation");
  assert.equal(
    await drawer
      .getByRole("navigation", { name: "Project navigation" })
      .locator('a[aria-current="page"]')
      .innerText(),
    "Members",
  );
  // The project layout already loaded the directory. Show cached results immediately.
  const directory = Promise.withResolvers();
  pendingRoutes.set("/projects", async () => { await directory.promise; });
  await page.getByRole("link", { name: "All projects", exact: true }).click();
  const search = page.getByRole("searchbox", { name: "Search projects" });
  await search.waitFor();
  directory.resolve();
  const radius = (locator) =>
    locator.evaluate((el) => getComputedStyle(el).borderRadius);
  assert.equal(await radius(search), "8px");
  assert.equal(await radius(page.getByRole("button", { name: "Sort" })), "8px");
  assert.equal(await radius(page.locator("main article").first()), "8px");
  assert.equal(
    await radius(
      page.getByRole("button", { name: "New project", exact: true }),
    ),
    "8px",
  );
  await click("Next page");
  await visible("Workspace 3");
  assert.equal(await page.getByRole("link", { name: /Test App/ }).count(), 0);
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  await search.fill("missing");
  await visible("No projects match your filters.");
  await visible("No results");
  const newProject = page.getByRole("button", {
    name: "New project",
    exact: true,
  });
  assert.equal(await newProject.count(), 1);
  await click("Clear search");
  await visible("Test App");
  assert.equal(
    await newProject.evaluate(
      (button) => button.parentElement.firstElementChild === button,
    ),
    true,
  );
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  await search.fill("studio.example.org");
  await page
    .getByRole("link", { name: "Test App" })
    .waitFor({ state: "detached" });
  await visible("Second app");
  await search.fill("");
  await click("Sort");
  const sortOptions = page.getByRole("dialog", { name: "Sort options" });
  await sortOptions.getByRole("button", { name: "Created" }).click();
  await sortOptions
    .getByRole("button", { name: "Newest first", exact: true })
    .click();
  await page.keyboard.press("Escape");
  const cards = page.locator("main article");
  await cards.first().getByRole("link", { name: "Test App" }).waitFor();
  await page.evaluate(() =>
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text) => {
          window.copiedId = text;
        },
      },
    }),
  );
  await cards.first().getByRole("button", { name: "Copy project ID" }).click();
  await cards.first().getByRole("button", { name: "Copied" }).waitFor();
  assert.equal(await page.evaluate(() => window.copiedId), "prj");
  assert.equal(new URL(page.url()).pathname, "/admin/projects");
  await newProject.click();
  await page
    .getByRole("dialog")
    .getByText("Create a standalone project for your app.")
    .waitFor();
  await click("Cancel");
  await search.fill("testapp");
  await visible("Test App");
  await page.setViewportSize({ width: 1225, height: 680 });
  await click("Account menu");
  await page.getByRole("link", { name: "Test Studio" }).click();
  await projectsTab.waitFor();
  await click("Account menu");
  await page.getByRole("link", { name: "Manage organizations" }).click();
  await visible("Test Studio");
  await page.getByRole("link", { name: "Projects", exact: true }).click();
  await page.getByRole("link", { name: /Test App/ }).click();
  await visible("Leo Martins");
  assert.equal(await page.locator('a[href="/#faq"]').count(), 0);
  await click("Switch project, Test App");
  await page.getByRole("dialog", { name: "Switch project" }).waitFor();
  await page.keyboard.press("Escape");

  // The old table stays in place until the new request resolves.
  await page.evaluate(() => {
    window.blankFrames = 0;
    function sample() {
      if (!document.querySelector("main table tbody tr td:not([colspan])"))
        window.blankFrames++;
      window.frame = requestAnimationFrame(sample);
    }
    sample();
  });
  const delayed = Promise.withResolvers();
  const keysRequested = Promise.withResolvers();
  pendingRoutes.set("/projects/prj/api_keys", async () => {
    keysRequested.resolve();
    await delayed.promise;
  });
  await page.getByRole("link", { name: "API keys", exact: true }).click();
  await keysRequested.promise;
  assert.equal(await page.getByText("Leo Martins").isVisible(), true);
  delayed.resolve();
  await visible("Integration key");
  await page.setViewportSize({ width: 320, height: 720 });
  assert.equal(
    await page
      .locator(".ix-keys")
      .evaluate((el) => el.scrollWidth <= el.clientWidth),
    true,
  );
  assert.equal(
    await page
      .getByRole("button", { name: "Revoke Integration key" })
      .evaluate((el) => el.getBoundingClientRect().right <= innerWidth),
    true,
  );
  await page.setViewportSize({ width: 1225, height: 680 });
  await clickCreateRow("New API key");
  await page.getByRole("dialog").locator("input[name=name]").fill("Build");
  await page.getByRole("dialog").locator("input[name=env]").fill("sandbox");
  await click("Create API key");
  await visible("one-time-test-value");
  assert.deepEqual(created.api_keys, { name: "Build", env: "sandbox" });
  await click("Done");
  await page.getByText("one-time-test-value").waitFor({ state: "detached" });
  assert.equal(
    await page.evaluate(() => {
      cancelAnimationFrame(window.frame);
      return window.blankFrames;
    }),
    0,
  );
  await clickCreateRow("New API key");
  const keyForm = page.getByRole("dialog");
  const fieldHeights = await keyForm
    .locator('input[name], button[aria-label="Key subject"]')
    .evaluateAll((fields) => fields.map((field) => field.offsetHeight));
  assert.deepEqual(fieldHeights, [52, 52, 52, 52]);
  await keyForm.locator("input[name=name]").fill("Temporary");
  await keyForm.locator("input[name=env]").fill("sandbox");
  const expires = keyForm.locator("input[name=expires_at]");
  await expires.fill("2000-01-01T12:00");
  await click("Create API key");
  await visible("Choose a future expiration date and time.");
  const future = "2099-06-01T14:30";
  await expires.fill(future);
  await click("Create API key");
  await visible("one-time-test-value");
  assert.equal(
    created.api_keys.expires_at,
    await page.evaluate((value) => new Date(value).toISOString(), future),
  );
  await click("Done");
  await keyForm.waitFor({ state: "hidden" });
  await click("Next page");
  await visible("Test key 9");
  assert.equal(await page.getByText("Integration key").count(), 0);
  await page
    .getByRole("searchbox", { name: "Search api keys" })
    .fill("Integration");
  await visible("Integration key");
  for (const [label, text] of [
    ["OAuth", "https://example.org/callback"],
    ["Profiles", "v3 · Active"],
    ["Emails", "Verify email"],
    ["Actors", "Leo Martins"],
  ]) {
    await page.getByRole("link", { name: label, exact: true }).click();
    await visible(text);
    assert.equal(
      await page.locator("main table tbody td[colspan]").count(),
      label === "Actors" || label === "OAuth" ? 1 : 0,
    );
  }
  await click("Switch project, Test App");
  await page.getByRole("link", { name: /Second app/ }).click();
  // Once the new project is active, never display records from the previous one.
  await page
    .getByRole("button", { name: "Switch project, Second app" })
    .waitFor();
  assert.equal(await page.getByText("Leo Martins").count(), 0);
  secondProject.resolve();
  await emptyTableGap("Actors");
  await page.getByRole("link", { name: "Profiles", exact: true }).click();
  await visible("Not configured");
  await page.getByRole("link", { name: "API keys", exact: true }).click();
  await visible("Only project owners and admins can view API keys.");
  await click("Account menu");
  assert.equal(await header.evaluate((el) => el.isConnected), true);
  await visible("@demo");
  await click("Edit profile");
  await click("Remove");
  await click("Save changes");
  await avatar.waitFor({ state: "detached" });
  assert.equal(profile.pfp_url, "");
  await click("Account menu");
  await click("Sign out");
  await page.waitForURL(origin + "/");
  pendingRoutes.set("/actors/demo/profile", () => ({
    status: 404,
    json: { title: "Not Found" },
  }));
  await page.goto("/admin/projects");
  await email.waitFor();
  assert.equal(
    new URL(page.url()).searchParams.get("redirect"),
    "/admin/projects",
  );
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  const documentRoot = await page.locator("html").elementHandle();
  await click("Sign in");
  await page.waitForURL(origin + "/admin/projects");
  assert.equal(await documentRoot.evaluate((el) => el.isConnected), true);
  await visible("Test App");
  await click("Account menu");
  await click("Edit profile");
  await page.locator("input[name=display_name]").fill("First profile");
  await click("Save changes");
  await click("Account menu");
  await visible("First profile");
  assert.deepEqual(profile.profile, { display_name: "First profile" });
  await click("Sign out");
  await page.waitForURL(origin + "/");
  needsPassword = true;
  await page.goto("/invite?token=example");
  await visible("Join Example Studio");
  await page.getByRole("link", { name: "Sign in or sign up" }).click();
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  await click("Sign in");
  await visible("Set your password");
  await page.locator("input[name=password]").fill("example-new");
  await page.locator("input[name=repeat]").fill("example-new");
  await click("Set your password");
  await visible("Accept invitation");
  await page.goto("/confirm-email-change?token=example");
  await click("Confirm email change");
  await visible("Address confirmed.");
  assert.ok(authRequests.includes("/auth/change-email:confirm"));
  assert.ok(authRequests.includes("/auth/set-password"));
  assert.ok(proxiedPaths.has("/projects"));
  assert.deepEqual(errors, []);
});
