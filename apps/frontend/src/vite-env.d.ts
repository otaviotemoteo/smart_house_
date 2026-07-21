/// <reference types="vite/client" />

// Typed view of this app's own env vars so `import.meta.env.VITE_*` is not `any`.
// Optional on purpose: the code provides localhost fallbacks when they are unset.
interface ImportMetaEnv {
  readonly VITE_API_URL?: string;
  readonly VITE_WS_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
