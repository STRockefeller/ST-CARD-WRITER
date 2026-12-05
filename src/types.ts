export type Locale = 'zh-TW' | 'en';

export interface CardProject {
  id: string;
  title: string;
  card: CharacterCardV2;
  lorebook: CharacterBook;
  settings: ProjectSettings;
  llmHistory: LLMMessage[];
  reviews: ReviewReport[];
  snapshots: Snapshot[];
  imageDataUrl?: string;
  imageCrop?: { zoom: number; x: number; y: number };
  createdAt: string;
  updatedAt: string;
}

export interface ProjectSettings {
  mvuReferenceNotices?: Array<{ location: string; before: string; after: string; certain: boolean; selected: boolean; key: string; entryId?: number; index?: number }>;
  cardType: 'character' | 'storyteller';
  storytellerUserRole: 'auto' | 'participant' | 'director';
  embedLorebook: boolean;
  includeSystemPromptTokens: boolean;
  includePostHistoryTokens: boolean;
  permanentBudget: number;
  dynamicBudget: number;
  lorebookBudget: number;
  writingStyle: string;
  narrativePerson: string;
  worldview: string;
}

export type ValueTrackerFieldType = 'string' | 'text' | 'number' | 'integer' | 'boolean' | 'enum' | 'multiselect' | 'date' | 'time' | 'counter';

export interface ValueTrackerSchema {
  id: string;
  name: string;
  version: number;
  fields: Array<{
    id: string;
    label: string;
    type: ValueTrackerFieldType;
    default: unknown;
    description: string;
    constraints: Record<string, unknown>;
    prompt: { include: boolean; priority: number };
    automation?: { minDelta?: number; maxDelta?: number; rules: unknown[] };
    retrieval?: { mode: 'always' | 'keyword' | 'regex' | 'recent'; keywords: string[]; regex: string; recentTurns: number };
  }>;
}

export interface CharacterCardV2 {
  spec: 'chara_card_v2';
  spec_version: string;
  data: CardData;
  extensions?: Record<string, unknown>;
}

export interface CardData {
  name: string;
  description: string;
  personality: string;
  scenario: string;
  first_mes: string;
  mes_example: string;
  creator_notes: string;
  system_prompt: string;
  post_history_instructions: string;
  alternate_greetings: string[];
  tags: string[];
  creator: string;
  character_version: string;
  character_book?: CharacterBook;
  extensions?: Record<string, unknown>;
}

export interface CharacterBook {
  name: string;
  description: string;
  scan_depth: number;
  token_budget: number;
  recursive_scanning: boolean;
  entries: LorebookEntry[];
  extensions?: Record<string, unknown>;
}

export interface LorebookEntry {
  id: number;
  keys: string[];
  secondary_keys: string[];
  content: string;
  enabled: boolean;
  insertion_order: number;
  case_sensitive: boolean;
  selective: boolean;
  constant: boolean;
  position: string;
  priority: number;
  comment: string;
  extensions?: Record<string, unknown>;
}

export interface LLMMessage {
  id: string;
  conversationId: string;
  template: string;
  locale: string;
  userInput: string;
  prompt: string;
  response: string;
  createdAt: string;
}

export interface ReviewReport {
  id: string;
  locale: string;
  findings: ReviewItem[];
  createdAt: string;
}

export interface ReviewItem {
  type: string;
  severity: string;
  location: string;
  reason: string;
  suggestion: string;
  patchDraft: string;
}

export interface Snapshot {
  id: string;
  label: string;
  card: CharacterCardV2;
  lorebook: CharacterBook;
  createdAt: string;
}

export interface AppSettings {
  llmProfiles?: Partial<Record<AppSettings['llmProvider'], { apiKey: string; model: string; baseUrl?: string }>>;
  deepseekApiKey?: string;
  deepseekModel?: string;
  llmProvider: 'deepseek' | 'openai' | 'openrouter' | 'anthropic' | 'gemini' | 'custom';
  llmApiKey: string;
  llmModel: string;
  llmBaseUrl?: string;
  uiLocale: Locale;
  promptLocale: Locale;
}

export interface TokenBudget {
  permanent: number;
  dynamic: number;
  lorebook: number;
  total: number;
  permanentBudget: number;
  dynamicBudget: number;
  lorebookBudget: number;
  permanentOver: boolean;
  dynamicOver: boolean;
  lorebookOver: boolean;
}
