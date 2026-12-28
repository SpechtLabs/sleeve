import { expect, test, vi } from "vitest";
import { type Picked, type Progress, plan, remaining, type Sender, sendPlan } from "@/lib/upload";

const pick = (path: string, size = 10): Picked => ({ path, file: { size, name: path } as File });

test("one folder names the drop and leaves the paths", () => {
  const made = plan([
    pick("Salt Year/01 a.flac"),
    pick("Salt Year/cover.jpg"),
    pick("Salt Year/.DS_Store"),
    pick("Salt Year/scans/back.png"),
  ]);
  expect(made.name).toBe("Salt Year");
  expect(made.files.map((file) => file.path)).toEqual(["01 a.flac", "cover.jpg", "scans/back.png"]);
});

test("one file is named after itself, and loose files are a pile", () => {
  expect(plan([pick("Lanterns.opus")])).toMatchObject({ name: "Lanterns.opus", files: [{ path: "Lanterns.opus" }] });
  const pile = plan([pick("a.mp3"), pick("b.mp3"), pick("Album/c.mp3")]);
  expect(pile.name).toBe("Pile of 3 files");
  expect(pile.files.map((file) => file.path)).toEqual(["a.mp3", "b.mp3", "Album/c.mp3"]);
});

test("what the server has isn't sent again", () => {
  const files = [pick("a"), pick("b"), pick("c")];
  expect(remaining(files, ["a", "c"]).map((file) => file.path)).toEqual(["b"]);
  expect(remaining(files, null)).toHaveLength(3);
});

function sender(have: string[], fail?: string) {
  let running = 0;
  let most = 0;
  const sent: string[] = [];
  const made: Sender = {
    announce: vi.fn(async () => ({ id: 7, have })),
    put: vi.fn(async (_id, picked, onBytes) => {
      running += 1;
      most = Math.max(most, running);
      await Promise.resolve();
      onBytes(picked.file.size / 2);
      await Promise.resolve();
      running -= 1;
      if (picked.path === fail) throw new Error("gone");
      sent.push(picked.path);
    }),
    complete: vi.fn(async () => {}),
  };
  return { made, sent, most: () => most };
}

test("a resumed upload sends only what is missing, three at a time, and then completes", async () => {
  const what = plan(Array.from({ length: 8 }, (_, index) => pick(`Album/${index}.flac`, 100)));
  const { made, sent, most } = sender(["0.flac", "1.flac"]);
  const seen: Progress[] = [];

  await expect(sendPlan(what, made, (progress) => seen.push({ ...progress }))).resolves.toBe(7);

  expect(made.announce).toHaveBeenCalledWith("Album", expect.arrayContaining([{ path: "0.flac", size: 100 }]));
  expect(sent.sort()).toEqual(["2.flac", "3.flac", "4.flac", "5.flac", "6.flac", "7.flac"]);
  expect(most()).toBe(3);
  expect(made.complete).toHaveBeenCalledWith(7);
  // What was there before counts as sent from the start.
  expect(seen[0]).toMatchObject({ files: 8, sentFiles: 2, bytes: 800, sentBytes: 200 });
  expect(seen.at(-1)).toMatchObject({ sentFiles: 8, sentBytes: 800 });
  // The number never goes backwards.
  expect(seen.every((progress, index) => index === 0 || progress.sentBytes >= seen[index - 1].sentBytes)).toBe(true);
});

test("a file that fails stops the upload before it is completed", async () => {
  const what = plan([pick("Album/a.flac"), pick("Album/b.flac")]);
  const { made } = sender([], "b.flac");
  await expect(sendPlan(what, made, () => {})).rejects.toThrow("gone");
  expect(made.complete).not.toHaveBeenCalled();
});

test("nothing left to send still completes the drop", async () => {
  const what = plan([pick("Album/a.flac")]);
  const { made } = sender(["a.flac"]);
  await sendPlan(what, made, () => {});
  expect(made.put).not.toHaveBeenCalled();
  expect(made.complete).toHaveBeenCalled();
});
