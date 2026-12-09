import { create } from 'zustand'
import { authApi, setCsrfToken, setUnauthorizedHandler, type MeResponse, type User } from '@/lib/api'

interface AuthState {
  status: 'loading' | 'authed' | 'anon'
  user: User | null
  capabilities: { terminal: boolean; chown: boolean }
  server: { version: string; hostname: string } | null
  restore: () => Promise<void>
  setFromMe: (me: MeResponse) => void
  logout: () => Promise<void>
}

export const useAuthStore = create<AuthState>((set) => {
  setUnauthorizedHandler(() => {
    set({ status: 'anon', user: null })
  })
  return {
    status: 'loading',
    user: null,
    capabilities: { terminal: false, chown: false },
    server: null,
    setFromMe: (me) => {
      setCsrfToken(me.csrf)
      set({ status: 'authed', user: me.user, capabilities: me.capabilities, server: me.server })
    },
    restore: async () => {
      try {
        const me = await authApi.me()
        setCsrfToken(me.csrf)
        set({ status: 'authed', user: me.user, capabilities: me.capabilities, server: me.server })
      } catch {
        set({ status: 'anon', user: null })
      }
    },
    logout: async () => {
      try {
        await authApi.logout()
      } finally {
        set({ status: 'anon', user: null })
      }
    },
  }
})
