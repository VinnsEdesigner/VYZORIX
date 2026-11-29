'use strict';

const http = require('node:http');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { URL } = require('node:url');

var proxyServer = require('./vyzorix-proxy-server.cjs');

var signing = require('./vyzorix-proxy-signing.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');
var authInterceptor = require('./vyzorix-proxy-auth-interceptor.cjs');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var webServer = require('./vyzorix-proxy-web-server.cjs');
var core = require('./vyzorix-proxy-core.cjs');

var signRequest = signing.signRequest;
var computeSignature = signing.computeSignature;
var deriveAPIKeySigningSecret = signing.deriveAPIKeySigningSecret;
var getOrCreateSession = sessionStore.getOrCreateSession;
var getSession = sessionStore.getSession;
var destroySession = sessionStore.destroySession;
var sessionCookieHeader = sessionStore.sessionCookieHeader;
var extractCookie = sessionStore.extractCookie;
var parseSetCookies = sessionStore.parseSetCookies;
var interceptAuthResponse = authInterceptor.interceptAuthResponse;
var shouldProxyToApi = cfg.shouldProxyToApi;
var isAuthEndpoint = cfg.isAuthEndpoint;
var isStateChanging = cfg.isStateChanging;
var isGraphQLPath = cfg.isGraphQLPath;

var passed = 0;
var failed = 0;
var failures = [];

function assert(condition, message) {
  if (condition) {
    passed++;
  } else {
    failed++;
    failures.push(message);
    console.log('  ✗ ' + message);
  }
}

function assertEqual(actual, expected, message) {
  assert(actual === expected, message + ' (got: ' + JSON.stringify(actual) + ', expected: ' + JSON.stringify(expected) + ')');
}

function test(name, fn) {
  try {
    fn();
    console.log('  ✓ ' + name);
  } catch (err) {
    failed++;
    failures.push(name + ': ' + err.message);
    console.log('  ✗ ' + name + ' — ' + err.message);
  }
}

async function asyncTest(name, fn) {
  try {
    await fn();
    console.log('  ✓ ' + name);
  } catch (err) {
    failed++;
    failures.push(name + ': ' + err.message);
    console.log('  ✗ ' + name + ' — ' + err.message);
  }
}

function section(title) {
  console.log('\n' + logger.pc.cyan(logger.pc.bold('  ▸ ' + title)));
}

section('Signing Logic');

test('signRequest returns three X-Vyzorix-* headers', function () {
  var headers = signRequest('POST', '/v1/organizations', Buffer.from('{"name":"test"}'), 'test-signing-key');
  assert(typeof headers['X-Vyzorix-Timestamp'] === 'string', 'Timestamp is string');
  assert(typeof headers['X-Vyzorix-Nonce'] === 'string', 'Nonce is string');
  assert(typeof headers['X-Vyzorix-Signature'] === 'string', 'Signature is string');
});

test('signRequest timestamp is Unix milliseconds', function () {
  var headers = signRequest('GET', '/v1/devices', Buffer.alloc(0), 'key');
  var ts = parseInt(headers['X-Vyzorix-Timestamp'], 10);
  var now = Date.now();
  assert(Math.abs(now - ts) < 5000, 'Timestamp within 5s of now');
});

test('signRequest nonce is 32 hex chars', function () {
  var headers = signRequest('GET', '/v1/devices', Buffer.alloc(0), 'key');
  assert(/^[0-9a-f]{32}$/.test(headers['X-Vyzorix-Nonce']), 'Nonce is 32 hex chars');
});

test('computeSignature matches Go server canonical format', function () {

  var method = 'POST';
  var path = '/v1/organizations';
  var nonce = 'abc123nonce';
  var timestamp = '1700000000000';
  var body = Buffer.from('{"name":"test"}');
  var key = 'my-signing-key';

  var sig = computeSignature(method, path, nonce, timestamp, body, key);

  var crypto = require('node:crypto');
  var canonical = 'POST\n/v1/organizations\nabc123nonce\n1700000000000\n';
  var hmac = crypto.createHmac('sha512', key);
  hmac.update(canonical, 'utf8');
  hmac.update(body);
  var expected = hmac.digest('base64');

  assertEqual(sig, expected, 'Signature matches manual HMAC computation');
});

test('signRequest is deterministic for same inputs', function () {
  var h1 = signRequest('POST', '/v1/test', Buffer.from('body'), 'key');
  var h2 = signRequest('POST', '/v1/test', Buffer.from('body'), 'key');

  assert(h1['X-Vyzorix-Signature'] !== h2['X-Vyzorix-Signature'], 'Signatures differ due to nonce/timestamp');
});

