#!/usr/bin/env node
const fs = require("node:fs");
const path = require("node:path");
const { spawn } = require("node:child_process");
const Module = require("node:module");

const appDir = path.resolve(__dirname, "..");
const screenshotDir = path.join(__dirname, "screenshots");
const reportPath = path.join(__dirname, "browser-review-report.json");
const nodeModules = "/Applications/ChatGPT.app/Contents/Resources/cua_node/lib/node_modules";
process.env.NODE_PATH = [process.env.NODE_PATH, nodeModules].filter(Boolean).join(path.delimiter);
Module._initPaths();
const { chromium } = require("playwright");
const { installFixtures } = require("./fixture-api.cjs");

function supabaseAuthStorageKey() {
  const envPath = path.join(appDir, ".env.local");
  const envText = fs.existsSync(envPath) ? fs.readFileSync(envPath, "utf8") : "";
  const configuredURL = process.env.VITE_SUPABASE_URL
    || envText.match(/^VITE_SUPABASE_URL\s*=\s*(.+)\s*$/m)?.[1]?.replace(/^['"]|['"]$/g, "")
    || "http://127.0.0.1:54321";
  const projectRef = new URL(configuredURL).hostname.split(".")[0];
  return `sb-${projectRef}-auth-token`;
}

const baseURL = "http://127.0.0.1:4178";
const routes = [
  ["login", "/app/login", false], ["signup", "/app/signup", false],
  ["today", "/app", true], ["inbox-list", "/app/inbox", true],
  ["inbox-thread", "/app/inbox/review-conversation", true], ["people", "/app/people", true],
  ["leads", "/app/people/leads", true], ["agents-list", "/app/assistant/agents", true],
  ["agent-studio", "/app/assistant/agents/review-agent", true],
  ["assistant-reply-behavior", "/app/assistant/policies", true],
  ["reply-behavior-studio", "/app/assistant/policies/review-policy", true],
  ["knowledge", "/app/assistant/knowledge", true], ["escalations", "/app/assistant/escalations", true],
  ["message-rules", "/app/assistant/rules", true], ["channels", "/app/channels", true],
  ["autoreply-setup", "/app/setup/email", true],
  ["test-lab", "/app/assistant/test", true], ["test-lab-sent", "/app/assistant/test", true],
  ["test-lab-held", "/app/assistant/test", true], ["test-lab-handoff", "/app/assistant/test", true],
  ["widget-appearance", "/app/channels/review-website/widget", true],
  ["install", "/app/channels/review-website/install", true], ["insights", "/app/insights", true],
  ["settings-team", "/app/settings/team", true], ["replies", "/app/assistant/replies", true],
  ["home", "/", false], ["product", "/product", false], ["product-inbox", "/product/inbox", false],
  ["product-ai-agent", "/product/ai-agent", false], ["product-widget", "/product/widget", false],
  ["pricing", "/pricing", false], ["docs", "/docs", false],
];
const requestedRoutes = process.env.BROWSER_REVIEW_ROUTES?.split(",").filter(Boolean);
const reviewRoutes = requestedRoutes ? routes.filter((route) => requestedRoutes.includes(route[0])) : routes;
const viewports = [{ name: "mobile", width: 390, height: 844 }, { name: "tablet", width: 768, height: 1024 }, { name: "desktop", width: 1280, height: 900 }];
const themes = ["light", "dark"];
const visualSamples = new Set(["inbox-list", "inbox-thread", "agent-studio", "install", "today", "autoreply-setup", "test-lab", "test-lab-sent", "test-lab-held", "test-lab-handoff"]);
// Steps a route needs after it loads, so result states can be reviewed like any page.
const runLabWith = (message) => async (page) => {
  if (message) await page.getByLabel("Customer message").fill(message);
  await page.getByRole("button", { name: "Run test" }).click();
  await page.getByRole("heading", { level: 2 }).first().waitFor({ state: "visible", timeout: 8000 });
  await page.evaluate(() => { for (const node of document.querySelectorAll("main")) node.scrollTop = 0; });
};
const afterLoad = {
  "test-lab-sent": runLabWith(""),
  "test-lab-held": runLabWith("How fast do you reply to quote requests?"),
  "test-lab-handoff": runLabWith("This is the third time you ignored me. I am contacting my lawyer."),
};
const report = { started_at: new Date().toISOString(), base_url: baseURL, cases: [], network_errors: [], expected_fixture_404s: [], unexpected_fixture_requests: [] };
let preview;

function jwt() {
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url");
  const now = Math.floor(Date.now() / 1000);
  return `${encode({ alg: "HS256", typ: "JWT" })}.${encode({ sub: "review-user", aud: "authenticated", role: "authenticated", exp: now + 3600, iat: now })}.browser-review-signature`;
}

async function startPreview() {
  preview = spawn(process.execPath, [path.join(appDir, "node_modules/vite/bin/vite.js"), "preview", "--host", "127.0.0.1", "--port", "4178", "--strictPort"], { cwd: appDir, stdio: "ignore" });
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline) {
    if (preview.exitCode !== null) throw new Error(`Vite preview exited with ${preview.exitCode}`);
    try { if ((await fetch(baseURL)).ok) return; } catch { /* Wait for the local preview listener. */ }
    await new Promise((resolve) => setTimeout(resolve, 150));
  }
  throw new Error("Vite preview did not start on 127.0.0.1:4178");
}

async function checkPage(page, route, viewport, theme, fixtureState) {
  const errors = [];
  const consoleErrors = [];
  page.on("pageerror", (error) => consoleErrors.push(error.message));
  page.on("console", async (message) => {
    if (message.type() !== "error") return;
    const details = await Promise.all(message.args().map((argument) => argument.evaluate((value) => value instanceof Error ? { message: value.message, stack: value.stack } : value).catch(() => undefined)));
    consoleErrors.push(`${message.text()}${details.length ? ` [${JSON.stringify(details)}]` : ""}`);
  });
  page.on("requestfailed", (request) => {
    const url = request.url();
    // A request the page itself cancels (for example a heartbeat in flight when the page closes) is not a network failure.
    if (request.failure()?.errorText === "net::ERR_ABORTED") return;
    if (url.startsWith(baseURL) || url.includes("127.0.0.1:54321")) report.network_errors.push({ route: route[0], url, error: request.failure()?.errorText ?? "request failed" });
  });
  await page.setViewportSize({ width: viewport.width, height: viewport.height });
  await page.addInitScript(({ themeName, token, accountSession, authStorageKey }) => {
    localStorage.setItem("inquiry-theme", themeName);
    if (!location.pathname.startsWith("/app/login") && !location.pathname.startsWith("/app/signup")) {
      localStorage.setItem(authStorageKey, JSON.stringify({ access_token: token, refresh_token: "review-refresh-token", token_type: "bearer", expires_at: Math.floor(Date.now() / 1000) + 3600, expires_in: 3600, user: accountSession.user }));
    }
  }, { themeName: theme, token: jwt(), authStorageKey: supabaseAuthStorageKey(), accountSession: { user: { id: "review-user", email: "alex@example.test", user_metadata: { name: "Alex Morgan" } } } });
  const response = await page.goto(`${baseURL}${route[1]}`, { waitUntil: "networkidle" });
  await page.locator("h1").first().waitFor({ state: "visible", timeout: 8000 }).catch(() => {});
  if (afterLoad[route[0]]) await afterLoad[route[0]](page);
  await page.waitForTimeout(250);
  await page.evaluate((themeName) => { document.documentElement.dataset.theme = themeName; }, theme);

  const layout = await page.evaluate(() => ({
    h1: document.querySelectorAll("h1").length,
    viewportWidth: document.documentElement.clientWidth,
    documentWidth: Math.max(document.documentElement.scrollWidth, document.body.scrollWidth),
    title: document.querySelector("h1")?.innerText ?? "",
    theme: document.documentElement.dataset.theme,
  }));
  const expectedPath = route[1] === "/app" ? "/app" : route[1];
  if (new URL(page.url()).pathname !== expectedPath) errors.push(`route redirected to ${new URL(page.url()).pathname}`);
  if (response && response.status() >= 400) errors.push(`page returned HTTP ${response.status()}`);
  if (layout.h1 !== 1) errors.push(`expected exactly one h1, found ${layout.h1}`);
  if (layout.documentWidth > layout.viewportWidth + 1) errors.push(`page-level horizontal overflow (${layout.documentWidth}px > ${layout.viewportWidth}px)`);
  if (layout.theme !== theme) errors.push(`expected ${theme} theme, found ${layout.theme ?? "unset"}`);

  const navResult = await page.evaluate(async (origin) => {
    const navs = [...document.querySelectorAll("nav")];
    const links = navs.flatMap((nav) => [...nav.querySelectorAll("a")]);
    const buttons = navs.flatMap((nav) => [...nav.querySelectorAll("button")]);
    const invalid = [];
    for (const link of links) {
      const href = link.getAttribute("href");
      if (!href) { invalid.push(`unnamed destination: ${link.innerText}`); continue; }
      const target = new URL(href, location.href);
      if (target.origin !== origin) continue;
      const result = await fetch(target.pathname, { method: "GET", redirect: "manual" });
      if (result.status >= 400) invalid.push(`${href} returned ${result.status}`);
    }
    for (const button of buttons) {
      const name = button.getAttribute("aria-label") || button.innerText.trim();
      if (!name) invalid.push("navigation button has no accessible name");
      if (button.disabled) continue;
      if (!button.matches("button")) invalid.push(`${name} is not a button`);
    }
    const publicCtas = [...document.querySelectorAll("body a[href]")].filter((link) => link.closest("main,header,footer,.site-wrap"));
    for (const link of publicCtas) {
      const target = new URL(link.href, location.href);
      if (target.origin !== origin || target.hash) continue;
      const result = await fetch(target.pathname, { method: "GET", redirect: "manual" });
      if (result.status >= 400) invalid.push(`CTA ${link.getAttribute("href")} returned ${result.status}`);
    }
    return { linkCount: links.length, buttonCount: buttons.length, invalid };
  }, baseURL);
  errors.push(...navResult.invalid);

  let focusedPrimary = false;
  let visibleFocus = false;
  for (let i = 0; i < 45; i += 1) {
    await page.keyboard.press("Tab");
    const state = await page.evaluate(() => {
      const el = document.activeElement;
      const primary = el?.matches("button,a[href],input,select,textarea,[role=button]") && Boolean(el.closest("main, [role=dialog]"));
      const css = el ? getComputedStyle(el) : null;
      const ring = Boolean(css && ((css.outlineStyle !== "none" && parseFloat(css.outlineWidth) >= 2) || (css.boxShadow !== "none" && css.boxShadow !== "rgba(0, 0, 0, 0) 0px 0px 0px 0px")));
      return { primary, ring };
    });
    if (state.primary) { focusedPrimary = true; visibleFocus = state.ring; break; }
  }
  if (!focusedPrimary) errors.push("Tab did not reach a primary control");
  else if (!visibleFocus) errors.push("keyboard focused a primary control without a visible focus ring");

  const dialogTrigger = page.locator('button[aria-haspopup="dialog"]:visible').first();
  let dialogChecked = false;
  if (await dialogTrigger.count()) {
    await dialogTrigger.click().catch(() => {});
    const dialog = page.locator('[role="dialog"]:visible').first();
    if (await dialog.count()) {
      dialogChecked = true;
      for (let i = 0; i < 14; i += 1) {
        await page.keyboard.press("Tab");
        if (!(await dialog.evaluate((node) => node.contains(document.activeElement)))) errors.push("dialog focus escaped while tabbing");
      }
      await page.keyboard.press("Escape");
      if (await dialog.count()) errors.push("dialog remained open after Escape");
    }
  }

  const fixtureMisses = fixtureState.missingFixtures.slice(fixtureState.reportedFixtures);
  fixtureState.reportedFixtures += fixtureMisses.length;
  if (fixtureMisses.length) errors.push(...fixtureMisses.map((item) => `missing fixture: ${item}`));
  if (consoleErrors.length) errors.push(...consoleErrors.map((message) => `console error: ${message}`));
  if (visualSamples.has(route[0]) && theme === "light" && (viewport.width === 390 || viewport.width === 1280)) {
    const name = `${route[0]}-${viewport.width}-${theme}.png`;
    await page.screenshot({ path: path.join(screenshotDir, name), fullPage: true, animations: "disabled" });
  }
  report.cases.push({ route: route[0], path: route[1], final_url: page.url(), authenticated: route[2], viewport: viewport.name, width: viewport.width, theme, h1_count: layout.h1, title: layout.title, document_width: layout.documentWidth, nav_links: navResult.linkCount, nav_buttons: navResult.buttonCount, dialog_checked: dialogChecked, errors });
  await page.close();
}

async function main() {
  if (!fs.existsSync(path.join(appDir, "dist", "index.html"))) throw new Error("Build apps/web first with npm run build.");
  fs.mkdirSync(screenshotDir, { recursive: true });
  await startPreview();
  const browser = await chromium.launch({ headless: true, executablePath: process.env.CHROME_EXECUTABLE_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", args: ["--no-sandbox"] });
  try {
    const context = await browser.newContext({ reducedMotion: "reduce" });
    await context.route("**/*", async (route) => {
      const url = new URL(route.request().url());
      if (url.origin === baseURL || url.origin === "http://127.0.0.1:54321") return route.continue();
      report.network_errors.push({ url: url.href, error: "external network blocked by browser review" });
      return route.abort();
    });
    const fixtureState = await installFixtures(context);
    fixtureState.reportedFixtures = 0;
    for (const route of reviewRoutes) {
      for (const viewport of viewports) for (const theme of themes) {
        const page = await context.newPage();
        await checkPage(page, route, viewport, theme, fixtureState);
      }
      console.log(`Reviewed ${route[0]}`);
    }
    report.expected_fixture_404s = fixtureState.missingFixtures;
    report.finished_at = new Date().toISOString();
    report.summary = {
      total_cases: report.cases.length,
      failed_cases: report.cases.filter((item) => item.errors.length).length,
      passed_cases: report.cases.filter((item) => !item.errors.length).length,
      network_errors: report.network_errors.length,
      missing_fixtures: report.expected_fixture_404s.length,
    };
    fs.writeFileSync(reportPath, `${JSON.stringify(report, null, 2)}\n`);
    console.log(`Browser review: ${report.summary.passed_cases}/${report.summary.total_cases} cases clean; ${report.summary.network_errors} network errors; report: ${reportPath}`);
    if (report.summary.failed_cases || report.summary.network_errors) process.exitCode = 1;
  } finally {
    await browser.close();
    preview.kill("SIGTERM");
  }
}

main().catch((error) => {
  if (preview) preview.kill("SIGTERM");
  console.error(error);
  process.exitCode = 1;
});
