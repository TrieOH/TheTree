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
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/*", (route) => {
    const { origin: host, pathname } = new URL(route.request().url());
    if (host === origin) return route.continue();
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
  await click("Toggle color theme");
  await page.goto("/auth");
  await visible("Continuar com Google");
  assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
  assert.equal(await page.evaluate(() => document.body.scrollWidth), 320);
  const form = page.locator("form");
  const fullForm = await form.innerText();
  assert.match(fullForm, /E-mail.*Senha.*Entrar.*Google.*GitHub/s);
  // Old preview links must render the same login page.
  await page.goto("/auth?compact&card");
  await visible("Continuar com Google");
  assert.equal(await form.innerText(), fullForm);
  await click("Entrar");
  await page.getByRole("alert").first().waitFor();
  await click("Mostrar senha");
  await page.locator("input[name=password][type=text]").waitFor();
  await click("Cadastre-se");
  await visible("Criar sua conta");
  await email.fill("demo@example.org");
  await click("Criar conta");
  await visible("A senha deve ter pelo menos 8 caracteres");

  await page.goto("/auth");
  await click("Esqueceu a senha?");
  await visible("Recuperar senha");
  await email.fill("demo@example.org");
  await click("Enviar link de recuperação");
  await visible("Link enviado para o seu e-mail.");
  for (const [path, title] of Object.entries({
    setup: "Configuração Inicial",
    "verify?token=demo": "Tudo certo!",
    "verify-email": "Link inválido",
    "reset-password?token=demo": "Redefinir senha",
    "resend-verification": "Reenviar verificação",
    "github/callback?code=demo&state=demo": "Bem-vindo de volta",
  })) {
    await page.goto("/auth/" + path);
    await visible(title);
  }
  await page.goto("/auth?redirect=%2F%23faq");
  await email.fill("demo@example.org");
  await page.locator("input[name=password]").fill("example-only");
  await click("Entrar");
  await page.waitForURL(origin + "/#faq");
  assert.deepEqual(errors, []);
});