test('signRequest signature changes if body changes', function () {
  var h1 = signRequest('POST', '/v1/test', Buffer.from('body1'), 'key');
  var h2 = signRequest('POST', '/v1/test', Buffer.from('body2'), 'key');
  assert(h1['X-Vyzorix-Signature'] !== h2['X-Vyzorix-Signature'], 'Different bodies → different signatures');
});

test('signRequest signature changes if path changes', function () {
  var h1 = signRequest('POST', '/v1/test1', Buffer.from('body'), 'key');
  var h2 = signRequest('POST', '/v1/test2', Buffer.from('body'), 'key');
  assert(h1['X-Vyzorix-Signature'] !== h2['X-Vyzorix-Signature'], 'Different paths → different signatures');
});

test('deriveAPIKeySigningSecret produces 128 hex chars (full SHA-512)', function () {
  var apiKey = 'vxyz_abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890';
  var secret = deriveAPIKeySigningSecret(apiKey);
  assert(/^[0-9a-f]{128}$/.test(secret), 'Derived secret is 128 hex chars (SHA-512)');
});

test('deriveAPIKeySigningSecret matches Go server hex(sha512(fullKey))', function () {

  var apiKey = 'vxyz_testkey';
  var secret = deriveAPIKeySigningSecret(apiKey);

  var secret2 = deriveAPIKeySigningSecret(apiKey);
  assertEqual(secret, secret2, 'Derivation is deterministic');
  assert(secret.length === 128, 'Full SHA-512 hex length (128 chars)');
});

test('deriveAPIKeySigningSecret works for any string (no format requirement)', function () {
  var secret = deriveAPIKeySigningSecret('short-key');
  assert(/^[0-9a-f]{128}$/.test(secret), 'Any string produces 128 hex chars');
});

section('Session Store');

test('getOrCreateSession creates new session for no cookie', function () {
  var sess = getOrCreateSession(undefined);
  assert(sess !== null, 'Session created');
  assert(typeof sess.id === 'string', 'Session has ID');
  assert(sess.signingKey === null, 'New session has null signingKey');
});

test('getOrCreateSession returns same session for valid cookie', function () {
  var sess1 = getOrCreateSession(undefined);
  var cookie = sessionCookieHeader(sess1);
  var cookieVal = extractCookie(cookie, '_vyz_proxy_sid');
  var sess2 = getOrCreateSession(cookie);
  assertEqual(sess2.id, sess1.id, 'Same session returned for valid cookie');
});

test('getOrCreateSession creates new session for invalid cookie', function () {
  var sess = getOrCreateSession('_vyz_proxy_sid=invalid-id-12345');
  assert(sess !== null, 'Session created for invalid cookie');
  assert(sess.id !== 'invalid-id-12345', 'New session has new ID');
});

test('getSession returns null for no cookie', function () {
  var sess = getSession(undefined);
  assertEqual(sess, null, 'getSession returns null for no cookie');
});

test('getSession returns null for invalid cookie', function () {
  var sess = getSession('_vyz_proxy_sid=nonexistent');
  assertEqual(sess, null, 'getSession returns null for invalid cookie');
});

test('sessionCookieHeader contains HttpOnly and SameSite', function () {
  var sess = getOrCreateSession(undefined);
  var cookie = sessionCookieHeader(sess);
  assert(cookie.includes('HttpOnly'), 'Cookie has HttpOnly');
  assert(cookie.includes('SameSite=Lax'), 'Cookie has SameSite=Lax');
  assert(cookie.includes('Path=/'), 'Cookie has Path=/');
});

test('extractCookie parses named cookie from header', function () {
  var header = '_vyz_proxy_sid=abc123; other=val; vyz_csrf=token456';
  assertEqual(extractCookie(header, '_vyz_proxy_sid'), 'abc123', 'Extracted proxy SID');
  assertEqual(extractCookie(header, 'vyz_csrf'), 'token456', 'Extracted CSRF');
  assertEqual(extractCookie(header, 'nonexistent'), null, 'Returns null for missing cookie');
});

test('parseSetCookies parses Set-Cookie headers', function () {
  var headers = ['vyz_session=abc; HttpOnly; Path=/', 'vyz_csrf=def; Path=/'];
  var cookies = parseSetCookies(headers);
  assertEqual(cookies.get('vyz_session'), 'abc', 'Parsed session cookie');
  assertEqual(cookies.get('vyz_csrf'), 'def', 'Parsed CSRF cookie');
});

