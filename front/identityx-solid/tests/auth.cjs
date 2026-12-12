// Run against the local Vite server. All API responses are synthetic.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium } = require("playwright");

test("IdentityX home and auth with the UI library", async (t) => {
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
  await page.route("**/*", (route) => {
    const { origin: host, pathname } = new URL(route.request().url());
    if (host === origin) return route.continue();
    if (pathname.startsWith("/auth/")) authRequests.push(pathname);
    if (pathname === "/auth/oauth-providers")
      return route.fulfill({
        json: { items: [{ provider: "google" }, { provider: "github" }] },
      });
    if (pathname === "/auth/login") {
      const expires = new Date(Date.now() + 60000).toISOString();
      const claims = Buffer.from(
        JSON.stringify({ sub: "demo", exp: Date.now() / 1000 + 60 }),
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
  const fieldStyle = (field) => field.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.height, style.borderRadius, style.borderColor, style.backgroundColor];
  });
  const summary = page.locator("form article").filter({ hasText: "preview@example.org" });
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
  assert.deepEqual(errors, []);
});
