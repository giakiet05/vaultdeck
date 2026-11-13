import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "./App";

/** Renders App with a fresh, retry-free query client. */
function renderApp() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <App />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("App", () => {
  it("shows healthy status", async () => {
    vi.stubGlobal("fetch", async () => new Response('{"status":"ok","database":"ok"}', { status: 200 }));
    renderApp();
    expect(await screen.findByText("server ok · database ok")).toBeTruthy();
  });

  it("shows degraded status when the database is down", async () => {
    vi.stubGlobal(
      "fetch",
      async () => new Response('{"status":"degraded","database":"unreachable"}', { status: 503 }),
    );
    renderApp();
    expect(await screen.findByText("server degraded · database unreachable")).toBeTruthy();
  });
});