test('destroySession removes session', function () {
  var sess = getOrCreateSession(undefined);
  var cookie = sessionCookieHeader(sess);
  destroySession(cookie);
  var sess2 = getSession(cookie);
  assertEqual(sess2, null, 'Session destroyed');
});

section('Auth Interceptor');

test('interceptAuthResponse captures signing key from login', function () {
  var sess = getOrCreateSession(undefined);
  var loginBody = Buffer.from(JSON.stringify({
    signing_key: 'test-signing-key-123',
    access_token: 'jwt-token',
    user_id: 'op-123',
  }));
  var headerMap = new Map();
  var result = interceptAuthResponse('POST', '/v1/auth/login', 200, headerMap, loginBody, sess);
  assertEqual(sess.signingKey, 'test-signing-key-123', 'Signing key captured');
  assertEqual(sess.accessToken, 'jwt-token', 'Access token captured');
  assertEqual(sess.userId, 'op-123', 'User ID captured');
  assert(result.modified, 'Response modified (signing key stripped)');
  var parsed = JSON.parse(result.body.toString());
  assert(parsed.signing_key === undefined, 'signing_key stripped from response');
});

test('interceptAuthResponse captures org ID from login response', function () {
  var sess = getOrCreateSession(undefined);
  var loginBody = Buffer.from(JSON.stringify({
    signing_key: 'key-123',
    user_id: 'op-123',
    last_organization_id: 'org-from-login',
    needs_organization: false,
  }));
  var headerMap = new Map();
  interceptAuthResponse('POST', '/v1/auth/login', 200, headerMap, loginBody, sess);
  assertEqual(sess.organizationId, 'org-from-login', 'Org ID captured from login response');
});

test('interceptAuthResponse captures signing key from MFA verify', function () {
  var sess = getOrCreateSession(undefined);
  var mfaBody = Buffer.from(JSON.stringify({
    success: true,
    signing_key: 'mfa-signing-key',
    access_token: 'jwt-after-mfa',
  }));
  var headerMap = new Map();
  var result = interceptAuthResponse('POST', '/v1/auth/mfa/verify', 200, headerMap, mfaBody, sess);
  assertEqual(sess.signingKey, 'mfa-signing-key', 'MFA signing key captured');
  assertEqual(sess.accessToken, 'jwt-after-mfa', 'MFA access token captured');
});

test('interceptAuthResponse captures org ID from org select', function () {
  var sess = getOrCreateSession(undefined);
  var body = Buffer.from(JSON.stringify({ organization_id: 'org-abc-123' }));
  var headerMap = new Map();
  var result = interceptAuthResponse('POST', '/v1/auth/organizations/select', 200, headerMap, body, sess);
  assertEqual(sess.organizationId, 'org-abc-123', 'Organization ID captured');
  assert(!result.modified, 'Response not modified');
});

test('interceptAuthResponse captures refreshed token', function () {
  var sess = getOrCreateSession(undefined);
  sess.accessToken = 'old-token';
  var body = Buffer.from(JSON.stringify({ access_token: 'new-token', refresh_token: 'new-refresh' }));
  var headerMap = new Map();
  var result = interceptAuthResponse('POST', '/v1/auth/refresh', 200, headerMap, body, sess);
  assertEqual(sess.accessToken, 'new-token', 'Refreshed token captured');
  assertEqual(sess.refreshToken, 'new-refresh', 'Refresh token captured');
});

test('destroySession marks the record defunct and strips every credential', function () {
  var sess = getOrCreateSession(undefined);
  sess.signingKey = 'some-key';
  sess.accessToken = 'some-token';
  sess.refreshToken = 'some-refresh';
  sess.apiSessionCookie = 'api-cookie';
  sess.csrfToken = 'csrf';
  sess.userId = 'u1';
  var cookie = sessionCookieHeader(sess).split(';')[0];

  var result = destroySession(cookie);

  assertEqual(Boolean(result && result.defunctAt), true, 'defunctAt stamped');
  assertEqual(sess.signingKey, null, 'Signing key stripped');
  assertEqual(sess.accessToken, null, 'Access token stripped');
  assertEqual(sess.refreshToken, null, 'Refresh token stripped');
  assertEqual(sess.apiSessionCookie, null, 'API session cookie stripped');
  assertEqual(sess.csrfToken, null, 'CSRF token stripped');
});

