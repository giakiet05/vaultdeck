import {
  App,
  Menu,
  Notice,
  Plugin,
  PluginSettingTab,
  Setting,
  SuggestModal,
  TAbstractFile,
  TFile,
  TFolder,
  requestUrl,
} from "obsidian";
import { VaultDeckApi, VaultDeckApiError, type DeckSummary, type HttpPort } from "./core/api";
import { SyncEngine, type Status } from "./core/engine";
import type { Op } from "./core/queue";

/** Persisted plugin data (data.json). */
interface PluginData {
  serverUrl: string;
  token: string;
  /** Identifies this vault on the server; copy it to other devices that open the same vault. */
  vaultKey: string;
  debounceMs: number;
  queue: Op[];
}

const DEFAULTS: PluginData = { serverUrl: "", token: "", vaultKey: "", debounceMs: 2000, queue: [] };

/** How often tracking rules are refreshed, in case sources changed in the web UI. */
const RULES_REFRESH_MS = 10 * 60 * 1000;

/** HttpPort backed by Obsidian's requestUrl (no CORS, works on mobile). */
const obsidianHttp: HttpPort = {
  async request(req) {
    const res = await requestUrl({
      url: req.url,
      method: req.method,
      headers: req.headers,
      body: req.body,
      contentType: "application/json",
      throw: false,
    });
    return { status: res.status, text: res.text };
  },
};

/** Obsidian plugin that keeps the VaultDeck server's copy of selected notes up to date. */
export default class OfsPlugin extends Plugin {
  data: PluginData = { ...DEFAULTS };
  api!: VaultDeckApi;
  engine!: SyncEngine;
  private statusEl!: HTMLElement;

  /** Loads settings, wires vault events and starts the initial reconcile. */
  async onload(): Promise<void> {
    await this.loadPluginData();
    this.api = new VaultDeckApi(obsidianHttp, () => ({
      serverUrl: this.data.serverUrl,
      token: this.data.token,
      vaultKey: this.data.vaultKey,
      vaultName: this.app.vault.getName(),
    }));
    this.engine = new SyncEngine(
      this.api,
      {
        listMarkdown: () => this.app.vault.getMarkdownFiles().map((f) => f.path),
        read: async (path) => {
          const f = this.app.vault.getAbstractFileByPath(path);
          return f instanceof TFile ? this.app.vault.read(f) : null;
        },
      },
      { save: async (ops) => this.savePluginData({ queue: ops }) },
      { setTimeout: (fn, ms) => window.setTimeout(fn, ms), clearTimeout: (h) => window.clearTimeout(h as number) },
      {
        info: (m, c) => console.info(m, c ?? {}),
        warn: (m, c) => console.warn(m, c ?? {}),
        error: (m, c) => console.error(m, c ?? {}),
      },
      { debounceMs: this.data.debounceMs, baseBackoffMs: 5000, maxBackoffMs: 5 * 60 * 1000 },
      this.data.queue,
      (s) => this.renderStatus(s),
      () => this.isConfigured(),
    );

    this.statusEl = this.addStatusBarItem();
    this.statusEl.addClass("mod-clickable");
    this.statusEl.addEventListener("click", () => void this.resync(true));
    this.renderStatus(this.engine.status());

    this.addSettingTab(new OfsSettingTab(this.app, this));
    this.registerMenus();
    this.registerCommands();

    // Vault events fire "create" for every file while loading; wait for layout-ready.
    this.app.workspace.onLayoutReady(() => {
      this.registerEvent(this.app.vault.on("create", (f) => this.isNote(f) && this.engine.onModify(f.path)));
      this.registerEvent(this.app.vault.on("modify", (f) => this.isNote(f) && this.engine.onModify(f.path)));
      this.registerEvent(this.app.vault.on("delete", (f) => this.isNote(f) && this.engine.onDelete(f.path)));
      this.registerEvent(
        this.app.vault.on("rename", (f, oldPath) => {
          if (f instanceof TFile) this.engine.onRename(f.path, oldPath);
        }),
      );
      void this.resync(false);
      this.registerInterval(window.setInterval(() => void this.refreshRulesQuietly(), RULES_REFRESH_MS));
    });
  }

  /** Stops timers. */
  onunload(): void {
    this.engine?.dispose();
  }

  /** True for Markdown files. */
  private isNote(f: TAbstractFile): f is TFile {
    return f instanceof TFile && f.extension === "md";
  }

