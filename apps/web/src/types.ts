/** Card kinds supported by the server. */
export type CardType = "basic" | "cloze" | "mcq" | "reversed" | "challenge";

/** Lifecycle status of a card. */
export type CardStatus = "draft" | "active" | "stale" | "archived";

/** Per-deck option overrides; missing fields inherit the global settings. */
export interface DeckOverrides {
  card_types?: Partial<Record<CardType, number>>;
  difficulty?: "recall" | "understanding" | "application";
  density?: "low" | "medium" | "high";
  max_cards_per_note?: number;
  language?: "source" | "en" | "vi";
  variation?: boolean;
  answer_length?: "short" | "detailed";
  custom_instructions?: string;
  include_code?: boolean;
  auto_tags?: boolean;
  new_per_day?: number;
  reviews_per_day?: number;
}

/** Global generation options. */
export interface GenerationOptions {
  card_types: Partial<Record<CardType, number>>;
  difficulty: "recall" | "understanding" | "application";
  density: "low" | "medium" | "high";
  max_cards_per_note: number;
  language: "source" | "en" | "vi";
  variation: boolean;
  answer_length: "short" | "detailed";
  custom_instructions: string;
  include_code: boolean;
  auto_tags: boolean;
}

/** Global settings document. */
export interface Settings {
  generation: GenerationOptions;
  review: { new_per_day: number; reviews_per_day: number };
  desired_retention: number;
  max_interval_days: number;
  timezone: string;
  day_rollover_hour: number;
  excludes: string[];
  max_note_bytes: number;
  llm_model: string;
}

/** Deck with counts. */
export interface Deck {
  id: string;
  name: string;
  description: string;
  options: DeckOverrides;
  needs_sync: boolean;
  /** Created by the development mock-data tool. */
  is_mock: boolean;
  created_at: string;
  updated_at: string;
  counts: {
    notes: number;
    drafts: number;
    active: number;
    stale: number;
    new: number;
    due_now: number;
    pending_notes: number;
    /** Reviewable cards with an interval of at least 21 days. */
    mature: number;
  };
}

/** A note/folder selected for a deck. */
export interface Source {
  id: string;
  deck_id: string;
  deck_name: string;
  vault_id: string;
  vault_name: string;
  path: string;
  kind: "file" | "folder";
  exclude: string[];
  created_at: string;
}

/** A note inside a deck. */
export interface DeckNote {
  id: string;
  vault_name: string;
  path: string;
  status: "new" | "changed" | "unchanged" | "deleted";
  size: number;
  updated_at: string;
  deleted_at: string | null;
  cards: number;
  /** IDs of the deck sources selecting this note; empty when no source covers it anymore. */
  source_ids: string[];
}

/** FSRS schedule of a card. */
export interface Schedule {
  state: number;
  due: string;
  stability: number;
  difficulty: number;
  reps: number;
  lapses: number;
  last_review: string | null;
}

/** Type-specific card data. */
export interface CardData {
  options?: string[];
  answer_index?: number;
  variations?: string[];
  reversed?: boolean;
  /** Key points a challenge answer must cover (challenge only). */
  rubric?: string[];
}

/** A flashcard. */
export interface Card {
  id: string;
  deck_id: string;
  note_id: string | null;
  note_path: string | null;
  vault_name: string | null;
  pair_id: string | null;
  type: CardType;
  front: string;
  back: string;
  data: CardData;
  tags: string[];
  status: CardStatus;
  schedule: Schedule;
  created_at: string;
  updated_at: string;
}

/** Editable card fields. */
export interface CardInput {
  type: CardType;
  front: string;
  back: string;
  data: CardData;
  tags: string[];
}

/** A generation job. */
export interface Job {
  id: string;
  deck_id: string;
  status: "queued" | "running" | "done" | "failed";
  notes_total: number;
  notes_done: number;
  cards_created: number;
  tokens_in: number;
  tokens_out: number;
  error: string | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

/** Rating buttons: 1 Again, 2 Hard, 3 Good, 4 Easy. */
export type Rating = 1 | 2 | 3 | 4;

/** Review session mode: every card, flashcards only (no LLM), or challenges only. */
export type ReviewMode = "all" | "quick" | "deep";

/** Grader verdict on one rubric point. */
export type Verdict = "covered" | "partial" | "missed";

/** Response of POST /api/review/{id}/grade. */
export interface Grade {
  points: { point: string; verdict: Verdict; comment: string }[];
  misconceptions: string[];
  feedback: string;
  suggested_rating: Rating;
  usage: { input_tokens: number; output_tokens: number };
}

/** Response of GET /api/review/next. */
export interface NextCard {
  card: Card | null;
  front: string;
  intervals: Partial<Record<Rating, string>>;
  remaining: { new: number; review: number; learning: number };
  next_due_at: string | null;
}

/** A count per local date. */
export interface DayCount {
  date: string;
  count: number;
}

/** Ratings given on one local date. */
export interface DayRatings {
  date: string;
  again: number;
  hard: number;
  good: number;
  easy: number;
}

/** Recall rate of mature-card reviews in one week (week = date of its Monday). */
export interface WeekRetention {
  week: string;
  reviews: number;
  rate: number;
}

/** Reviewable cards by learning stage. */
export interface Maturity {
  new: number;
  learning: number;
  young: number;
  mature: number;
  /** Cards that reached a 21+ day interval during the last 7 days. */
  matured_week: number;
}

/** Response of GET /api/stats. */
export interface Stats {
  /** Current review day (YYYY-MM-DD, after the rollover hour). */
  today: string;
  due_now: number;
  new_available: number;
  reviewed_today: number;
  /** Today's queue after daily limits. */
  remaining_today: { new: number; review: number; learning: number };
  streak_days: number;
  best_streak: number;
  retention_30d: number | null;
  target_retention: number;
  active_cards: number;
  drafts: number;
  /** Expected number of cards recalled if asked right now. */
  memory_bank: number;
  maturity: Maturity;
  /** One entry per day for the next 14 days, starting today. */
  forecast: DayCount[];
  /** Days of the last year with at least one review. */
  history: DayCount[];
  /** One entry per day for the last 30 days, ending today. */
  ratings_by_day: DayRatings[];
  /** Last 12 weeks that had mature reviews. */
  retention_weekly: WeekRetention[];
}

/** Client token metadata. */
export interface Token {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
}

/** Counts of development mock data (GET/POST/DELETE /api/dev/mock). */
export interface MockSummary {
  decks: number;
  cards: number;
  reviews: number;
}

/** Account-owned logical vault summary returned by GET /api/vaults. */
export interface VaultSummary {
  id: string;
  name: string;
  notes: number;
  last_seen_at: string;
  decks: { id: string; name: string }[];
}

/** Synced note inside a vault returned by GET /api/vaults/{id}/notes. */
export interface VaultNote {
  id: string;
  path: string;
  size: number;
  status: "new" | "changed" | "unchanged";
  updated_at: string;
  deck_ids: string[];
}