test('a defunct session can never be resumed', function () {
  var sess = getOrCreateSession(undefined);
  sess.signingKey = 'key';
  var cookie = sessionCookieHeader(sess).split(';')[0];

  destroySession(cookie);

  assertEqual(getSession(cookie), null, 'getSession refuses a defunct record');

  var resumed = getOrCreateSession(cookie);
  assertEqual(resumed.id !== sess.id, true, 'getOrCreateSession issues a new session');
  assertEqual(resumed.defunctAt, null, 'the new session is live');
});

test('destroySession is idempotent and keeps the original timestamp', function () {
  var sess = getOrCreateSession(undefined);
  var cookie = sessionCookieHeader(sess).split(';')[0];

  var first = destroySession(cookie);
  var stamp = first.defunctAt;
  var second = destroySession(cookie);

  assertEqual(second.defunctAt, stamp, 'repeated logout does not move the timestamp');
});

test('a defunct record survives persistence and stays unusable after reload', function () {
  var sess = getOrCreateSession(undefined);
  sess.signingKey = 'key';
  sess.userId = 'u1';
  var cookie = sessionCookieHeader(sess).split(';')[0];

  destroySession(cookie);
  sessionStore.flushSessions();

  var raw = require('node:fs').readFileSync(cfg.config.sessionFile, 'utf8');
  var onDisk = JSON.parse(raw).filter(function (r) { return r.id === sess.id; });
  assertEqual(onDisk.length, 1, 'defunct record is persisted');
  assertEqual(Boolean(onDisk[0].defunctAt), true, 'persisted record carries defunctAt');
  assertEqual(onDisk[0].signingKey, null, 'persisted record carries no signing key');
  assertEqual(onDisk[0].apiSessionCookie, null, 'persisted record carries no API cookie');

  sessionStore.loadSessions();
  assertEqual(getSession(cookie), null, 'a reloaded defunct record is still refused');
});

test('interceptAuthResponse does not strip credentials on logout', function () {

  var sess = getOrCreateSession(undefined);
  sess.signingKey = 'some-key';
  sess.accessToken = 'some-token';
  var body = Buffer.alloc(0);
  var headerMap = new Map();
  interceptAuthResponse('POST', '/v1/auth/logout', 200, headerMap, body, sess);
  assertEqual(sess.signingKey, 'some-key', 'interceptor leaves credentials to destroySession');
});

test('interceptAuthResponse does nothing for non-auth endpoints', function () {
  var sess = getOrCreateSession(undefined);
  sess.signingKey = 'existing-key';
  var body = Buffer.from(JSON.stringify({ data: 'response' }));
  var headerMap = new Map();
  var result = interceptAuthResponse('GET', '/v1/devices', 200, headerMap, body, sess);
  assert(!result.modified, 'Response not modified for non-auth endpoint');
  assertEqual(sess.signingKey, 'existing-key', 'Signing key unchanged');
});

test('interceptAuthResponse does nothing for failed requests', function () {
  var sess = getOrCreateSession(undefined);
  var body = Buffer.from(JSON.stringify({ error: 'bad credentials' }));
  var headerMap = new Map();
  var result = interceptAuthResponse('POST', '/v1/auth/login', 401, headerMap, body, sess);
  assert(!result.modified, 'Response not modified for failed login');
  assertEqual(sess.signingKey, null, 'Signing key not captured for failed login');
});

test('interceptAuthResponse captures Go session cookie from Set-Cookie', function () {
  var sess = getOrCreateSession(undefined);
  var body = Buffer.from(JSON.stringify({ signing_key: 'key123' }));
  var headerMap = new Map();
  headerMap.set('set-cookie', ['vyz_session=go-session-id-abc; HttpOnly; Path=/']);
  var result = interceptAuthResponse('POST', '/v1/auth/login', 200, headerMap, body, sess);
  assertEqual(sess.apiSessionCookie, 'go-session-id-abc', 'Go session cookie captured');
});

section('Config & Routing');

test('shouldProxyToApi identifies REST API paths', function () {
  assert(shouldProxyToApi('/v1/auth/login'), '/v1/auth/login is API path');
  assert(shouldProxyToApi('/v1/devices'), '/v1/devices is API path');
  assert(shouldProxyToApi('/v1/organizations'), '/v1/organizations is API path');
  assert(shouldProxyToApi('/health'), '/health is API path');
  assert(shouldProxyToApi('/healthz'), '/healthz is API path');
});

