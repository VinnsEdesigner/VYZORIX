'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { pathToFileURL } = require('node:url');

var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var webServer = require('./vyzorix-proxy-web-server.cjs');

var config = cfg.config;
var info = logger.info;
var warn = logger.warn;
var error = logger.error;

var BODY_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

var fetchHandler = null;
var ready = false;

function ssrEntryPath() {
  return path.join(config.webStaticDir, '..', 'server', 'server.js');
}

async function init() {
  var entry = ssrEntryPath();

  if (!fs.existsSync(entry)) {
    warn('SSR entry not found; serving static files only', { entry: entry });
    return false;
  }

  try {
    var mod = await import(pathToFileURL(entry).href);
    var handler = (mod.default && mod.default.fetch) || mod.fetch;

    if (typeof handler !== 'function') {
      warn('SSR entry has no fetch handler; serving static files only', { entry: entry });
      return false;
    }

    fetchHandler = handler;
    ready = true;
    info('SSR handler loaded', { entry: entry });
    return true;
  } catch (err) {
    error('Failed to load the SSR entry; serving static files only', {
      entry: entry,
      error: err.message,
    });
    return false;
  }
}

function isReady() {
  return ready;
}

function render(req, res) {
  var host = req.headers.host || 'localhost';
  var protocol = req.headers['x-forwarded-proto'] || 'http';
  var url = protocol + '://' + host + (req.url || '/');

  var request = new Request(url, {
    method: req.method,
    headers: req.headers,
    body: BODY_METHODS.has(req.method) ? req : undefined,
    duplex: BODY_METHODS.has(req.method) ? 'half' : undefined,
  });

  return fetchHandler(request, process.env, {});
}

async function serve(req, res) {
  var response = await render(req, res);
  var body = await response.text();

  var nonce = crypto.randomBytes(16).toString('base64');
  var html = webServer.injectScriptNonce(body, nonce);

  var headers = webServer.documentHeaders();
  headers['Content-Security-Policy'] = webServer.cspWithNonce(nonce);

  res.statusCode = response.status;

  for (var name in headers) {
    res.setHeader(name, headers[name]);
  }

  response.headers.forEach(function (value, key) {

    if (key.toLowerCase() === 'set-cookie') return;
    if (key.toLowerCase() === 'content-length') return;
    try {
      res.setHeader(key, value);
    } catch {

    }
  });

  var cookies = response.headers.getSetCookie ? response.headers.getSetCookie() : [];
  if (cookies.length) res.setHeader('set-cookie', cookies);

  res.setHeader('content-length', Buffer.byteLength(html));
  res.end(html);
}

module.exports = { init, isReady, render, serve, ssrEntryPath };
