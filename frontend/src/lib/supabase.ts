import { createClient, type SupabaseClient } from '@supabase/supabase-js'
import { getEnv } from '../config/env'

let cachedClient: SupabaseClient | null = null

export function getSupabaseClient(): SupabaseClient {
  if (cachedClient) return cachedClient
  const { supabaseUrl, supabasePublishableKey } = getEnv()
  cachedClient = createClient(supabaseUrl, supabasePublishableKey, {
    auth: {
      autoRefreshToken: true,
      persistSession: true,
      detectSessionInUrl: true,
    },
  })
  return cachedClient
}
