'use strict';

const http = require('node:http');
const { URL } = require('node:url');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');
var signing = require('./vyzorix-proxy-signing.cjs');
var authInterceptor = require('./vyzorix-proxy-auth-interceptor.cjs');

var config = cfg.config;
var isAuthEndpoint = cfg.isAuthEndpoint;
var isAuthInterceptEndpoint = cfg.isAuthInterceptEndpoint;
var isStateChanging = cfg.isStateChanging;
var logRequest = logger.logRequest;
var info = logger.info;
var warn = logger.warn;
var error = logger.error;
var debug = logger.debug;
var getOrCreateSession = sessionStore.getOrCreateSession;
var getSession = sessionStore.getSession;
var sessionCookieHeader = sessionStore.sessionCookieHeader;
var clearSessionCookieHeader = sessionStore.clearSessionCookieHeader;
var extractCookie = sessionStore.extractCookie;
var destroySession = sessionStore.destroySession;
var signRequest = signing.signRequest;
var deriveAPIKeySigningSecret = signing.deriveAPIKeySigningSecret;
var interceptAuthResponse = authInterceptor.interceptAuthResponse;
var ensureCsrfToken = authInterceptor.ensureCsrfToken;

var HOP_BY_HOP = new Set([
  'connection', 'keep-alive', 'transfer-encoding', 'te',
  'trailer', 'upgrade', 'proxy-authorization', 'proxy-authenticate',
]);

var FORWARD_HEADERS = [
  'content-type', 'accept', 'accept-encoding', 'accept-language',
  'user-agent', 'x-api-key', 'x-organization-id', 'x-idempotency-key',
  'x-requested-with',
];

function isLoopbackAddress(address) {
  if (typeof address !== 'string' || address.length === 0) return false;
  var host = address;
  if (host.indexOf('::ffff:') === 0) host = host.slice(7);
  return host === '::1' || host === 'localhost' || host.indexOf('127.') === 0;
}

function resolveForwardedFor(reqHeaders, remoteAddress) {
  var forwardedFor = reqHeaders && reqHeaders['x-forwarded-for'];
  if (isLoopbackAddress(remoteAddress) && typeof forwardedFor === 'string' && forwardedFor.length > 0) {
    return forwardedFor;
  }
  return remoteAddress || undefined;
}

