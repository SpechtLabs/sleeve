// The API of docs/reference/api.md with invented data, so that every state of the
// page can be seen without a sleeve behind it.
//
// Cookies choose other states: mock_scene=empty, mock_offline=1,
// mock_fail=/api/attic (paths that start like this answer 503), mock_delay=800,
// mock_copies=30 (thousands of songs in the library),
// mock_unchecked=3 (albums whose track list couldn't be fetched).
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import type { Answer, Change, Drop, Job, LiveEvent, Question } from "../src/lib/types.ts";
import * as data from "./data.ts";
import { compare, edit, makeLibrary, moveHome, writeDetails } from "./library.ts";

const steps = ["receive", "check", "identify", "shelve"] as const;

async function readBody(incoming: IncomingMessage): Promise<Buffer> {
  const chunks: Buffer[] = [];
  for await (const chunk of incoming) chunks.push(chunk);
  return Buffer.concat(chunks);
}

export function startMock(port: number): Server {
  const drops = data.drops();
  let questions = data.questions();
  let changes = data.changes();
  let attic = data.attic();
  const gaps = data.gaps();
  let rules = data.rules();
  let library = makeLibrary();
  let copies = 1;
  let job: Job | undefined;
  /** The library before each edit, by change. */
  const before = new Map<number, typeof library>();
  const received = new Map<string, Set<string>>();
  const listeners = new Set<ServerResponse>();
  let nextId = 100;
  const now = () => Math.floor(Date.now() / 1000);

  const emit = (event: Partial<LiveEvent> & { kind: LiveEvent["kind"] }) => {
    const line = `data: ${JSON.stringify({ done: 0, total: 0, ...event })}\n\n`;
    for (const listener of listeners) listener.write(line);
  };

  // Drops that are working move along, so that the page has something to follow.
  setInterval(() => {
    for (const drop of drops) {
      if (drop.state !== "working") continue;
      const step = drop.step ?? {
        kind: "step" as const,
        drop: drop.id,
        step: "check" as const,
        done: 0,
        total: drop.files,
        message: "",
      };
      step.done += 1;
      const count = drop.count ?? {};
      if (step.step === "shelve" && (count.new ?? 0) > 0) {
        count.new = (count.new ?? 0) - 1;
        count.shelved = (count.shelved ?? 0) + 1;
        emit({ kind: "drop", drop: drop.id, state: drop.state });
      }
      if (step.done >= step.total) {
        const at = steps.indexOf(step.step ?? "check");
        if (at === steps.length - 1 || (count.new ?? 0) === 0) {
          if (drop.id <= 3) {
            // The two that come with the mock never finish.
            step.done = Math.floor(step.total / 3);
          } else {
            count.shelved = (count.shelved ?? 0) + (count.new ?? 0);
            count.new = 0;
            drop.state = "done";
            drop.finished = now();
            drop.step = undefined;
            changes = [
              {
                id: ++nextId,
                kind: "added",
                title: drop.name,
                dir: `Mock/${drop.name}`,
                evidence: ["The mock shelved this without looking at it."],
                drop: drop.id,
                created: now(),
                undone: 0,
              },
              ...changes,
            ];
            emit({ kind: "drop", drop: drop.id, state: "done" });
            emit({ kind: "library" });
            continue;
          }
        } else {
          step.step = steps[at + 1];
          step.done = 0;
          step.message = step.step === "identify" ? "Asking MusicBrainz" : "Tagging and verifying";
        }
      }
      drop.step = step;
      emit({ ...step, kind: "step" });
    }
  }, 1200).unref();

  const state = () => ({
    user: "ines@example.com",
    drops: [...drops].sort((a, b) => b.created - a.created),
    last: changes[0],
    version: "mock",
    watched: "/media/.sleeve/incoming",
    inbox: questions.length,
    songs: library.length,
    shares: true,
    books: true,
    lookup: { done: 40, total: 61 },
    searched: { done: 5, total: 8 },
    job,
    atticFiles: attic.length,
    atticBytes: attic.reduce((sum, entry) => sum + entry.size, 0),
    gaps: gaps.filter((gap) => !gap.hidden && (gap.marks ?? []).some((there) => !there)).length,
  });
  const emptyState = {
    drops: [],
    version: "mock",
    watched: "/media/.sleeve/incoming",
    inbox: 0,
    songs: 0,
    atticFiles: 0,
    atticBytes: 0,
    gaps: 0,
  };

  function answer(question: Question, body: Answer): string | undefined {
    if (body.action === "tags" && !body.album && !(body.artist && body.title))
      return "A single needs an artist and a title.";
    questions = questions.filter((item) => item.id !== question.id);
    const discard = body.action === "discard";
    const title = body.action === "tags" && body.title ? `${body.artist} - ${body.title}` : question.title;
    const change: Change = {
      id: ++nextId,
      kind: discard
        ? "aside"
        : body.action === "book"
          ? "book"
          : body.action === "replace"
            ? "replaced"
            : body.action === "bonus"
              ? "filled"
              : "added",
      title,
      books: body.action === "book" ? (question.body.files?.length ?? 1) : undefined,
      dir: discard ? "" : title.replace(" - ", "/"),
      evidence: [
        discard
          ? "You discarded it from the inbox."
          : body.action === "book"
            ? "You said it's an audiobook."
            : body.action === "release"
              ? "You chose the edition."
              : body.pattern
                ? "You named it, and made a rule from it."
                : "You decided it in the inbox.",
      ],
      drop: question.drop,
      created: now(),
      undone: 0,
      shared:
        body.action === "release" || body.action === "recording"
          ? { waiting: 1, sent: 0, due: now() + 86_400 }
          : undefined,
    };
    changes = [change, ...changes];
    if (discard)
      attic = [
        {
          path: `discarded/${question.id}`,
          was: question.body.files?.[0]?.path ?? "",
          why: "discarded",
          title: question.title,
          drop: question.drop,
          size: 5_000_000,
          created: now(),
        },
        ...attic,
      ];
    if (body.pattern) {
      rules = [...rules, { id: ++nextId, pattern: body.pattern, artist: body.artist ?? "", uses: 1, created: now() }];
      questions = questions.filter((item) => !item.body.files?.[0]?.path.includes(body.pattern ?? "\u0000"));
    }
    const drop = drops.find((item) => item.id === question.drop);
    if (drop?.count) {
      const files = question.body.files?.length ?? 1;
      drop.count.asked = Math.max(0, (drop.count.asked ?? 0) - files);
      const to = discard ? "attic" : body.action === "book" ? "book" : "shelved";
      drop.count[to] = (drop.count[to] ?? 0) + files;
    }
    emit({ kind: "inbox" });
    emit({ kind: "library" });
    emit({ kind: "drop", drop: question.drop });
    return undefined;
  }

  const server = createServer(async (incoming, outgoing) => {
    const url = new URL(incoming.url ?? "/", "http://localhost");
    const path = url.pathname;
    const method = incoming.method ?? "GET";
    const cookies = Object.fromEntries(
      (incoming.headers.cookie ?? "").split("; ").map((pair) => pair.split("=").map(decodeURIComponent)),
    );
    const empty = cookies.mock_scene === "empty";
    const raw = await readBody(incoming);
    const json = () => (raw.length ? JSON.parse(raw.toString("utf8")) : {});

    const send = (status: number, body?: unknown) => {
      outgoing.writeHead(body === undefined ? 204 : status, { "Content-Type": "application/json" });
      outgoing.end(body === undefined ? undefined : JSON.stringify(body));
    };
    const fail = (status: number, error: string) => send(status, { error });

    if (path === "/api/events") {
      if (cookies.mock_offline) return fail(503, "The mock is playing dead.");
      outgoing.writeHead(200, {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-store",
        Connection: "keep-alive",
      });
      outgoing.write(": hello\n\n");
      listeners.add(outgoing);
      incoming.on("close", () => listeners.delete(outgoing));
      return;
    }

    await new Promise((resolve) => setTimeout(resolve, Number(cookies.mock_delay) || 0));
    if (cookies.mock_fail && path.startsWith(cookies.mock_fail))
      return fail(503, "The mock was told to fail here. Nothing was changed.");

    const dropMatch = path.match(/^\/api\/drops\/(\d+)\/(file|complete|retry|attic)$/);
    const inboxMatch = path.match(/^\/api\/inbox\/(\d+)\/(compare|answer)$/);
    const undoMatch = path.match(/^\/api\/history\/(\d+)\/undo$/);
    const ruleMatch = path.match(/^\/api\/rules\/(\d+)$/);

    if (path === "/api/state") return send(200, empty ? emptyState : state());
    if (path === "/api/inbox" && method === "GET") return send(200, empty ? [] : questions);
    if (path === "/api/rules" && method === "GET") return send(200, empty ? [] : rules);
    if (path === "/api/rules/preview") {
      const pattern = url.searchParams.get("pattern") ?? "";
      return send(
        200,
        questions
          .flatMap((question) => (question.body.files ?? []).map((file) => file.path))
          .filter((name) => name.includes(pattern)),
      );
    }
    if (ruleMatch && method === "DELETE") {
      rules = rules.filter((rule) => rule.id !== Number(ruleMatch[1]));
      emit({ kind: "inbox" });
      return send(204);
    }
    if (path === "/api/history") {
      const words = (url.searchParams.get("q") ?? "").toLowerCase();
      const before = Number(url.searchParams.get("before")) || Number.POSITIVE_INFINITY;
      return send(
        200,
        empty ? [] : changes.filter((change) => change.id < before && change.title.toLowerCase().includes(words)),
      );
    }
    if (undoMatch && method === "POST") {
      const change = changes.find((item) => item.id === Number(undoMatch[1]));
      if (!change) return fail(404, "There's no such entry.");
      if (change.kind === "undo" || change.undone) return fail(409, "That was taken back already.");
      if (change.kind === "replaced" && !attic.some((entry) => entry.title === change.title))
        return fail(409, "The copy it replaced was deleted from the attic, so there's nothing to put back.");
      library = before.get(change.id) ?? library;
      change.undone = now();
      changes = [
        {
          id: ++nextId,
          kind: "undo",
          title: change.title,
          dir: "",
          evidence: ["Taken back by you"],
          drop: change.drop,
          undoes: change.id,
          created: now(),
          undone: 0,
        },
        ...changes,
      ];
      emit({ kind: "library" });
      return send(204);
    }
    if (path.startsWith("/api/library")) {
      if (Number(cookies.mock_copies) > 0 && Number(cookies.mock_copies) !== copies) {
        copies = Number(cookies.mock_copies);
        library = makeLibrary(copies);
      }
      if (path === "/api/library") return send(200, empty ? [] : library);
      const body = json();
      if (path === "/api/library/compare") {
        await new Promise((resolve) => setTimeout(resolve, 600));
        const found = compare(library, body.songs, body.link);
        return typeof found === "string" ? fail(409, found) : send(200, found);
      }
      if (path === "/api/library/job") {
        if (method === "DELETE") {
          job = job?.finished ? undefined : job && { ...job, stopping: true };
          emit({ kind: "job" });
          return send(204);
        }
        const { kind, songs: paths } = body as { kind: Job["kind"]; songs: string[] };
        job = { kind, done: 0, total: paths.length, changed: 0 };
        const work = async () => {
          for (let at = 0; at < paths.length && job && !job.stopping; at += 25) {
            const part = paths.slice(at, at + 25);
            for (let n = 1; n <= part.length; n++) {
              await new Promise((resolve) => setTimeout(resolve, 120));
              emit({ kind: "edit", done: n, total: part.length });
            }
            const did = kind === "albums" ? moveHome(library, part) : writeDetails(library, part);
            library = did.songs;
            job = { ...job, done: at + part.length, changed: job.changed + did.effect.songs };
            emit({ kind: "library" });
            emit({ kind: "job" });
          }
          if (job) job = { ...job, finished: true };
          emit({ kind: "job" });
        };
        work();
        emit({ kind: "job" });
        return send(204);
      }
      let steps = body.steps;
      let title = "";
      if (path === "/api/library/link") {
        const found = compare(library, body.songs, body.link);
        if (typeof found === "string") return fail(409, found);
        steps = found.songs
          .filter((song) => body.only.includes(song.path))
          .map((song) => ({ songs: [song.path], set: { title: song.tags?.title, year: song.tags?.year } }));
      }
      const old = library;
      let done = edit(library, steps ?? []);
      if (path === "/api/library/cover") {
        const dirs = library.filter((song) => body.songs.includes(song.path)).map((song) => song.dir);
        const next = library.map((song) =>
          dirs.includes(song.dir) ? { ...song, cover: true, size: song.size + 1 } : song,
        );
        done = { songs: next, effect: { songs: dirs.length, folders: [], paths: [], notes: [] } };
      }
      if (path === "/api/library/albums") done = moveHome(library, body.songs);
      if (path === "/api/library/details") done = writeDetails(library, body.songs);
      if (typeof done === "string") return fail(409, done);
      if (body.try) return send(200, done.effect);
      for (let n = 1; n <= Math.min(done.effect.songs, 20); n++) {
        await new Promise((resolve) => setTimeout(resolve, 60));
        emit({ kind: "edit", done: n, total: Math.min(done.effect.songs, 20) });
      }
      library = done.songs;
      const first = library.find((song, index) => song !== old[index] && song.path !== old[index].path) ?? library[0];
      title = done.effect.songs > 1 ? `${done.effect.songs} songs` : `${first.tags.artist} - ${first.tags.title}`;
      changes = [
        {
          id: ++nextId,
          kind: "edited",
          title,
          dir: first.dir,
          evidence: ["Changed in the library."],
          edited: done.effect.songs,
          drop: 0,
          created: now(),
          undone: 0,
        },
        ...changes,
      ];
      before.set(nextId, old);
      emit({ kind: "library" });
      return send(200, { ...done.effect, change: nextId });
    }
    if (path === "/api/attic" && method === "GET") return send(200, empty ? [] : attic);
    if (path === "/api/attic/restore") {
      const paths: string[] = json().paths ?? [];
      const back = attic
        .filter((entry) => paths.includes(entry.path))
        .map((entry) => ({ path: entry.path, where: entry.why === "discarded" ? "inbox" : "library" }));
      attic = attic.filter((entry) => !paths.includes(entry.path));
      emit({ kind: "library" });
      return send(200, back);
    }
    if (path === "/api/attic/delete") {
      const paths: string[] = json().paths ?? [];
      const freed = attic.filter((entry) => paths.includes(entry.path)).reduce((sum, entry) => sum + entry.size, 0);
      attic = attic.filter((entry) => !paths.includes(entry.path));
      emit({ kind: "library" });
      return send(200, { freed });
    }
    if (path === "/api/gaps" && method === "GET")
      return send(200, {
        ready: true,
        unchecked: Number(cookies.mock_unchecked) || (empty ? 0 : 2),
        albums: empty ? [] : gaps,
      });
    if (path === "/api/gaps/hide") {
      const { release, hidden } = json();
      for (const gap of gaps) if (gap.release === release) gap.hidden = Boolean(hidden);
      emit({ kind: "gaps" });
      return send(204);
    }
    if (path === "/api/cover") return fail(404, "There's no cover.");
    if (path === "/api/audio") return fail(404, "The mock has no audio.");

    if (path === "/api/drops" && method === "POST") {
      const { name, files } = json() as { name: string; files: { path: string; size: number }[] };
      let drop = drops.find((item) => item.name === name && item.state === "receiving");
      if (!drop) {
        drop = {
          id: ++nextId,
          name,
          origin: "browser",
          state: "receiving",
          bytes: files.reduce((sum, file) => sum + file.size, 0),
          others: {},
          created: now(),
          finished: 0,
          count: {},
          files: 0,
        } satisfies Drop;
        drops.push(drop);
        received.set(String(drop.id), new Set());
      }
      (drop as Drop & { announced?: number }).announced = files.length;
      emit({ kind: "drop", drop: drop.id, state: "receiving" });
      return send(200, { id: drop.id, have: [...(received.get(String(drop.id)) ?? [])] });
    }
    if (dropMatch) {
      const drop = drops.find((item) => item.id === Number(dropMatch[1]));
      if (!drop) return fail(404, "There's no such drop.");
      if (dropMatch[2] === "file") {
        // Slow enough to watch, and one name always breaks, to show a resume.
        await new Promise((resolve) => setTimeout(resolve, 350));
        const name = url.searchParams.get("path") ?? "";
        const have = received.get(String(drop.id)) ?? new Set();
        if (name.includes("break") && !have.has(`tried:${name}`)) {
          have.add(`tried:${name}`);
          incoming.socket.destroy();
          return;
        }
        have.add(name);
        received.set(String(drop.id), have);
        return send(204);
      }
      if (dropMatch[2] === "complete") {
        const total = (drop as Drop & { announced?: number }).announced ?? 1;
        Object.assign(drop, {
          state: "working",
          files: total,
          count: { new: total },
          step: { kind: "step", drop: drop.id, step: "check", done: 0, total, message: "Decoding every file" },
        });
      } else if (dropMatch[2] === "retry") {
        Object.assign(drop, {
          state: "working",
          message: undefined,
          step: {
            kind: "step",
            drop: drop.id,
            step: "shelve",
            done: 0,
            total: drop.files,
            message: "Tagging and verifying",
          },
        });
      } else {
        Object.assign(drop, { state: "canceled", finished: now(), count: { attic: drop.files || 0 } });
      }
      emit({ kind: "drop", drop: drop.id, state: drop.state });
      return send(204);
    }
    if (path === "/api/inbox/again" && method === "POST") {
      const waiting = questions.reduce((sum, item) => sum + (item.body.files?.length ?? 0), 0);
      emit({ kind: "inbox" });
      return send(200, { files: waiting });
    }
    if (inboxMatch) {
      const question = questions.find((item) => item.id === Number(inboxMatch[1]));
      if (!question) return fail(409, "This one was settled a moment ago.");
      if (inboxMatch[2] === "compare") {
        const link: string = json().link ?? "";
        if (link.includes("ffff")) return fail(404, "MusicBrainz has no entry at that address.");
        if (link.includes("/recording/"))
          return send(200, {
            recording: {
              id: "33333333-cccc-4ccc-8ccc-000000000001",
              title: "Lanterns (live at the Boathouse)",
              artist: "Wren Okafor",
              goes: "Wren Okafor/Singles/Lanterns (live at the Boathouse).opus",
              off: 2,
            },
          });
        return send(200, {
          release: {
            ...data.editions[1],
            release: "11111111-aaaa-4aaa-8aaa-000000000009",
            disambiguation: "2014 reissue",
            date: "2014-10-06",
            country: "DE",
          },
        });
      }
      const problem = answer(question, json());
      return problem ? fail(409, problem) : send(204);
    }
    return fail(404, "The mock doesn't know this address.");
  });

  return server.listen(port, "127.0.0.1");
}

if (import.meta.main) startMock(Number(process.env.MOCK_PORT) || 4201);