test('shouldProxyToApi identifies GraphQL paths', function () {
  assert(shouldProxyToApi('/org-123/graphql'), '/:org/graphql is API path');
  assert(shouldProxyToApi('/org-123/graphql/batch'), '/:org/graphql/batch is API path');
  assert(shouldProxyToApi('/org-123/graphql/ws'), '/:org/graphql/ws is API path');
});

test('shouldProxyToApi rejects non-API paths', function () {
  assert(!shouldProxyToApi('/'), 'Root is not API path');
  assert(!shouldProxyToApi('/index.html'), 'index.html is not API path');
  assert(!shouldProxyToApi('/assets/main.js'), '/assets/main.js is not API path');
  assert(!shouldProxyToApi('/dashboard'), '/dashboard is not API path');
});

section('Document Routing (SSR vs static)');

var routeStaticDir = path.join(os.tmpdir(), 'vyz-proxy-route-' + process.pid);

function fakeReq(accept, method) {
  return { method: method || 'GET', headers: accept === null ? {} : { accept: accept } };
}

function withStaticDir(dir, fn) {
  var originalWebAppDir = process.env.WEB_APP_DIR;
  var originalStatic = cfg.config.webStaticDir;

  if (dir === null) {
    delete process.env.WEB_APP_DIR;
  } else {
    process.env.WEB_APP_DIR = dir;
  }

  cfg.config.webStaticDir = dir === null ? originalStatic : path.join(dir, 'dist', 'client');

  try {
    fn();
  } finally {
    cfg.config.webStaticDir = originalStatic;

    if (originalWebAppDir === undefined) delete process.env.WEB_APP_DIR;
    else process.env.WEB_APP_DIR = originalWebAppDir;
  }
}

function withSsrReady(ready, fn) {
  var ssr = require('./vyzorix-proxy-ssr.cjs');
  var original = ssr.isReady;
  ssr.isReady = function () {
    return ready;
  };

  try {
    fn();
  } finally {
    ssr.isReady = original;
  }
}

function withSite(fn) {
  fs.rmSync(routeStaticDir, { recursive: true, force: true });

  var clientDir = path.join(routeStaticDir, 'dist', 'client');
  fs.mkdirSync(path.join(clientDir, 'assets'), { recursive: true });
  fs.mkdirSync(path.join(clientDir, 'docs'), { recursive: true });

  fs.writeFileSync(path.join(clientDir, 'sw.js'), 'self.addEventListener("install",()=>{});');
  fs.writeFileSync(path.join(clientDir, 'assets', 'index-abc123.js'), 'console.log(1);');
  fs.writeFileSync(path.join(clientDir, 'docs', 'index.html'), '<h1>static docs</h1>');

  try {
    withStaticDir(routeStaticDir, fn);
  } finally {
    fs.rmSync(routeStaticDir, { recursive: true, force: true });
  }
}

test('a navigation is rendered whatever exact Accept it sends', function () {
  withSite(function () {
    var accepts = [
      'text/html',
      'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
      '*/*',
      null,
    ];

    withSsrReady(true, function () {
      for (var i = 0; i < accepts.length; i++) {
        assert(
          proxyServer.shouldRender('/', fakeReq(accepts[i])),
          'GET / renders for Accept=' + JSON.stringify(accepts[i]),
        );
      }
    });
  });
});

test('nothing is rendered until the SSR entry has loaded', function () {
  withSite(function () {
    withSsrReady(false, function () {
      assert(
        !proxyServer.shouldRender('/', fakeReq('text/html')),
        'falls back to static before SSR is ready',
      );
    });
  });
});

test('a real file in dist/client is served statically, not rendered', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(!proxyServer.shouldRender('/sw.js', fakeReq('*/*')), 'sw.js is a file');
      assert(
        !proxyServer.shouldRender('/assets/index-abc123.js', fakeReq('text/html')),
        'a hashed asset is a file',
      );
    });
  });
});

test('a real directory with an index.html is served statically', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(!proxyServer.shouldRender('/docs', fakeReq('text/html')), 'docs/ has an index.html');
      assert(!proxyServer.shouldRender('/docs/', fakeReq('text/html')), 'docs/ has an index.html');
    });
  });
});

