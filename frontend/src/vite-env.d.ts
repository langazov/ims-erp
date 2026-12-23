/// <reference types="svelte" />
/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_URL?: string;
  readonly VITE_WS_URL?: string;
  readonly VITE_AUTH_ENABLED?: string;
  /** Comma-separated base URLs of external plugins */
  readonly VITE_EXTERNAL_PLUGINS?: string;
}
