'use strict';

var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');
var config = cfg.config;
var debug = logger.debug;
var info = logger.info;
var warn = logger.warn;
var parseSetCookies = sessionStore.parseSetCookies;

function interceptAuthResponse(method, pathname, status, responseHeaders, body, sess) {
  if (status < 200 || status >= 300) {
    return { modified: false, body: body };
  }

  var setCookieRaw = responseHeaders.get('set-cookie');
  var setCookies = parseSetCookies(
    Array.isArray(setCookieRaw) ? setCookieRaw : setCookieRaw ? [setCookieRaw] : undefined
  );

  if (method === 'POST' && (pathname === '/v1/auth/login' || pathname === '/v1/auth/login/tokens')) {
    return interceptLogin(body, setCookies, sess);
  }

  if (method === 'POST' && pathname.includes('/v1/auth/mfa/verify')) {
    return interceptMfaVerify(body, setCookies, sess);
  }

  if (method === 'POST' && pathname === '/v1/auth/refresh') {
    return interceptRefresh(body, sess);
  }

  if (method === 'POST' && pathname === '/v1/auth/organizations/select') {
    return interceptOrgSelect(body, sess);
  }

  if (method === 'POST' && pathname === '/v1/auth/logout') {
    info('Logout intercepted', { userId: sess.userId });
    return { modified: false, body: body };
  }

  return { modified: false, body: body };
}

function interceptLogin(body, setCookies, sess) {
  var parsed;
  try {
    parsed = JSON.parse(body.toString('utf8'));
  } catch {
    warn('Login response is not valid JSON, skipping interception');
    return { modified: false, body: body };
  }

  if (typeof parsed.signing_key === 'string' && parsed.signing_key.length > 0) {
    sess.signingKey = parsed.signing_key;
    info('Captured signing key from login response', { keyLen: parsed.signing_key.length });
  }

  if (typeof parsed.access_token === 'string') sess.accessToken = parsed.access_token;
  if (typeof parsed.refresh_token === 'string') sess.refreshToken = parsed.refresh_token;
  if (typeof parsed.expires_at === 'number') sess.tokenExpiresAt = parsed.expires_at * 1000;

  if (typeof parsed.user_id === 'string') sess.userId = parsed.user_id;
  if (parsed.user && typeof parsed.user.id === 'string') sess.userId = parsed.user.id;

  var orgId = parsed.last_organization_id
    || (parsed.selected_organization && parsed.selected_organization.id)
    || (parsed.organization_id);
  if (typeof orgId === 'string' && orgId.length > 0) {
    sess.organizationId = orgId;
    debug('Captured organization ID from login response', { orgId: orgId });
  }

  var goSessionCookie = setCookies.get('vyz_session') || setCookies.get('session');
  if (goSessionCookie) {
    sess.apiSessionCookie = goSessionCookie;
    debug('Captured Go API session cookie');
  }

  if (config.stripSigningKey && typeof parsed.signing_key === 'string') {
    delete parsed.signing_key;
    var modifiedBody = Buffer.from(JSON.stringify(parsed), 'utf8');
    info('Stripped signing_key from login response (BFF mode)');
    return { modified: true, body: modifiedBody };
  }

  return { modified: false, body: body };
}

function interceptMfaVerify(body, setCookies, sess) {
  var parsed;
  try {
    parsed = JSON.parse(body.toString('utf8'));
  } catch {
    return { modified: false, body: body };
  }

  if (parsed.signing_key && typeof parsed.signing_key === 'string') {
    sess.signingKey = parsed.signing_key;
    info('Captured signing key from MFA verify response');
  }
  if (parsed.access_token && typeof parsed.access_token === 'string') {
    sess.accessToken = parsed.access_token;
  }
  if (parsed.refresh_token && typeof parsed.refresh_token === 'string') {
    sess.refreshToken = parsed.refresh_token;
  }

  var goSessionCookie = setCookies.get('vyz_session') || setCookies.get('session');
  if (goSessionCookie) {
    sess.apiSessionCookie = goSessionCookie;
  }

  if (config.stripSigningKey && typeof parsed.signing_key === 'string') {
    delete parsed.signing_key;
    return { modified: true, body: Buffer.from(JSON.stringify(parsed), 'utf8') };
  }

  return { modified: false, body: body };
}

function interceptRefresh(body, sess) {
  var parsed;
  try {
    parsed = JSON.parse(body.toString('utf8'));
  } catch {
    return { modified: false, body: body };
  }

  if (typeof parsed.access_token === 'string') {
    sess.accessToken = parsed.access_token;
    info('Captured refreshed access token');
  }
  if (typeof parsed.refresh_token === 'string') {
    sess.refreshToken = parsed.refresh_token;
  }
  if (typeof parsed.expires_at === 'number') {
    sess.tokenExpiresAt = parsed.expires_at * 1000;
  }

  return { modified: false, body: body };
}

function interceptOrgSelect(body, sess) {
  var parsed;
  try {
    parsed = JSON.parse(body.toString('utf8'));
  } catch {
    return { modified: false, body: body };
  }

  var orgId = parsed.organization_id || parsed.id;
  if (typeof orgId === 'string') {
    sess.organizationId = orgId;
    info('Captured organization selection', { orgId: orgId });
  }

  return { modified: false, body: body };
}

async function ensureCsrfToken(sess, apiTarget) {
  if (sess.csrfToken) return sess.csrfToken;

  try {
    var headers = {};
    if (sess.apiSessionCookie) {
      headers['Cookie'] = 'vyz_session=' + sess.apiSessionCookie;
    }

    var res = await fetch(apiTarget + '/v1/auth/csrf-token', {
      method: 'GET',
      headers: headers,
    });

    if (!res.ok) {
      warn('CSRF token fetch failed', { status: res.status });
      return null;
    }

    var setCookieArr = [];
    if (typeof res.headers.getSetCookie === 'function') {
      setCookieArr = res.headers.getSetCookie();
    } else {
      var sc = res.headers.get('set-cookie');
      if (sc) setCookieArr = [sc];
    }
    for (var i = 0; i < setCookieArr.length; i++) {
      var cookieMatch = setCookieArr[i].match(/_csrf=([^;]+)/);
      if (cookieMatch) {
        sess.csrfCookie = cookieMatch[1];
        debug('Captured _csrf cookie from CSRF token fetch');
        break;
      }
    }

    var data = await res.json();
    if (data.csrf_token) {
      sess.csrfToken = data.csrf_token;
      debug('Auto-fetched CSRF token');
      return data.csrf_token;
    }
  } catch (err) {
    warn('CSRF token fetch error', { error: String(err) });
  }

  return null;
}

module.exports = { interceptAuthResponse, ensureCsrfToken };
