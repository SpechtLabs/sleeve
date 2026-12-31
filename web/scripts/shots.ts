// Takes a picture of every screen, in both themes and at two widths, so that a
// change to the design can be looked at before it ships.
//
//   bun x playwright install chromium   once (or set SHOTS_CHROME to a Chromium you have)
//   mise run web:dev                    in another terminal
//   bun scripts/shots.ts [directory] [only]
//
// `only` is a part of a picture's name, such as "inbox" or "phone".
import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { chromium, type Page } from "playwright";

const base = process.env.SHOTS_URL ?? "http://127.0.0.1:4200";
const directory = process.argv[2] ?? join(import.meta.dirname, "../.shots");
const only = process.argv[3];

interface Shot {
  name: string;
  path: string;
  /** Cookies of the mock API, see mock/server.ts. */
  cookies?: Record<string, string>;
  /** Something to do before the picture. */
  prepare?: (page: Page) => Promise<void>;
}

const shots: Shot[] = [
  { name: "drop", path: "/" },
  { name: "drop-empty", path: "/", cookies: { mock_scene: "empty" } },
  { name: "drop-offline", path: "/", cookies: { mock_offline: "1" } },
  {
    name: "drop-uploading",
    path: "/",
    prepare: async (page) => {
      await page.locator("input[type=file]:not([webkitdirectory])").setInputFiles(tones(9, "Tide"));
      await page.getByText("Keep this page open").waitFor();
      await page.waitForTimeout(500);
    },
  },
  {
    name: "drop-upload-broken",
    path: "/",
    prepare: async (page) => {
      // The mock drops the connection once for a name with "break" in it.
      await page.locator("input[type=file]:not([webkitdirectory])").setInputFiles(tones(4, "break"));
      await page.getByText("The upload broke off.").waitFor();
    },
  },
  { name: "inbox-edition", path: "/inbox?case=1" },
  { name: "inbox-single", path: "/inbox?case=2" },
  { name: "inbox-group", path: "/inbox?case=pile-2" },
  { name: "inbox-replace", path: "/inbox?case=9" },
  { name: "inbox-belongs", path: "/inbox?case=10" },
  { name: "inbox-album", path: "/inbox?case=11" },
  { name: "inbox-book", path: "/inbox?case=20" },
  { name: "inbox-damaged", path: "/inbox?case=12" },
  { name: "inbox-failed", path: "/inbox?case=13" },
  { name: "inbox-queue", path: "/inbox" },
  {
    name: "inbox-pick",
    path: "/inbox",
    prepare: async (page) => {
      await page.getByRole("button", { name: "Select several" }).click();
      await page
        .getByRole("checkbox", { name: /^Select all/ })
        .last()
        .click();
    },
  },
  { name: "inbox-empty", path: "/inbox", cookies: { mock_scene: "empty" } },
  {
    name: "inbox-link",
    path: "/inbox?case=1",
    prepare: async (page) => {
      await page.keyboard.press("l");
      await page
        .getByRole("textbox", { name: "MusicBrainz link" })
        .fill("https://musicbrainz.org/recording/33333333-cccc-4ccc-8ccc-000000000001");
      await page.getByRole("button", { name: "Compare with my files" }).click();
      await page.getByRole("button", { name: "File as this recording" }).waitFor();
    },
  },
  { name: "rules", path: "/inbox/rules" },
  { name: "history", path: "/history" },
  { name: "history-entry", path: "/history?entry=4" },
  { name: "history-empty", path: "/history", cookies: { mock_scene: "empty" } },
  { name: "attic", path: "/attic" },
  {
    name: "attic-confirm",
    path: "/attic",
    prepare: async (page) => {
      await page.getByRole("button", { name: "Delete all for good…" }).click();
      await page.getByRole("alertdialog").waitFor();
    },
  },
  { name: "attic-empty", path: "/attic", cookies: { mock_scene: "empty" } },
  { name: "attic-failed", path: "/attic", cookies: { mock_fail: "/api/attic" } },
  { name: "gaps", path: "/gaps" },
  { name: "gaps-empty", path: "/gaps", cookies: { mock_scene: "empty" } },
  { name: "gaps-unchecked", path: "/gaps", cookies: { mock_scene: "empty", mock_unchecked: "3" } },
  {
    name: "keys",
    path: "/inbox?case=1",
    prepare: async (page) => {
      await page.keyboard.press("?");
      await page.getByRole("dialog").waitFor();
    },
  },
];

/** Invented files to upload. The mock doesn't look inside them. */
function tones(count: number, word: string) {
  return Array.from({ length: count }, (_, index) => ({
    name: `${String(index + 1).padStart(2, "0")} ${word} ${index + 1}.flac`,
    mimeType: "audio/flac",
    buffer: Buffer.alloc(180_000, index),
  }));
}

const sizes = [
  { name: "desktop", width: 1360, height: 900 },
  { name: "phone", width: 390, height: 844 },
];

mkdirSync(directory, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.SHOTS_CHROME || undefined });
let failed = 0;

for (const size of sizes) {
  for (const theme of ["light", "dark"] as const) {
    for (const shot of shots) {
      const name = `${shot.name}-${size.name}-${theme}`;
      if (only && !name.includes(only)) continue;
      const context = await browser.newContext({
        viewport: { width: size.width, height: size.height },
        colorScheme: theme,
      });
      await context.addCookies(
        Object.entries(shot.cookies ?? {}).map(([key, value]) => ({ name: key, value, url: base })),
      );
      const page = await context.newPage();
      const problems: string[] = [];
      page.on("pageerror", (cause) => problems.push(cause.message));
      page.on("console", (message) => {
        if (message.type() === "error" && !/Failed to load resource/.test(message.text()))
          problems.push(message.text());
      });
      try {
        await page.goto(base + shot.path, { waitUntil: "domcontentloaded" });
        await page.locator("main :is(h1, h2):visible").first().waitFor({ timeout: 15_000 });
        await page.waitForTimeout(500);
        await shot.prepare?.(page);
        await page.waitForTimeout(250);
        await page.screenshot({ path: join(directory, `${name}.png`), fullPage: true });
      } catch (cause) {
        problems.push(cause instanceof Error ? cause.message.split("\n")[0] : String(cause));
      }
      if (problems.length) {
        failed += 1;
        console.error(`${name}: ${problems.join(" | ")}`);
      }
      await context.close();
    }
  }
}

await browser.close();
console.log(`Pictures are in ${directory}`);
if (failed) process.exit(1);
