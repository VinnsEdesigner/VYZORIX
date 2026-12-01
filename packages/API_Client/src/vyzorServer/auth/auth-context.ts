import { setOrganizationContext, setAuthToken, setCSRFToken, setSigningKey, restClient } from "../rest/_shared/rest-client";
import type { MeResult, LoginWithTokensResult, MFAVerifyResult } from "../../domain/auth";

export interface AuthState {
  isAuthenticated: boolean;
  user: MeResult | null;
  organizationId: string | null;
  accessToken: string | null;
  refreshToken: string | null;
  tokenExpiresAt: number | null;
}

type TokenRefreshCallback = (tokens: { accessToken: string; refreshToken: string; expiresAt: number }) => void;

export interface LockoutState {
  isLocked: boolean;
  retryAfter: number;
  lockedUntil: number;
}

type AuthChangeCallback = (state: AuthState) => void;

interface AuthContextState {
  auth: AuthState;
  refreshTimer: ReturnType<typeof setTimeout> | null;
  lockout: LockoutState;
}

const authContextState: AuthContextState = {
  auth: {
    isAuthenticated: false,
    user: null,
    organizationId: null,
    accessToken: null,
    refreshToken: null,
    tokenExpiresAt: null,
  },
  refreshTimer: null,
  lockout: {
    isLocked: false,
    retryAfter: 0,
    lockedUntil: 0,
  },
};

const listeners = new Set<AuthChangeCallback>();
const refreshListeners = new Set<TokenRefreshCallback>();

function notifyListeners(): void {
  listeners.forEach((cb) => cb({ ...authContextState.auth }));
}

function notifyRefreshListeners(tokens: { accessToken: string; refreshToken: string; expiresAt: number }): void {
  refreshListeners.forEach((cb) => cb(tokens));
}

function scheduleTokenRefresh(expiresAt: number): void {
    if (authContextState.refreshTimer) {
    clearTimeout(authContextState.refreshTimer);
  }

    const now = Date.now();
  const refreshTime = (expiresAt * 1000) - 60000;
  if (refreshTime > now) {
    authContextState.refreshTimer = setTimeout(() => {
      refreshTokens().catch(console.error);
    }, refreshTime - now);
  }
}

async function refreshTokens(): Promise<void> {
  const refreshToken = authContextState.auth.refreshToken;
  if (!refreshToken) {
    console.warn('[Auth] No refresh token available');
    return;
  }

  try {
    const response = await restClient.post<{
      access_token: string;
      refresh_token: string;
      expires_at: number;
      session_id: string;
    }>('/v1/auth/refresh', { refresh_token: refreshToken });

        authContextState.auth.accessToken = response.access_token;
    authContextState.auth.refreshToken = response.refresh_token;
    authContextState.auth.tokenExpiresAt = response.expires_at;

    setAuthToken(response.access_token);

        scheduleTokenRefresh(response.expires_at);

        notifyRefreshListeners({
      accessToken: response.access_token ?? null,
      refreshToken: response.refresh_token,
      expiresAt: response.expires_at,
    });

    console.debug('[Auth] Tokens refreshed successfully');
  } catch (error) {
    console.error('[Auth] Token refresh failed:', error);
    authContext.clear();
    throw error;
  }
}

export function isTokenExpired(): boolean {
  if (!authContextState.auth.tokenExpiresAt) return false;
  return Date.now() >= (authContextState.auth.tokenExpiresAt * 1000);
}

export function getTimeUntilExpiry(): number {
  if (!authContextState.auth.tokenExpiresAt) return 0;
  return (authContextState.auth.tokenExpiresAt * 1000) - Date.now();
}

