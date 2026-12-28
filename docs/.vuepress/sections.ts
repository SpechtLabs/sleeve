import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// The site follows Diátaxis: one directory per kind of page. The sidebar and
// the menu come from the files, so a new page appears without a change here. A
// page needs a `title` and a `permalink` in its front matter, and can set
// `order` (low comes first) and `icon`.

const docs = join(import.meta.dirname, "..");

const sections = [
  { text: "Start here", icon: "mdi:rocket-launch", files: pagesIn("getting-started") },
  { text: "Guides", icon: "mdi:compass", files: pagesIn("guides") },
  { text: "Reference", icon: "mdi:book", files: pagesIn("reference") },
  { text: "Understanding", icon: "mdi:lightbulb", files: [...pagesIn("understanding"), "ui/design.md"] },
];

function pagesIn(directory: string): string[] {
  return readdirSync(join(docs, directory))
    .filter((file) => file.endsWith(".md"))
    .map((file) => `${directory}/${file}`);
}

function page(file: string) {
  const header = /^---\n([\s\S]*?)\n---/.exec(readFileSync(join(docs, file), "utf8"))?.[1] ?? "";
  const field = (name: string) => new RegExp(`^${name}:\\s*"?(.*?)"?\\s*$`, "m").exec(header)?.[1];
  const [text, link] = [field("title"), field("permalink")];
  if (!text || !link) throw new Error(`docs/${file} needs a title and a permalink in its front matter`);
  return { text, link, icon: field("icon") ?? "mdi:file-document-outline", order: Number(field("order") ?? 50) };
}

export const menu = sections.map(({ text, icon, files }) => ({
  text,
  icon,
  items: files
    .map(page)
    .sort((a, b) => a.order - b.order || a.text.localeCompare(b.text))
    .map(({ text, link, icon }) => ({ text, link, icon })),
}));
