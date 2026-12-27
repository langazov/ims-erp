import { t } from '$lib/i18n';
import { writable, derived, get } from 'svelte/store';
import type { User, TokenPair, AuthState, LoginResponse } from '../api/auth';
import { getCurrentUser, login as loginApi, loginWithAuthy, logout as logoutApi, refreshToken as refreshTokenApi } from '../api/auth';
import { api, ApiError } from '../api';

const initialState: AuthState = {
  user: null,
  tokens: null,
  sessionId: null,
  isAuthenticated: false,
  isLoading: true,
};

function createAuthStore() {
  const { subscribe, set, update } = writable<AuthState>(initialState);

  const STORAGE_KEY = 'auth_state';

  function loadFromStorage(): AuthState {
    if (typeof window === 'undefined') return initialState;

    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (stored) {
        const parsed = JSON.parse(stored);
        return {
          ...initialState,
          ...parsed,
          isLoading: false,
        };
      }
    } catch (e) {
      console.error('Failed to load auth state from storage:', e);
    }
    return { ...initialState, isLoading: false };
  }

  function saveToStorage(state: AuthState): void {
    if (typeof window === 'undefined') return;

    try {
      localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({
          user: state.user,
          tokens: state.tokens,
          sessionId: state.sessionId,
          isAuthenticated: state.isAuthenticated,
        })
      );
    } catch (e) {
      console.error('Failed to save auth state to storage:', e);
    }
  }

  /** Reads the user again, whose permissions may have changed since the last token. */
  async function reloadUser(): Promise<void> {
    const before = get({ subscribe }).user?.id;
    try {
      const user = await getCurrentUser();
      update((state) => {
        if (state.user?.id !== before || user?.id !== before) return state;
        const changed = { ...state, user };
        saveToStorage(changed);
        return changed;
      });
    } catch (e) {
      console.warn('Could not reload the user:', e);
    }
  }

  type SignIn = { success: true; user: User } | { success: false; error: string };

  async function signIn(request: () => Promise<LoginResponse>): Promise<SignIn> {
    update((state) => ({ ...state, isLoading: true }));
    try {
      const response = await request();
      const newState: AuthState = {
        user: response.user,
        tokens: response.tokens,
        sessionId: response.sessionId,
        isAuthenticated: true,
        isLoading: false,
      };
      set(newState);
      saveToStorage(newState);
      api.setAuthToken(response.tokens.accessToken);
      return { success: true, user: response.user };
    } catch (error) {
      update((state) => ({ ...state, isLoading: false }));
      return { success: false, error: error instanceof Error ? error.message : t('Login failed') };
    }
  }

  async function renew(): Promise<boolean> {
    const state = get({ subscribe });
    if (!state.tokens?.refreshToken) return false;

    // Another tab may have renewed the token already
    const stored = loadFromStorage();
    if (stored.tokens && stored.tokens.refreshToken !== state.tokens.refreshToken) {
      set(stored);
      api.setAuthToken(stored.tokens.accessToken);
      return true;
    }

    try {
      const newTokens = await refreshTokenApi(state.tokens.refreshToken);
      update((s) => {
        const newState = {
          ...s,
          tokens: newTokens,
        };
        saveToStorage(newState);
        api.setAuthToken(newTokens.accessToken);
        return newState;
      });
      void reloadUser();
      return true;
    } catch (e) {
      // Stay signed in if only the network failed
      if (e instanceof ApiError && (e.status === 400 || e.status === 401)) {
        set({ ...initialState, isLoading: false });
        api.clearAuthToken();
        localStorage.removeItem(STORAGE_KEY);
      }
      return false;
    }
  }

  return {
    subscribe,

    init: () => {
      const storedState = loadFromStorage();
      set(storedState);

      if (storedState.tokens) {
        api.setAuthToken(storedState.tokens.accessToken);
      }

      return storedState;
    },

    login: (tenantId: string, email: string, password: string) => signIn(() => loginApi(tenantId, { email, password })),

    loginWithAuthy: (code: string, verifier: string) => signIn(() => loginWithAuthy(code, verifier)),

    logout: async () => {
      const state = get({ subscribe });
      if (state.user && state.sessionId) {
        try {
          await logoutApi(state.sessionId);
        } catch (e) {
          console.error('Logout API call failed:', e);
        }
      }

      set({ ...initialState, isLoading: false });
      api.clearAuthToken();
      localStorage.removeItem(STORAGE_KEY);

      if (typeof window !== 'undefined') {
        window.location.assign('/login');
      }
    },

    /** One tab at a time, since a refresh token works once. The others then find the new one in the storage. */
    refreshTokens: async (): Promise<boolean> => (navigator.locks ? await navigator.locks.request('erp-refresh', renew) : renew()),

    clear: () => {
      set({ ...initialState, isLoading: false });
      api.clearAuthToken();
      localStorage.removeItem(STORAGE_KEY);
    },
  };
}

// Create the auth store instance
const auth = createAuthStore();
api.renewToken = () => auth.refreshTokens();

// Derived stores for convenience
const isAuthenticated = derived(auth, ($auth) => $auth.isAuthenticated);
const currentUser = derived(auth, ($auth) => $auth.user);
const authTokens = derived(auth, ($auth) => $auth.tokens);
const authLoading = derived(auth, ($auth) => $auth.isLoading);

export { auth, isAuthenticated, currentUser, authTokens, authLoading };
export type { User, TokenPair, AuthState } from '../api/auth';
