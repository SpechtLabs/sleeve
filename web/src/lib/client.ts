/** What sleeve said went wrong, as a sentence for the person. */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export const unreachable = "sleeve can't be reached. Nothing is lost; try again in a moment.";

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(path, { credentials: "same-origin", cache: "no-store", ...init });
  } catch (cause) {
    if (init.signal?.aborted) throw cause;
    throw new ApiError(0, unreachable);
  }

  const text = await response.text();
  if (response.ok) return (text ? JSON.parse(text) : undefined) as T;
  throw new ApiError(response.status, errorSentence(response.status, text));
}

/** The server's own sentence, or one that at least names the status. */
export function errorSentence(status: number, text: string): string {
  try {
    const { error } = JSON.parse(text);
    if (typeof error === "string" && error) return error;
  } catch {
    // Not JSON: a proxy answered, not sleeve.
  }
  return `sleeve answered with status ${status}. Nothing was changed; try again.`;
}

/** Signs out. The page that follows needs no session. */
export async function signOut(): Promise<void> {
  await send("POST", "/auth/logout");
  window.location.assign("/auth/logout");
}

/** Changes something. */
export function send<T = void>(method: "POST" | "DELETE", path: string, body?: unknown): Promise<T> {
  return request<T>(path, {
    method,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

/** Builds a path with the parameters that have a value. */
export function withParams(path: string, params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [name, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") search.set(name, String(value));
  }
  const text = search.toString();
  return text ? `${path}?${text}` : path;
}
