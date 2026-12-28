// Collecting dropped files and sending them. No markup here, so it has tests.

export interface Picked {
  /** Path below the root of the drop, with forward slashes. */
  path: string;
  file: File;
}

export interface Plan {
  name: string;
  files: Picked[];
}

const junk = /(^|\/)(\.DS_Store|Thumbs\.db|desktop\.ini|\._[^/]*)$/i;

/**
 * Names a drop and makes its paths relative. One folder gives its name and
 * loses it from the paths; one file gives its own name; anything else is a
 * pile.
 */
export function plan(picked: Picked[]): Plan {
  const files = picked
    .filter(({ path }) => !junk.test(path))
    .map(({ path, file }) => ({ path: path.replace(/^\/+/, ""), file }));
  if (files.length === 1 && !files[0].path.includes("/")) return { name: files[0].path, files };

  const roots = new Set(files.map(({ path }) => (path.includes("/") ? path.slice(0, path.indexOf("/")) : "")));
  const [root] = roots;
  if (roots.size === 1 && root) {
    return { name: root, files: files.map(({ path, file }) => ({ path: path.slice(root.length + 1), file })) };
  }
  return { name: `Pile of ${files.length} files`, files };
}

/** The files still to send, given what the server says it has. */
export function remaining(files: Picked[], have: string[] | null | undefined): Picked[] {
  const there = new Set(have ?? []);
  return files.filter(({ path }) => !there.has(path));
}

/** Files chosen through an input. `webkitRelativePath` is set for a folder. */
export function fromInput(list: FileList | File[]): Picked[] {
  return Array.from(list, (file) => ({ path: file.webkitRelativePath || file.name, file }));
}

interface Entry {
  isFile: boolean;
  isDirectory: boolean;
  fullPath: string;
  file?: (done: (file: File) => void, failed: (cause: unknown) => void) => void;
  createReader?: () => { readEntries: (done: (entries: Entry[]) => void, failed: (cause: unknown) => void) => void };
}

async function walk(entry: Entry, into: Picked[]): Promise<void> {
  if (entry.isFile && entry.file) {
    const file = await new Promise<File>((done, failed) => entry.file?.(done, failed));
    into.push({ path: entry.fullPath.replace(/^\/+/, ""), file });
    return;
  }
  if (!entry.isDirectory || !entry.createReader) return;
  const reader = entry.createReader();
  // A reader hands out a folder in batches and ends with an empty one.
  for (;;) {
    const batch = await new Promise<Entry[]>((done, failed) => reader.readEntries(done, failed));
    if (!batch.length) return;
    for (const child of batch) await walk(child, into);
  }
}

/** Everything in a drop, folders included. The entries must be taken before the first await. */
export async function fromDrop(transfer: DataTransfer): Promise<Picked[]> {
  const items = Array.from(transfer.items ?? []).filter((item) => item.kind === "file");
  const entries = items.map((item) => (item.webkitGetAsEntry?.() ?? null) as Entry | null);
  const loose = Array.from(transfer.files ?? []);

  if (!entries.some(Boolean)) return fromInput(loose);
  const picked: Picked[] = [];
  for (const entry of entries) if (entry) await walk(entry, picked);
  return picked;
}

export interface Sender {
  announce: (name: string, files: { path: string; size: number }[]) => Promise<{ id: number; have: string[] | null }>;
  put: (id: number, picked: Picked, onBytes: (sent: number) => void) => Promise<void>;
  complete: (id: number) => Promise<void>;
}

export interface Progress {
  id: number;
  files: number;
  sentFiles: number;
  bytes: number;
  sentBytes: number;
}

/**
 * Sends a plan: announce, send what's missing a few at a time, complete.
 * Dropping the same thing again resumes, because the server answers with what
 * it has.
 */
export async function sendPlan(
  what: Plan,
  sender: Sender,
  onProgress: (progress: Progress) => void,
  parallel = 3,
): Promise<number> {
  const { id, have } = await sender.announce(
    what.name,
    what.files.map(({ path, file }) => ({ path, size: file.size })),
  );
  const todo = remaining(what.files, have);
  const bytes = what.files.reduce((sum, { file }) => sum + file.size, 0);
  const done = what.files.length - todo.length;
  const doneBytes = bytes - todo.reduce((sum, { file }) => sum + file.size, 0);

  const partial = new Map<string, number>();
  let sentFiles = done;
  let finishedBytes = doneBytes;
  const report = () => {
    let moving = 0;
    for (const sent of partial.values()) moving += sent;
    onProgress({ id, files: what.files.length, sentFiles, bytes, sentBytes: finishedBytes + moving });
  };
  report();

  let next = 0;
  const worker = async () => {
    while (next < todo.length) {
      const picked = todo[next];
      next += 1;
      await sender.put(id, picked, (sent) => {
        partial.set(picked.path, sent);
        report();
      });
      partial.delete(picked.path);
      sentFiles += 1;
      finishedBytes += picked.file.size;
      report();
    }
  };
  await Promise.all(Array.from({ length: Math.min(parallel, todo.length) }, worker));
  await sender.complete(id);
  return id;
}