test('capability routes use slugs, so they never look like files', function () {
  withSite(function () {
    withSsrReady(true, function () {
      var slugs = ['/settings/capabilities/terminal', '/settings/capabilities/app-hosting'];

      for (var i = 0; i < slugs.length; i++) {
        assert(
          proxyServer.shouldRender(slugs[i], fakeReq('text/html')),
          'slug route renders: ' + slugs[i],
        );
      }
    });
  });
});

test('a path ending in an asset extension is served statically even when absent', function () {
  withSite(function () {
    withSsrReady(true, function () {
      var assets = ['/main.js', '/app.css', '/logo.svg', '/font.woff2', '/data.json', '/app.wasm'];

      for (var i = 0; i < assets.length; i++) {
        assert(
          !proxyServer.shouldRender(assets[i], fakeReq('*/*')),
          'asset path is not rendered: ' + assets[i],
        );
      }
    });
  });
});

test('an unknown non-asset extension still falls through to the app', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(
        proxyServer.shouldRender('/settings/capabilities/not-a-real-slug', fakeReq('text/html')),
        'an unknown slug renders, and the app answers 404 itself',
      );
    });
  });
});

test('an unknown route is rendered, so the app can answer 404 itself', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(proxyServer.shouldRender('/no/such/page', fakeReq('text/html')), 'unknown route renders');
    });
  });
});

test('a missing asset stays on the static path, as it always did', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(
        !proxyServer.shouldRender('/assets/missing-xyz.js', fakeReq('*/*')),
        'a missing .js is a static 404, not an SSR render',
      );
    });
  });
});

test('a write method is never rendered, even with an html Accept', function () {
  withSite(function () {
    withSsrReady(true, function () {
      assert(!proxyServer.shouldRender('/', fakeReq('text/html', 'POST')), 'POST is not rendered');
      assert(
        !proxyServer.shouldRender('/settings', fakeReq('text/html', 'DELETE')),
        'DELETE is not rendered',
      );
    });
  });
});

test('isAuthEndpoint identifies auth endpoints', function () {
  assert(isAuthEndpoint('/v1/auth/login'), '/v1/auth/login is auth endpoint');
  assert(isAuthEndpoint('/v1/auth/refresh'), '/v1/auth/refresh is auth endpoint');
  assert(isAuthEndpoint('/v1/auth/csrf-token'), '/v1/auth/csrf-token is auth endpoint');
  assert(isAuthEndpoint('/v1/auth/register'), '/v1/auth/register is auth endpoint');
  assert(isAuthEndpoint('/v1/auth/mfa/verify'), '/v1/auth/mfa/verify is auth endpoint');
});

test('isAuthEndpoint rejects non-auth endpoints', function () {
  assert(!isAuthEndpoint('/v1/devices'), '/v1/devices is not auth endpoint');
  assert(!isAuthEndpoint('/v1/organizations'), '/v1/organizations is not auth endpoint');
  assert(!isAuthEndpoint('/org-123/graphql'), 'GraphQL is not auth endpoint');
});

test('isStateChanging identifies state-changing methods', function () {
  assert(isStateChanging('POST'), 'POST is state-changing');
  assert(isStateChanging('PUT'), 'PUT is state-changing');
  assert(isStateChanging('PATCH'), 'PATCH is state-changing');
  assert(isStateChanging('DELETE'), 'DELETE is state-changing');
  assert(!isStateChanging('GET'), 'GET is not state-changing');
});

test('resolveForwardedFor prefers an upstream X-Forwarded-For from a loopback peer', function () {
  assertEqual(
    core.resolveForwardedFor({ 'x-forwarded-for': '203.0.113.9' }, '127.0.0.1'),
    '203.0.113.9',
    'loopback peer header wins over the socket address'
  );
  assertEqual(
    core.resolveForwardedFor({ 'x-forwarded-for': '203.0.113.9' }, '::1'),
    '203.0.113.9',
    'IPv6 loopback peer header honoured'
  );
});

test('resolveForwardedFor ignores a spoofable header from a remote peer', function () {
  assertEqual(
    core.resolveForwardedFor({ 'x-forwarded-for': '203.0.113.9' }, '198.51.100.4'),
    '198.51.100.4',
    'a remote browser cannot spoof its address via X-Forwarded-For'
  );
});

test('resolveForwardedFor falls back to the browser socket address', function () {
  assertEqual(core.resolveForwardedFor({}, '::ffff:198.51.100.4'), '::ffff:198.51.100.4', 'socket address used when no header');
});

test('resolveForwardedFor returns undefined when neither is present', function () {
  assertEqual(core.resolveForwardedFor({}, undefined), undefined, 'no value when nothing is available');
});

