// Run against the local Vite server. All API responses are synthetic.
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
  const authRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const apiHosts = new Set();
  let uploadedPhoto;
  const photoPath = "/storage/avatars/12345678-1234-1234-1234-123456789abc.webp";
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
  let profile = {
    actor_id: "demo",
    handle: "demo",
    profile: { locale: "pt-BR" },
  };
  await page.route("**/*", async (route) => {
    const { origin: host, pathname } = new URL(route.request().url());
    if (host === origin && pathname === "/storage/image/preprocess") {
      const request = route.request();
      assert.match(request.headers().authorization, /^Bearer /);
      const body = await new Response(request.postDataBuffer(), {
        headers: { "Content-Type": request.headers()["content-type"] },
      }).formData();
      assert.equal(body.get("field"), "pfpUrl");
      const file = body.get("file");
      assert.equal(file.type, "image/webp");
      uploadedPhoto = Buffer.from(await file.arrayBuffer());
      return route.fulfill({ json: { approved: true, key: photoPath } });
    }
    if (host === origin && pathname === photoPath)
      return route.fulfill({ contentType: "image/webp", body: uploadedPhoto });
    if (host === origin) return route.continue();
    if (pathname === "/actors/demo/profile") {
      if (route.request().method() === "PUT")
        profile = { ...profile, ...route.request().postDataJSON() };
      return route.fulfill({ json: profile });
    }
    if (/^\/(auth|projects|organizations)\b/.test(pathname)) apiHosts.add(host);
    if (
      pathname === "/organizations" ||
      pathname === "/organizations/org/projects" ||
      pathname === "/projects"
    ) {
      const items = pathname === "/organizations" ? organizations : projects;
      if (!route.request().headers().authorization)
        return route.fulfill({ status: 401 });
      if (route.request().method() === "POST") {
        const item = {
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
        json: { items: [{ actor_id: "org-member", role: "admin" }] },
      });
    if (pathname.startsWith("/auth/")) authRequests.push(pathname);
    if (pathname === "/auth/oauth-providers")
      return route.fulfill({
        json: { items: [{ provider: "google" }, { provider: "github" }] },
      });
    if (pathname === "/auth/login") {
      const expires = new Date(Date.now() + 60000).toISOString();
      const claims = Buffer.from(
        JSON.stringify({
          sub: "demo",
          subject: { id: "demo", email: "demo@example.org", project_id: null },
          exp: Date.now() / 1000 + 60,
        }),
      ).toString("base64url");
      return route.fulfill({
        json: {
          access_token: `demo.${claims}.demo`,
          refresh_token: "demo",
          access_expires_at: expires,
          refresh_expires_at: expires,
        },
      });
    }
    return route.fulfill({
      status: pathname.endsWith("/callback") ? 400 : 204,
    });
  });
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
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
    setup: "Initial setup",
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
  await page.goto("/auth?redirect=%2F%23faq");
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  await click("Sign in");
  await page.waitForURL(origin + "/#faq");
  await page.goto("/admin");
  await visible("No organizations yet");
  assert.equal(await page.getByRole("searchbox").count(), 0);
  const header = await page.locator("header").first().elementHandle();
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
    if (kind === "organization")
      await page.getByRole("link", { name: new RegExp(name) }).click();
    else await visible(name);
  }
  await create("organization", "Test Studio", "studio");
  const projectsTab = page.getByRole("tab", { name: /^Projects/ });
  const membersTab = page.getByRole("tab", { name: /^Members/ });
  await projectsTab.waitFor();
  assert.equal(await projectsTab.getAttribute("aria-selected"), "true");
  await membersTab.click();
  await visible("org-member");
  const memberSearch = page.getByRole("searchbox", { name: "Search organization members" });
  await page.getByLabel("Filter by role").click();
  await page.getByRole("option", { name: "Owner" }).click();
  await visible("No members match your filters.");
  await memberSearch.fill("missing");
  await click("Clear filters");
  await visible("org-member");
  assert.equal(await memberSearch.inputValue(), "");
  await memberSearch.fill("missing");
  await visible("No members match your filters.");
  await page.getByRole("button", { name: /^Add member/ }).click();
  await page.getByRole("dialog").waitFor();
  const memberRole = page.getByLabel("Member role");
  await memberRole.click();
  await page.getByRole("option", { name: /^Admin/ }).click();
  assert.match(await memberRole.innerText(), /Admin/);
  await page.keyboard.press("Escape");
  await projectsTab.click();
  const search = page.getByRole("searchbox", { name: "Search organization projects" });
  await search.fill("missing");
  await visible("No projects match your filters.");
  await click("Clear search");
  await visible("Second app");
  await click("Toggle color theme");
  assert.equal(await page.locator("html").getAttribute("data-theme"), "light");
  await create("project", "Test App", "testapp");
  await click("Account menu");
  assert.equal(await header.evaluate((el) => el.isConnected), true);
  await visible("Demo User");
  await click("Edit profile");
  await click("Remove");
  await click("Save changes");
  await avatar.waitFor({ state: "detached" });
  assert.equal(profile.pfp_url, "");
  await click("Account menu");
  await click("Sign out");
  await page.waitForURL(origin + "/");
  await page.route(
    "**/actors/demo/profile",
    (route) => route.fulfill({ status: 404, json: { title: "Not Found" } }),
    { times: 1 },
  );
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
  assert.equal(apiHosts.size, 1);
  assert.deepEqual(errors, []);
});
