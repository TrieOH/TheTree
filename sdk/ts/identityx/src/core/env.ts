export interface TrieOHEnv {
  PROJECT_ID: string;
  API_KEY: string;
  BASE_URL: string;
}

export function resolveEnv(): TrieOHEnv {
  const isServer = typeof window === "undefined";

  const viteEnv = (
    import.meta as ImportMeta & {
      env?: { VITE_TRIEOH_AUTH_PROJECT_ID?: string };
    }
  ).env;
  const processEnv = typeof process !== "undefined" ? process.env : undefined;

  const resolvedProjectId =
    viteEnv?.VITE_TRIEOH_AUTH_PROJECT_ID ||
    processEnv?.NEXT_PUBLIC_TRIEOH_AUTH_PROJECT_ID ||
    processEnv?.PUBLIC_TRIEOH_AUTH_PROJECT_ID ||
    "";

  const resolvedApiKey = isServer ? processEnv?.TRIEOH_AUTH_API_KEY || "" : "";

  return {
    PROJECT_ID: resolvedProjectId,
    API_KEY: resolvedApiKey,
    BASE_URL: "https://api.trieauth.trieoh.com",
  };
}
let memoizedEnv: TrieOHEnv | null = null;
let overrides: Partial<TrieOHEnv> = {};

/**
 * Configure the SDK manually. This will override any environment variables.
 */
export function configure(config: Partial<TrieOHEnv>) {
  overrides = { ...overrides, ...config };
  memoizedEnv = null; // Reset memoization to apply new config
}

function getEnv(): TrieOHEnv {
  if (!memoizedEnv) {
    const resolved = resolveEnv();
    memoizedEnv = {
      ...resolved,
      ...overrides,
    };
  }
  return memoizedEnv;
}
export const env: TrieOHEnv = {
  get PROJECT_ID() {
    return getEnv().PROJECT_ID;
  },
  get API_KEY() {
    return getEnv().API_KEY;
  },
  get BASE_URL() {
    return getEnv().BASE_URL;
  },
};
