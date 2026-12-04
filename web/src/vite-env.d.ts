/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Base URL for API calls, normally /api. See web/.env.example. */
  readonly VITE_API_BASE_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