async function handleApiRequest(method, pathname, search, reqHeaders, reqBody, cookieHeader, remoteAddress) {
  var startTime = Date.now();
  var sess = getOrCreateSession(cookieHeader);

  var apiStrippedPath = pathname;
  if (pathname.startsWith('/api/') || pathname === '/api') {
    apiStrippedPath = pathname.slice(4);
  }
  var fullPath = search ? apiStrippedPath + search : apiStrippedPath;

  var hasApiKey = typeof reqHeaders['x-api-key'] === 'string' && reqHeaders['x-api-key'].startsWith('vxyz_');
  var needsSigning = config.signRequests && !isAuthEndpoint(apiStrippedPath) && (sess.signingKey !== null || hasApiKey);

  var needsCsrf = isStateChanging(method);

  var outHeaders = {};

  FORWARD_HEADERS.forEach(function (h) {
    var val = reqHeaders[h];
    if (typeof val === 'string') {
      outHeaders[h] = val;
    } else if (Array.isArray(val)) {
      outHeaders[h] = val.join(', ');
    }
  });

  var forwardedFor = resolveForwardedFor(reqHeaders, remoteAddress);
  if (forwardedFor) {
    outHeaders['x-forwarded-for'] = forwardedFor;
  }

  if (needsCsrf) {
    var csrf = await ensureCsrfToken(sess, config.apiTarget);
    if (csrf) {
      outHeaders['x-csrf-token'] = csrf;
    }
  }

  var cookies = [];
  if (sess.apiSessionCookie) {
    cookies.push('vyz_session=' + sess.apiSessionCookie);
  }

  var csrfCookieVal = sess.csrfCookie || extractCookie(cookieHeader, '_csrf') || extractCookie(cookieHeader, 'vyz_csrf');
  if (csrfCookieVal) {
    cookies.push('_csrf=' + csrfCookieVal);
  }
  if (cookies.length > 0) {
    outHeaders['cookie'] = cookies.join('; ');
  }

  if (sess.accessToken) {
    outHeaders['authorization'] = 'Bearer ' + sess.accessToken;
  }

  if (sess.organizationId && !outHeaders['x-organization-id']) {
    outHeaders['x-organization-id'] = sess.organizationId;
  }

  var signed = false;
  if (needsSigning) {
    var signingKey = sess.signingKey;
    if (hasApiKey) {

      signingKey = deriveAPIKeySigningSecret(reqHeaders['x-api-key']);
      debug('Using API-key-derived signing secret');
    }

    if (signingKey) {
      var signingHeaders = signRequest(method, fullPath, reqBody, signingKey);
      outHeaders['x-vyzorix-timestamp'] = signingHeaders['X-Vyzorix-Timestamp'];
      outHeaders['x-vyzorix-nonce'] = signingHeaders['X-Vyzorix-Nonce'];
      outHeaders['x-vyzorix-signature'] = signingHeaders['X-Vyzorix-Signature'];
      signed = true;
    }
  }

  var apiTargetUrl = new URL(config.apiTarget);
  var forwardOptions = {
    hostname: apiTargetUrl.hostname,
    port: apiTargetUrl.port,
    path: fullPath,
    method: method,
    headers: outHeaders,
  };

  var upstreamResult;
  try {
    upstreamResult = await forwardRequest(forwardOptions, reqBody);
  } catch (err) {
    error('Upstream connection error', { error: err.message, path: fullPath });
    return {
      status: 502,
      headers: { 'content-type': 'application/json' },
      body: Buffer.from(JSON.stringify({
        error: 'proxy_upstream_error',
        message: 'Cannot reach API server: ' + err.message,
      })),
      setCookie: sessionCookieHeader(sess),
    };
  }

  var status = upstreamResult.status;
  var headers = upstreamResult.headers;
  var body = upstreamResult.body;

  var headerMap = new Map();
  for (var key in headers) {
    if (headers[key] !== undefined) {
      headerMap.set(key.toLowerCase(), headers[key]);
    }
  }

  var responseBody = body;
  var intercepted = false;
  if (isAuthInterceptEndpoint(apiStrippedPath)) {
    var result = interceptAuthResponse(method, apiStrippedPath, status, headerMap, body, sess);
    responseBody = result.body;
    intercepted = true;
  }

  var resHeaders = {};
  headerMap.forEach(function (value, key) {
    if (HOP_BY_HOP.has(key)) return;
    if (key === 'set-cookie') {

      var cookieArr = Array.isArray(value) ? value : [value];
      var safeCookies = cookieArr.filter(function (c) {
        var name = c.split('=')[0].trim();
        return name !== 'vyz_session' && name !== 'session';
      });
      if (safeCookies.length > 0) {
        resHeaders['set-cookie'] = safeCookies;
      }
      return;
    }
    if (key === 'content-length') return;
    resHeaders[key] = value;
  });

  resHeaders['content-length'] = String(responseBody.length);

  var durationMs = Date.now() - startTime;
  logRequest(method, fullPath, status, durationMs, { signed: signed, intercepted: intercepted });

  if (apiStrippedPath === '/v1/auth/logout' && method === 'POST' && status >= 200 && status < 300) {
    destroySession(cookieHeader);
    return {
      status: status,
      headers: resHeaders,
      body: responseBody,
      setCookie: clearSessionCookieHeader(),
    };
  }

  return {
    status: status,
    headers: resHeaders,
    body: responseBody,
    setCookie: sessionCookieHeader(sess),
  };
}

function forwardRequest(options, body) {
  return new Promise(function (resolve, reject) {
    var req = http.request(options, function (res) {
      var chunks = [];
      res.on('data', function (chunk) { chunks.push(chunk); });
      res.on('end', function () {
        resolve({
          status: res.statusCode || 500,
          headers: res.headers,
          body: Buffer.concat(chunks),
        });
      });
      res.on('error', reject);
    });

    req.on('error', function (err) {
      reject(err);
    });

    if (body && body.length > 0) {
      req.write(body);
    }
    req.end();
  });
}

function bufferBody(req) {
  return new Promise(function (resolve, reject) {
    var chunks = [];
    req.on('data', function (chunk) { chunks.push(chunk); });
    req.on('end', function () { resolve(Buffer.concat(chunks)); });
    req.on('error', reject);
  });
}

module.exports = { handleApiRequest, bufferBody, forwardRequest, resolveForwardedFor };
