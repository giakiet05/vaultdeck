/** A pending change to send to the server. Content is read at send time, not stored. */
export type Op =
  | { kind: "upsert"; path: string }
  | { kind: "delete"; path: string }
  | { kind: "rename"; path: string; oldPath: string };

/**
 * Ordered, coalescing queue of pending operations.
 * Coalescing keeps the queue small while preserving meaning:
 * - a new upsert/delete of a path replaces earlier upserts/deletes of that path;
 * - renames are never dropped (they keep card history on the server).
 */
export class OpQueue {
  private ops: Op[];

  /** @param initial ops restored from persisted plugin data. */
  constructor(initial: readonly Op[] = []) {
    this.ops = [...initial];
  }

  /** Number of pending ops. */
  get size(): number {
    return this.ops.length;
  }

  /** Copy of the pending ops, for persistence. */
  snapshot(): Op[] {
    return [...this.ops];
  }

  /** Oldest pending op, if any. */
  peek(): Op | undefined {
    return this.ops[0];
  }

  /** Removes the oldest op (after it was handled). */
  shift(): void {
    this.ops.shift();
  }

  /**
   * Adds an op, dropping earlier upserts/deletes of the same path it supersedes.
   *
   * @param op the operation.
   */
  push(op: Op): void {
    if (op.kind !== "rename") {
      this.ops = this.ops.filter((o) => o.kind === "rename" || o.path !== op.path);
    }
    this.ops.push(op);
  }
}