export const authContext = {
    getState(): AuthState {
    return { ...authContextState.auth };
  },

    onChange(callback: AuthChangeCallback): () => void {
    listeners.add(callback);
    return () => listeners.delete(callback);
  },

    onTokenRefresh(callback: TokenRefreshCallback): () => void {
    refreshListeners.add(callback);
    return () => refreshListeners.delete(callback);
  },

    setFromLoginWithTokens(response: LoginWithTokensResult): void {
    authContextState.auth = {
      isAuthenticated: true,
      user: {
        id: response.user_id,
        email: response.email,
        name: response.name,
        mfa_enabled: response.mfa_enabled,
        email_verified: false,
        needs_organization: response.needs_organization,
        organizations: response.organizations || [],
        last_organization_id: response.last_organization_id,
        selected_organization: response.selected_organization,
      },
      // Only the server-selected organisation may become the request context:
      // OrganizationContext resolves the organisation from the session and
      // rejects a header that disagrees with it. last_organization_id is a hint
      // for the picker, not an authority.
      organizationId: response.selected_organization?.id ?? null,
      accessToken: response.access_token ?? null,
      refreshToken: response.refresh_token || null,
      tokenExpiresAt: response.expires_at || null,
    };

    if (authContextState.auth.accessToken) {
      setAuthToken(authContextState.auth.accessToken);
    }
    setOrganizationContext(authContextState.auth.organizationId);
    if (response.signing_key) {
      setSigningKey(response.signing_key);
    }
        if (response.expires_at) {
      scheduleTokenRefresh(response.expires_at);
    }

    notifyListeners();
  },

    setFromMeResponse(me: MeResult): void {
    authContextState.auth.user = me;
    // The session is authoritative: /me reports the organisation the session is
    // scoped to, and last_organization_id is only a picker hint. Adopting the
    // hint here made the client send an X-Organization-ID the guard rejects.
    authContextState.auth.organizationId = me.selected_organization?.id ?? null;
    authContextState.auth.isAuthenticated = true;

    // Always write it, including null: a stale header from the previous
    // session must not survive a /me that reports no selection.
    setOrganizationContext(authContextState.auth.organizationId);

    notifyListeners();
  },

  setFromMfaVerify(response: MFAVerifyResult): void {
    if (!response.success || !response.access_token || !response.refresh_token || !response.user) {
      return;
    }
    const op = response.user;
    authContextState.auth = {
      isAuthenticated: true,
      user: {
        id: op.id,
        email: op.email,
        name: op.name,

        mfa_enabled: op.mfa_enabled,
        email_verified: true,
        needs_organization: false,
        organizations: [],
      },
      organizationId: null,
      accessToken: response.access_token ?? null,
      refreshToken: response.refresh_token,
      tokenExpiresAt: response.expires_at ?? null,
    };

    setAuthToken(response.access_token);
    if (response.signing_key) {
      setSigningKey(response.signing_key);
    }
    if (response.expires_at) {
      scheduleTokenRefresh(response.expires_at);
    }

    notifyListeners();
  },

    setAccessToken(token: string | null): void {
    authContextState.auth.accessToken = token;
    setAuthToken(token);
    notifyListeners();
  },

    setOrganization(orgId: string | null): void {
    authContextState.auth.organizationId = orgId;
    setOrganizationContext(orgId);
    notifyListeners();
  },

    async refreshTokens(): Promise<void> {
    await refreshTokens();
  },

    setLockout(state: LockoutState): void {
    authContextState.lockout = state;
  },

    getLockoutState(): LockoutState {
    return { ...authContextState.lockout };
  },

    clear(): void {
    authContextState.auth = {
      isAuthenticated: false,
      user: null,
      organizationId: null,
      accessToken: null,
      refreshToken: null,
      tokenExpiresAt: null,
    };
    authContextState.lockout = { isLocked: false, retryAfter: 0, lockedUntil: 0 };

    if (authContextState.refreshTimer) {
      clearTimeout(authContextState.refreshTimer);
      authContextState.refreshTimer = null;
    }

    setAuthToken(null);
    setCSRFToken(null);
    setSigningKey(null);
    setOrganizationContext(null);
    notifyListeners();
  },
};

export function getCurrentOrganizationId(): string | null {
  return authContextState.auth.organizationId;
}

export function isAuthenticated(): boolean {
  return authContextState.auth.isAuthenticated;
}

export function isAccountLocked(): boolean {
  if (!authContextState.lockout.isLocked) return false;
    if (Date.now() >= authContextState.lockout.lockedUntil) {
    authContextState.lockout.isLocked = false;
    return false;
  }
  return true;
}
