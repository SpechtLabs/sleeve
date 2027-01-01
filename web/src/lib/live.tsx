"use client";

import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { ApiError, errorSentence, request, send, unreachable } from "./client";
import type { LiveEvent, Question, State } from "./types";
import { fromInput, type Picked, type Plan, plan, sendPlan } from "./upload";

export interface Upload {
  key: number;
  name: string;
  files: number;
  sentFiles: number;
  bytes: number;
  sentBytes: number;
  /** The drop on the server, once it's announced. */
  drop?: number;
  state: "sending" | "broken";
  error?: string;
}

/** How often each kind of thing changed. A page reads its data again when its number moves. */
export interface Revisions {
  drop: number;
  inbox: number;
  library: number;
  gaps: number;
}

interface Live {
  state?: State;
  error?: string;
  /** The page can't see sleeve. The work carries on without it. */
  offline: boolean;
  /** The sign-in ran out while the page was open. */
  signedOut: boolean;
  steps: ReadonlyMap<number, LiveEvent>;
  /** Songs that a running edit has written, and how many it will. */
  editing?: { done: number; total: number };
  rev: Revisions;
  reload: () => void;
  /** The open questions, oldest first. Undefined until the first answer. */
  questions?: Question[];
  questionsError?: string;
  reloadQuestions: () => void;
  uploads: Upload[];
  startUpload: (picked: Picked[]) => void;
  retryUpload: (key: number) => void;
  dismissUpload: (key: number) => void;
  chooseFiles: (folder: boolean) => void;
  /** Something the page itself just did, for the strip above the tabs. */
  note?: { text: string; undo: boolean };
  /** `undo` offers to take back the last change next to the words. */
  say: (text: string | undefined, undo?: boolean) => void;
}

const LiveContext = createContext<Live | null>(null);

export function useLive(): Live {
  const live = useContext(LiveContext);
  if (!live) throw new Error("useLive needs the LiveProvider around it");
  return live;
}

function putFile(id: number, picked: Picked, onBytes: (sent: number) => void): Promise<void> {
  return new Promise((done, failed) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", `/api/drops/${id}/file?path=${encodeURIComponent(picked.path)}`);
    xhr.upload.onprogress = (event) => onBytes(event.loaded);
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) done();
      else failed(new ApiError(xhr.status, errorSentence(xhr.status, xhr.responseText)));
    };
    xhr.onerror = () => failed(new ApiError(0, unreachable));
    xhr.send(picked.file);
  });
}

const sender = {
  announce: (name: string, files: { path: string; size: number }[]) =>
    send<{ id: number; have: string[] | null }>("POST", "/api/drops", { name, files }),
  put: putFile,
  complete: (id: number) => send("POST", `/api/drops/${id}/complete`),
};