  /** True when the server URL and token are set. */
  isConfigured(): boolean {
    return this.data.serverUrl.trim() !== "" && this.data.token.trim() !== "";
  }

  /** Loads data.json, generating the vault key on first run. */
  private async loadPluginData(): Promise<void> {
    const raw = (await this.loadData()) as Partial<PluginData> | null;
    this.data = { ...DEFAULTS, ...(raw ?? {}) };
    if (!this.data.vaultKey) {
      this.data.vaultKey = crypto.randomUUID();
      await this.saveData(this.data);
    }
  }

  /**
   * Merges a patch into the persisted data.
   *
   * @param patch fields to change.
   */
  async savePluginData(patch: Partial<PluginData>): Promise<void> {
    this.data = { ...this.data, ...patch };
    await this.saveData(this.data);
  }

  /**
   * Runs a full reconcile.
   *
   * @param verbose show a notice with the outcome.
   */
  async resync(verbose: boolean): Promise<void> {
    if (!this.isConfigured()) {
      if (verbose) new Notice("vaultdeck: set the server URL and token in the plugin settings first.");
      return;
    }
    try {
      const n = await this.engine.reconcile();
      if (verbose) new Notice(n > 0 ? `vaultdeck: uploading ${n} note(s).` : "vaultdeck: everything is in sync.");
    } catch (err) {
      if (verbose) new Notice(`vaultdeck: sync failed: ${errorMessage(err)}`);
    }
  }

  /** Refreshes rules without user-visible errors. */
  private async refreshRulesQuietly(): Promise<void> {
    if (!this.isConfigured()) return;
    try {
      await this.engine.refreshRules();
    } catch (err) {
      console.warn("vaultdeck: failed to refresh tracking rules", { error: errorMessage(err) });
    }
  }

  /** Renders the status bar text. */
  private renderStatus(s: Status): void {
    if (!this.statusEl) return;
    const text: Record<Status["state"], string> = {
      unconfigured: "vaultdeck: not configured",
      synced: "vaultdeck: synced",
      pending: `vaultdeck: ${"count" in s ? s.count : 0} pending`,
      offline: `vaultdeck: offline (${"count" in s ? s.count : 0} pending)`,
      error: "vaultdeck: error",
    };
    this.statusEl.setText(text[s.state]);
    this.statusEl.setAttr("aria-label", "error" in s ? s.error : "Click to resync with VaultDeck");
  }

  /** Adds "Add to VaultDeck deck…" to file and folder context menus. */
  private registerMenus(): void {
    this.registerEvent(
      this.app.workspace.on("file-menu", (menu: Menu, file: TAbstractFile) => {
        const target = sourceTarget(file);
        if (!target) return;
        menu.addItem((item) =>
          item
            .setTitle(target.kind === "folder" ? "Add folder to VaultDeck deck…" : "Add note to VaultDeck deck…")
            .setIcon("layers")
            .onClick(() => this.pickDeckAndAdd(target.path, target.kind)),
        );
      }),
    );
  }

  /** Registers command-palette commands. */
  private registerCommands(): void {
    this.addCommand({
      id: "add-current-note",
      name: "Add current note to deck",
      checkCallback: (checking) => {
        const f = this.app.workspace.getActiveFile();
        if (!f || f.extension !== "md") return false;
        if (!checking) this.pickDeckAndAdd(f.path, "file");
        return true;
      },
    });
    this.addCommand({
      id: "resync",
      name: "Resync with server",
      callback: () => void this.resync(true),
    });
  }

  /**
   * Opens the deck picker, adds the source and uploads matching notes.
   *
   * @param path vault-relative path ("" = whole vault).
   * @param kind file or folder.
   */
  pickDeckAndAdd(path: string, kind: "file" | "folder"): void {
    if (!this.isConfigured()) {
      new Notice("vaultdeck: set the server URL and token in the plugin settings first.");
      return;
    }
    void (async () => {
      let decks: DeckSummary[];
      try {
        decks = await this.api.decks();
      } catch (err) {
        new Notice(`vaultdeck: cannot load decks: ${errorMessage(err)}`);
        return;
      }
      new DeckModal(this.app, decks, async (choice) => {
        try {
          const deck = "create" in choice ? await this.api.createDeck(choice.create) : choice;
          await this.api.addSource(deck.id, path, kind);
          const n = await this.engine.reconcile();
          new Notice(`vaultdeck: added ${path || "whole vault"} to "${deck.name}" (${n} note(s) uploading).`);
        } catch (err) {
          new Notice(`vaultdeck: ${errorMessage(err)}`);
        }
      }).open();
    })();
  }
}

