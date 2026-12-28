// Runs the page on port 4200 with the mock API behind it on port 4201.
// With SLEEVE_API set, the page talks to that sleeve instead and no mock starts.
import { spawn } from "node:child_process";
import { startMock } from "./server.ts";

const mockPort = 4201;
const real = process.env.SLEEVE_API;

function startNext() {
  const next = spawn("next", ["dev", "--port", "4200", "--hostname", "127.0.0.1"], {
    stdio: "inherit",
    env: { ...process.env, NEXT_TELEMETRY_DISABLED: "1", SLEEVE_API: real ?? `http://127.0.0.1:${mockPort}` },
  });
  next.on("exit", (code) => process.exit(code ?? 0));
  for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"] as const) process.on(signal, () => next.kill(signal));
}

if (real) startNext();
else {
  const server = startMock(mockPort);
  server.on("error", (cause) => {
    console.error(`The mock API can't use port ${mockPort}: ${cause.message}`);
    console.error("Stop the other program on that port, such as an earlier dev server.");
    process.exit(1);
  });
  server.on("listening", startNext);
}
