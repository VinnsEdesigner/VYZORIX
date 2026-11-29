'use strict';

const path = require('node:path');

function envStr(name, fallback) {
  const v = process.env[name];
  return v && v.length > 0 ? v : fallback;
}

function envInt(name, fallback) {
  const raw = process.env[name];
  if (!raw) return fallback;
  const n = parseInt(raw, 10);
  return Number.isNaN(n) ? fallback : n;
}

function envBool(name, fallback) {
  const raw = process.env[name];
  if (raw === undefined) return fallback;
  return raw === 'true' || raw === '1' || raw === 'yes';
}

const mode = process.env.NODE_ENV === 'production' ? 'production' : 'development';

const WEB_APP_DIR = envStr(
  'WEB_APP_DIR',
  path.resolve(__dirname, '..', 'VyzoriX_web'),
);

const config = {
  port: envInt('PROXY_PORT', 3001),
  apiTarget: envStr('API_TARGET', 'http://localhost:3000'),
  webAppDir: WEB_APP_DIR,
  webStaticDir: path.join(WEB_APP_DIR, 'dist', 'client'),
  mode: mode,
  verbose: envBool('PROXY_VERBOSE', true),
  signRequests: envBool('PROXY_SIGN', true),
  stripSigningKey: envBool('PROXY_STRIP_SIGNING_KEY', true),
  sessionCookieName: '_vyz_proxy_sid',
  sessionTtlMs: envInt('PROXY_SESSION_TTL_MS', 24 * 60 * 60 * 1000),

  sessionFile: envStr('PROXY_SESSION_FILE', path.resolve(__dirname, '.sessions', 'proxy-sessions.json')),
};

const API_PATH_PREFIXES = ['/v1/', '/api/', '/health', '/healthz', '/bin/', '/avatars/'];

function isGraphQLPath(pathname) {

  return /^\/[^/]+\/graphql(\/(batch|ws))?$/.test(pathname);
}

function shouldProxyToApi(pathname) {
  if (API_PATH_PREFIXES.some(function (p) { return pathname.startsWith(p); })) return true;
  return isGraphQLPath(pathname);
}

const AUTH_ENDPOINT_PATTERNS = [
  '/v1/auth/login',
  '/v1/auth/refresh',
  '/v1/auth/csrf-token',
  '/v1/auth/register',
  '/v1/auth/mfa',
];

const AUTH_INTERCEPT_PATTERNS = [
  '/v1/auth/login',
  '/v1/auth/refresh',
  '/v1/auth/csrf-token',
  '/v1/auth/register',
  '/v1/auth/mfa',
  '/v1/auth/organizations/select',
  '/v1/auth/logout',
];

function isAuthEndpoint(pathname) {
  return AUTH_ENDPOINT_PATTERNS.some(function (p) { return pathname.includes(p); });
}

function isAuthInterceptEndpoint(pathname) {
  return AUTH_INTERCEPT_PATTERNS.some(function (p) { return pathname.includes(p); });
}

function isStateChanging(method) {
  return ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method.toUpperCase());
}

module.exports = {
  config,
  shouldProxyToApi,
  isGraphQLPath,
  isAuthEndpoint,
  isAuthInterceptEndpoint,
  isStateChanging,
  API_PATH_PREFIXES,
  AUTH_ENDPOINT_PATTERNS,
  AUTH_INTERCEPT_PATTERNS,
};