/** Maps a file explorer item to a source, or null if it can't be one. */
function sourceTarget(f: TAbstractFile): { path: string; kind: "file" | "folder" } | null {
  if (f instanceof TFolder) return { path: f.isRoot() ? "" : f.path, kind: "folder" };
  if (f instanceof TFile && f.extension === "md") return { path: f.path, kind: "file" };
  return null;
}

/** Human-readable error text. */
function errorMessage(err: unknown): string {
  if (err instanceof VaultDeckApiError) return err.message;
  return err instanceof Error ? err.message : String(err);
}

/** Picker item: an existing deck or a request to create one. */
type DeckChoice = DeckSummary | { create: string };

/** Fuzzy deck picker; typing a new name offers to create that deck. */
class DeckModal extends SuggestModal<DeckChoice> {
  /**
   * @param app Obsidian app.
   * @param decks existing decks.
   * @param onPick called with the chosen deck or a create request.
   */
  constructor(
    app: App,
    private readonly decks: DeckSummary[],
    private readonly onPick: (c: DeckChoice) => Promise<void>,
  ) {
    super(app);
    this.setPlaceholder("Choose a deck, or type a new deck name");
  }

  /** Filters decks and appends a "create" option for unknown names. */
  getSuggestions(query: string): DeckChoice[] {
    const q = query.trim().toLowerCase();
    const found: DeckChoice[] = this.decks.filter((d) => d.name.toLowerCase().includes(q));
    if (q && !this.decks.some((d) => d.name.toLowerCase() === q)) found.push({ create: query.trim() });
    return found;
  }

  /** Renders one suggestion. */
  renderSuggestion(c: DeckChoice, el: HTMLElement): void {
    el.setText("create" in c ? `Create deck "${c.create}"` : c.name);
  }

  /** Handles the selection. */
  onChooseSuggestion(c: DeckChoice): void {
    void this.onPick(c);
  }
}

/** Settings UI. */
class OfsSettingTab extends PluginSettingTab {
  /**
   * @param app Obsidian app.
   * @param plugin owning plugin.
   */
  constructor(
    app: App,
    private readonly plugin: OfsPlugin,
  ) {
    super(app, plugin);
  }

  /** Renders the settings. */
  display(): void {
    const { containerEl } = this;
    containerEl.empty();
    const p = this.plugin;

    new Setting(containerEl)
      .setName("Server URL")
      .setDesc("Where VaultDeck runs, e.g. http://homeserver:8080 (LAN or Tailscale).")
      .addText((t) =>
        t
          .setPlaceholder("http://homeserver:8080")
          .setValue(p.data.serverUrl)
          .onChange(async (v) => p.savePluginData({ serverUrl: v.trim() })),
      );

    new Setting(containerEl)
      .setName("Token")
      .setDesc("Create one in the VaultDeck web UI under Settings → Tokens.")
      .addText((t) => {
        t.inputEl.type = "password";
        t.setPlaceholder("vd_…")
          .setValue(p.data.token)
          .onChange(async (v) => p.savePluginData({ token: v.trim() }));
      });

    new Setting(containerEl)
      .setName("Vault key")
      .setDesc("Identifies this vault on the server. Use the same key on every device that opens this vault.")
      .addText((t) =>
        t.setValue(p.data.vaultKey).onChange(async (v) => {
          const key = v.trim();
          if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(key)) {
            await p.savePluginData({ vaultKey: key.toLowerCase() });
          }
        }),
      );

    new Setting(containerEl)
      .setName("Upload delay")
      .setDesc("Seconds to wait after the last edit before uploading a note.")
      .addSlider((s) =>
        s
          .setLimits(1, 30, 1)
          .setValue(p.data.debounceMs / 1000)
          .setDynamicTooltip()
          .onChange(async (v) => p.savePluginData({ debounceMs: v * 1000 })),
      );

    new Setting(containerEl)
      .setName("Test connection and resync")
      .setDesc("Fetches the tracking rules and uploads anything the server is missing.")
      .addButton((b) => b.setButtonText("Resync").onClick(() => void p.resync(true)));

    const rules = p.engine.currentRules();
    if (rules.length > 0) {
      containerEl.createEl("h3", { text: "Tracked in this vault" });
      const ul = containerEl.createEl("ul");
      for (const r of rules) {
        ul.createEl("li", { text: `${r.deck_name}: ${r.path || "(whole vault)"} [${r.kind}]` });
      }
    }
  }
}
