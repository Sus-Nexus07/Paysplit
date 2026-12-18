export interface AppEnv {
  apiBaseUrl: string
  supabaseUrl: string
  supabasePublishableKey: string
}

const FORBIDDEN_SECRET_PREFIXES = ['sb_secret_', 'hp_live_sk_', 'hp_test_sk_', 'whsec_']

function readRequiredEnv(name: 'VITE_API_BASE_URL' | 'VITE_SUPABASE_URL' | 'VITE_SUPABASE_PUBLISHABLE_KEY'): string {
  const raw = (import.meta.env[name] as string | undefined)?.trim() ?? ''
  if (!raw) {
    throw new Error(`Missing required environment variable: ${name}`)
  }
  for (const prefix of FORBIDDEN_SECRET_PREFIXES) {
    if (raw.startsWith(prefix)) {
      throw new Error(`Refusing to load secret key in frontend environment variable ${name}`)
    }
  }
  return raw.replace(/\/+$/, '')
}

let cachedEnv: AppEnv | null = null

export function getEnv(): AppEnv {
  if (cachedEnv) return cachedEnv
  cachedEnv = {
    apiBaseUrl: readRequiredEnv('VITE_API_BASE_URL'),
    supabaseUrl: readRequiredEnv('VITE_SUPABASE_URL'),
    supabasePublishableKey: readRequiredEnv('VITE_SUPABASE_PUBLISHABLE_KEY'),
  }
  return cachedEnv
}