export function LiveProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<State>();
  const [error, setError] = useState<string>();
  const [offline, setOffline] = useState(false);
  const [signedOut, setSignedOut] = useState(false);
  const [steps, setSteps] = useState<ReadonlyMap<number, LiveEvent>>(new Map());
  const [editing, setEditing] = useState<{ done: number; total: number }>();
  const [rev, setRev] = useState<Revisions>({ drop: 0, inbox: 0, library: 0, gaps: 0 });
  const [uploads, setUploads] = useState<Upload[]>([]);
  const [note, setNote] = useState<{ text: string; undo: boolean }>();
  const say = useCallback((text: string | undefined, undo = false) => setNote(text ? { text, undo } : undefined), []);
  const folderInput = useRef<HTMLInputElement>(null);
  const filesInput = useRef<HTMLInputElement>(null);
  const nextKey = useRef(1);
  const plans = useRef(new Map<number, Plan>());

  const reload = useCallback(() => {
    request<State>("/api/state").then(
      (data) => {
        setState(data);
        setError(undefined);
        setSignedOut(false);
      },
      (cause) => {
        setError(cause instanceof Error ? cause.message : unreachable);
        setSignedOut(cause instanceof ApiError && cause.status === 401);
      },
    );
  }, []);

  useEffect(() => {
    reload();
    let source: EventSource | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let pending: ReturnType<typeof setTimeout> | undefined;
    let closed = false;

    const connect = () => {
      source = new EventSource("/api/events");
      source.onopen = () => {
        setOffline(false);
        // Whatever happened while the page couldn't see it.
        setRev((now) => ({ drop: now.drop + 1, inbox: now.inbox + 1, library: now.library + 1, gaps: now.gaps + 1 }));
        reload();
      };
      source.onmessage = (message) => {
        let event: LiveEvent;
        try {
          event = JSON.parse(message.data);
        } catch {
          return;
        }
        if (event.kind === "step") {
          if (event.drop) setSteps((now) => new Map(now).set(event.drop as number, event));
          return;
        }
        if (event.kind === "edit") {
          setEditing(event.done < event.total ? { done: event.done, total: event.total } : undefined);
          return;
        }
        if (event.kind === "job") {
          setEditing(undefined);
          clearTimeout(pending);
          pending = setTimeout(reload, 120);
          return;
        }
        // New details stand beside the songs of the library.
        const kind = event.kind === "details" ? "library" : event.kind;
        setRev((now) => ({ ...now, [kind]: (now[kind] ?? 0) + 1 }));
        // Several events often arrive together; one request answers them all.
        clearTimeout(pending);
        pending = setTimeout(reload, 120);
      };
      source.onerror = () => {
        setOffline(true);
        // The stream can't say why it broke. This request can.
        reload();
        // The browser retries by itself unless the server refused outright.
        if (source?.readyState === EventSource.CLOSED && !closed) {
          clearTimeout(timer);
          timer = setTimeout(connect, 8000);
        }
      };
    };
    connect();

    return () => {
      closed = true;
      source?.close();
      clearTimeout(timer);
      clearTimeout(pending);
    };
  }, [reload]);

  const run = useCallback(
    (key: number, what: Plan) => {
      sendPlan(what, sender, (progress) =>
        setUploads((now) =>
          now.map((upload) =>
            upload.key === key
              ? { ...upload, drop: progress.id, sentFiles: progress.sentFiles, sentBytes: progress.sentBytes }
              : upload,
          ),
        ),
      ).then(
        () => {
          setUploads((now) => now.filter((upload) => upload.key !== key));
          reload();
        },
        (cause) => {
          const message = cause instanceof Error ? cause.message : unreachable;
          setUploads((now) =>
            now.map((upload) => (upload.key === key ? { ...upload, state: "broken", error: message } : upload)),
          );
        },
      );
    },
    [reload],
  );

  const startUpload = useCallback(
    (picked: Picked[]) => {
      const what = plan(picked);
      if (!what.files.length) {
        say("Nothing in that drop was a file sleeve could take.");
        return;
      }
      const key = nextKey.current;
      nextKey.current += 1;
      plans.current.set(key, what);
      const bytes = what.files.reduce((sum, { file }) => sum + file.size, 0);
      setUploads((now) => [
        { key, name: what.name, files: what.files.length, sentFiles: 0, bytes, sentBytes: 0, state: "sending" },
        ...now,
      ]);
      run(key, what);
    },
    [run, say],
  );

  const retryUpload = useCallback(
    (key: number) => {
      const what = plans.current.get(key);
      if (!what) return;
      setUploads((now) =>
        now.map((upload) => (upload.key === key ? { ...upload, state: "sending", error: undefined } : upload)),
      );
      run(key, what);
    },
    [run],
  );

  const dismissUpload = useCallback(
    (key: number) => setUploads((now) => now.filter((upload) => upload.key !== key)),
    [],
  );

  // Leaving now would break the upload off. It could be resumed, but only by dropping again.
  const inbox = useLoad<Question[] | null>("/api/inbox", rev.inbox);
  const questions = useMemo(() => (inbox.data === undefined ? undefined : (inbox.data ?? [])), [inbox.data]);

  const sending = uploads.some((upload) => upload.state === "sending");
  useEffect(() => {
    if (!sending) return;
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [sending]);

  const chooseFiles = useCallback((folder: boolean) => (folder ? folderInput : filesInput).current?.click(), []);

  const take = (input: HTMLInputElement) => {
    if (input.files?.length) startUpload(fromInput(input.files));
    input.value = "";
  };

  const value = useMemo<Live>(
    () => ({
      state,
      error,
      offline,
      signedOut,
      steps,
      editing,
      rev,
      reload,
      questions,
      questionsError: inbox.error,
      reloadQuestions: inbox.reload,
      uploads,
      startUpload,
      retryUpload,
      dismissUpload,
      chooseFiles,
      note,
      say,
    }),
    [
      state,
      error,
      offline,
      signedOut,
      steps,
      editing,
      rev,
      reload,
      questions,
      inbox.error,
      inbox.reload,
      uploads,
      startUpload,
      retryUpload,
      dismissUpload,
      chooseFiles,
      note,
      say,
    ],
  );

  return (
    <LiveContext.Provider value={value}>
      {children}
      <input
        ref={filesInput}
        type="file"
        multiple
        hidden
        tabIndex={-1}
        aria-hidden="true"
        onChange={(event) => take(event.currentTarget)}
      />
      <input
        ref={(node) => {
          folderInput.current = node;
          // React doesn't know this attribute; it makes the dialog offer folders.
          node?.setAttribute("webkitdirectory", "");
        }}
        type="file"
        multiple
        hidden
        tabIndex={-1}
        aria-hidden="true"
        onChange={(event) => take(event.currentTarget)}
      />
    </LiveContext.Provider>
  );
}

export interface Loaded<T> {
  data?: T;
  error?: string;
  loading: boolean;
  reload: () => void;
}

/** Loads a path, and again when it or `revision` changes. Null waits. */
export function useLoad<T>(path: string | null, revision = 0): Loaded<T> {
  const [settled, setSettled] = useState<{ path: string; data?: T; error?: string }>();
  const [round, setRound] = useState(0);
  const reload = useCallback(() => setRound((value) => value + 1), []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: round and revision start the request again.
  useEffect(() => {
    if (path === null) return;
    const controller = new AbortController();
    request<T>(path, { signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) setSettled({ path, data });
      },
      (cause) => {
        if (!controller.signal.aborted)
          setSettled((now) => ({
            path,
            data: now?.path === path ? now.data : undefined,
            error: cause instanceof Error ? cause.message : unreachable,
          }));
      },
    );
    return () => controller.abort();
  }, [path, round, revision]);

  return {
    data: settled?.path === path ? settled?.data : undefined,
    error: settled?.path === path ? settled?.error : undefined,
    loading: path !== null && settled?.path !== path,
    reload,
  };
}
