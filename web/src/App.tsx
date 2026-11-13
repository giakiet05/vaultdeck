import { useQuery } from "@tanstack/react-query";
import { getHealth } from "./api";

/**
 * Root component. For Milestone 1 it only shows server/database status;
 * decks, drafts and review screens are added in later milestones.
 */
export function App() {
  const health = useQuery({ queryKey: ["health"], queryFn: () => getHealth(), refetchInterval: 30_000 });

  let status: string;
  if (health.isPending) {
    status = "checking…";
  } else if (health.isError) {
    status = `server unreachable (${health.error.message})`;
  } else if (health.data.status === "ok") {
    status = "server ok · database ok";
  } else {
    status = `server degraded · database ${health.data.database}`;
  }

  return (
    <main className="app">
      <h1>ofs</h1>
      <p className="subtitle">Obsidian Flashcard Server</p>
      <p role="status" className={health.data?.status === "ok" ? "ok" : "warn"}>
        {status}
      </p>
    </main>
  );
}