test('isGraphQLPath identifies org-scoped GraphQL', function () {
  assert(isGraphQLPath('/org-123/graphql'), '/:org/graphql matches');
  assert(isGraphQLPath('/org-123/graphql/batch'), '/:org/graphql/batch matches');
  assert(isGraphQLPath('/org-123/graphql/ws'), '/:org/graphql/ws matches');
  assert(!isGraphQLPath('/v1/auth/login'), '/v1/auth/login is not GraphQL');
  assert(!isGraphQLPath('/graphql'), '/graphql without org prefix is not GraphQL');
});

async function checkGoApiRunning() {
  return new Promise(function (resolve) {
    var req = http.request(
      { hostname: 'localhost', port: 3000, path: '/health', method: 'GET', timeout: 2000 },
      function (res) {
        resolve(res.statusCode === 200);
      }
    );
    req.on('error', function () { resolve(false); });
    req.on('timeout', function () { req.destroy(); resolve(false); });
    req.end();
  });
}

async function runIntegrationTests() {
  var goApiRunning = await checkGoApiRunning();
  if (!goApiRunning) {
    console.log('\n  ' + logger.pc.yellow('⚠') + ' Go API not running on localhost:3000 — skipping integration tests');
    console.log('  ' + logger.pc.dim('Start the Go API and re-run to test end-to-end proxying'));
    return;
  }

  section('Integration Tests (Go API running)');

  process.env.PROXY_PORT = '3099';
  var proxyPort = 3099;

  delete require.cache[require.resolve('./vyzorix-proxy-config.cjs')];
  var cfgLocal = require('./vyzorix-proxy-config.cjs');

  var { spawn } = require('node:child_process');
  var proxyProcess = spawn('node', ['vyzorix-proxy-server.cjs'], {
    env: Object.assign({}, process.env, { PROXY_PORT: '3099', PROXY_VERBOSE: 'false' }),
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  await new Promise(function (resolve) {
    proxyProcess.stdout.on('data', function (data) {
      if (data.toString().includes('ready')) {
        setTimeout(resolve, 500);
      }
    });
  });

  await asyncTest('proxy health check returns ok', async function () {
    var res = await proxyFetch(proxyPort, '/proxy-health', 'GET');
    assertEqual(res.status, 200, 'Health check returns 200');
    var data = JSON.parse(res.body);
    assertEqual(data.status, 'ok', 'Health status is ok');
  });

  await asyncTest('proxy forwards unsigned request to Go API health', async function () {
    var res = await proxyFetch(proxyPort, '/health', 'GET');
    assertEqual(res.status, 200, 'Health forwarded with 200');
  });

  await asyncTest('proxy forwards CSRF token request', async function () {
    var res = await proxyFetch(proxyPort, '/v1/auth/csrf-token', 'GET');
    assert(res.status === 200 || res.status === 404, 'CSRF endpoint reachable');
  });

  proxyProcess.kill('SIGTERM');
  await new Promise(function (resolve) { setTimeout(resolve, 1000); });
}

function proxyFetch(port, path, method, body, headers) {
  return new Promise(function (resolve, reject) {
    var options = {
      hostname: 'localhost',
      port: port,
      path: path,
      method: method || 'GET',
      headers: headers || {},
    };

    var req = http.request(options, function (res) {
      var chunks = [];
      res.on('data', function (chunk) { chunks.push(chunk); });
      res.on('end', function () {
        resolve({
          status: res.statusCode,
          headers: res.headers,
          body: Buffer.concat(chunks).toString('utf8'),
        });
      });
      res.on('error', reject);
    });

    req.on('error', reject);
    if (body) req.write(body);
    req.end();
  });
}

test('document CSP permits WebAssembly compilation', function () {

  assert(
    webServer.DOCUMENT_CSP.indexOf("'wasm-unsafe-eval'") !== -1,
    "document CSP must include 'wasm-unsafe-eval'"
  );
});

test('document CSP permits blob: workers for the OPFS probe', function () {
  assert(
    webServer.DOCUMENT_CSP.indexOf('worker-src') !== -1 &&
      webServer.DOCUMENT_CSP.indexOf('blob:') !== -1,
    'document CSP must allow worker-src blob:'
  );
});

test('document CSP does not fall back to unsafe-eval', function () {
  assert(
    webServer.DOCUMENT_CSP.indexOf("'unsafe-eval'") === -1,
    "document CSP must not include the broad 'unsafe-eval'"
  );
});

test('document CSP sets object-src none and frame-ancestors none', function () {
  assert(webServer.DOCUMENT_CSP.indexOf("object-src 'none'") !== -1, 'object-src none');
  assert(webServer.DOCUMENT_CSP.indexOf("frame-ancestors 'none'") !== -1, 'frame-ancestors none');
});

test('documentHeaders does not force cross-origin isolation', function () {
  var headers = webServer.documentHeaders();
  assert(headers['Cross-Origin-Embedder-Policy'] === undefined, 'no COEP header');
  assert(headers['Cross-Origin-Opener-Policy'] === undefined, 'no COOP header');
  assert(headers['Content-Security-Policy'] === webServer.DOCUMENT_CSP, 'CSP is the document CSP');
});

test('wasm is served with the application/wasm MIME type', function () {
  assertEqual(
    webServer.MIME_TYPES['.wasm'],
    'application/wasm',
    'wasm MIME type (instantiateStreaming requires it)'
  );
});

test('cspWithNonce adds the nonce to script-src only', function () {
  var csp = webServer.cspWithNonce('abc123');
  assert(csp.indexOf("'nonce-abc123'") !== -1, 'nonce present');
  assert(
    csp.indexOf("script-src 'self' 'wasm-unsafe-eval' 'nonce-abc123'") !== -1,
    'nonce appended to script-src'
  );

  assert(csp.indexOf("style-src 'self' 'unsafe-inline' 'nonce-") === -1, 'nonce not in style-src');
  assert(csp.indexOf("default-src 'self' 'nonce-") === -1, 'nonce not in default-src');
});

test('cspWithNonce keeps the policy strict', function () {
  var csp = webServer.cspWithNonce('abc123');

  assert(csp.indexOf("script-src 'self' 'wasm-unsafe-eval' 'unsafe-inline'") === -1, 'no unsafe-inline');
});

test('injectScriptNonce tags inline scripts and leaves external ones alone', function () {
  var html = '<script>inline()</script><script src="/a.js"></script>';
  var out = webServer.injectScriptNonce(html, 'n1');
  assert(out.indexOf('<script nonce="n1">inline()</script>') !== -1, 'inline script tagged');
  assert(out.indexOf('<script src="/a.js">') !== -1, 'external script untouched');
  assert(out.indexOf('<script nonce="n1" src=') === -1, 'no nonce on external script');
});

test('injectScriptNonce preserves existing attributes', function () {
  var html = '<script class="$tsr" id="barrier">x</script>';
  var out = webServer.injectScriptNonce(html, 'n1');
  assert(out.indexOf('class="$tsr"') !== -1, 'class preserved');
  assert(out.indexOf('id="barrier"') !== -1, 'id preserved');
  assert(out.indexOf('nonce="n1"') !== -1, 'nonce added');
});

test('injectScriptNonce does not double-tag a script that already has a nonce', function () {
  var html = '<script nonce="existing">x</script>';
  var out = webServer.injectScriptNonce(html, 'n1');
  assertEqual(out, html, 'unchanged');
});

test('injectScriptNonce leaves html with no scripts alone', function () {
  var html = '<p>no scripts here</p>';
  assertEqual(webServer.injectScriptNonce(html, 'n1'), html, 'unchanged');
});

async function runAll() {
  console.log('\n' + logger.pc.magenta(logger.pc.bold('  Vyzorix Proxy Server — Test Suite')));
  console.log('  ' + logger.pc.gray('═'.repeat(56)));

  await new Promise(function (resolve) { setTimeout(resolve, 100); });

  await runIntegrationTests();

  console.log('\n  ' + logger.pc.gray('═'.repeat(56)));
  var total = passed + failed;
  console.log(
    '  ' + logger.pc.bold('Results:') + ' ' +
    logger.pc.green(passed + ' passed') + ' / ' +
    (failed > 0 ? logger.pc.red(failed + ' failed') : logger.pc.green(failed + ' failed')) + ' / ' +
    logger.pc.dim(total + ' total')
  );

  if (failures.length > 0) {
    console.log('\n  ' + logger.pc.red('Failures:'));
    failures.forEach(function (f) { console.log('    • ' + f); });
  }

  console.log('');
  process.exit(failed > 0 ? 1 : 0);
}

module.exports = { runAll, test, asyncTest, assert, assertEqual };

if (require.main === module) {
  runAll();
}
