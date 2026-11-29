'use strict';

const http = require('node:http');
const fs = require('node:fs');
const { URL } = require('node:url');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var core = require('./vyzorix-proxy-core.cjs');
var webServer = require('./vyzorix-proxy-web-server.cjs');
var wsProxy = require('./vyzorix-proxy-websocket.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');
var ssr = require('./vyzorix-proxy-ssr.cjs');

var path = require('node:path');

var ASSET_EXTENSIONS = new Set([
  '.js',
  '.mjs',
  '.cjs',
  '.css',
  '.map',
  '.json',
  '.svg',
  '.png',
  '.jpg',
  '.jpeg',
  '.gif',
  '.ico',
  '.webp',
  '.avif',
  '.woff',
  '.woff2',
  '.ttf',
  '.otf',
  '.eot',
  '.wasm',
  '.webmanifest',
  '.txt',
  '.xml',
  '.pdf',
  '.mp3',
  '.mp4',
  '.webm',
  '.gifv',
  '.csv',
]);

var config = cfg.config;
var shouldProxyToApi = cfg.shouldProxyToApi;
var banner = logger.banner;
var divider = logger.divider;
var kv = logger.kv;
var success = logger.success;
var info = logger.info;
var warn = logger.warn;
var error = logger.error;
var pc = logger.pc;
var handleApiRequest = core.handleApiRequest;
var bufferBody = core.bufferBody;
var serveStaticFile = webServer.serveStaticFile;
var attachWebSocketProxy = wsProxy.attachWebSocketProxy;
var cleanupExpiredSessions = sessionStore.cleanupExpiredSessions;
var activeSessionCount = sessionStore.activeSessionCount;
var loadSessions = sessionStore.loadSessions;
var flushSessions = sessionStore.flushSessions;

function printBanner() {
  banner([
    pc.magenta(pc.bold('╔══════════════════════════════════════════════════════════════╗')),
    pc.magenta(pc.bold('║  Vyzorix Proxy Server (BFF)                                    v0.1.0   ║')),
    pc.magenta(pc.bold('║  Serves Web · Signs Requests · Manages Sessions                         ║')),
    pc.magenta(pc.bold('╚══════════════════════════════════════════════════════════════╝')),
  ]);
  var modeColor = config.mode === 'production' ? pc.red : pc.yellow;
  kv('Mode', '[' + modeColor(config.mode.toUpperCase()) + ']');
  divider();
  kv('Proxy URL', 'http://localhost:' + config.port);
  kv('API Target', config.apiTarget);
  kv('Web Static', config.webStaticDir);
  kv('Sign Requests', config.signRequests ? pc.green('enabled') : pc.red('disabled'));
  kv('Strip Signing Key', config.stripSigningKey ? pc.green('yes') : pc.red('no'));
  kv('Verbose Logging', config.verbose ? pc.green('on') : pc.red('off'));
  divider();
}

async function main() {
  printBanner();

  await ssr.init();

  var server = http.createServer(function (req, res) {
    handleRequest(req, res).catch(function (err) {
      error('Unhandled request error', { error: String(err) });
      if (!res.headersSent) {
        res.writeHead(500, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: 'proxy_error', message: 'Internal proxy error' }));
      }
    });
  });

  attachWebSocketProxy(server);

  server.listen(config.port, function () {
    success('Proxy server ready on http://localhost:' + config.port);
    kv('Status', pc.green('Healthy'));
    console.log('');
    console.log('  ' + pc.dim('Press') + ' ' + pc.bold('Ctrl+C') + ' ' + pc.dim('to stop'));
    console.log('');
  });

  loadSessions();

  setInterval(function () {
    cleanupExpiredSessions();
  }, 60 * 60 * 1000);

  if (config.verbose) {
    setInterval(function () {
      info('Session stats', { active: activeSessionCount() });
    }, 5 * 60 * 1000);
  }

  function shutdown(signal) {
    console.log('\n  ' + pc.yellow('@') + ' ' + signal + ' received, shutting down...');

    flushSessions();
    server.close(function () {
      success('Proxy server closed');
      process.exit(0);
    });
    setTimeout(function () {
      warn('Forced exit after timeout');
      process.exit(1);
    }, 5000);
  }

  process.on('SIGINT', function () { shutdown('SIGINT'); });
  process.on('SIGTERM', function () { shutdown('SIGTERM'); });

  process.on('uncaughtException', function (err) {
    error('Uncaught exception', { error: err.message });
    console.error(err.stack);
  });

  process.on('unhandledRejection', function (reason) {
    error('Unhandled rejection', { reason: String(reason) });
  });
}

async function handleRequest(req, res) {
  var method = req.method || 'GET';
  var url = new URL(req.url || '/', 'http://localhost');
  var pathname = url.pathname;
  var search = url.search;

  if (pathname === '/proxy-health' || pathname === '/proxy/health') {
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end(JSON.stringify({
      status: 'ok',
      mode: config.mode,
      activeSessions: activeSessionCount(),
      signRequests: config.signRequests,
      apiTarget: config.apiTarget,
      timestamp: new Date().toISOString(),
    }));
    return;
  }

  if (shouldProxyToApi(pathname)) {
    var body = await bufferBody(req);

    var result = await handleApiRequest(
      method,
      pathname,
      search,
      req.headers,
      body,
      req.headers.cookie,
      req.socket && req.socket.remoteAddress
    );

    if (result.setCookie) {
      res.setHeader('set-cookie', result.setCookie);
    }

    res.writeHead(result.status, result.headers);

    if (result.body && result.body.length > 0) {
      res.end(result.body);
    } else {
      res.end();
    }
  } else if (shouldRender(pathname, req)) {

    try {
      await ssr.serve(req, res);
    } catch (err) {
      error('SSR render failed; falling back to static files', {
        path: pathname,
        error: err.message,
      });
      await serveStaticFile(pathname, res);
    }
  } else {

    await serveStaticFile(pathname, res);
  }
}

function shouldRender(pathname, req) {
  if (!ssr.isReady()) return false;

  if (req.method !== 'GET' && req.method !== 'HEAD') return false;

  if (looksLikeAssetPath(pathname)) return false;

  if (serveStaticFileWins(pathname)) return false;

  return true;
}

function looksLikeAssetPath(pathname) {
  var ext = path.extname(pathname);

  if (!ext) return false;

  return ASSET_EXTENSIONS.has(ext.toLowerCase());
}

function serveStaticFileWins(pathname) {
  var staticDir = config.webStaticDir;
  var safePath = path.normalize(pathname).replace(/^(\.\.[/\\])+/, '');

  if (safePath === '/' || safePath === '.' || safePath === '') return false;

  var filePath = path.join(staticDir, safePath);

  try {
    if (fs.statSync(filePath).isFile()) return true;
  } catch {
    void 0;
  }

  try {
    var dirIndex = path.join(filePath, 'index.html');

    if (fs.statSync(dirIndex).isFile()) return true;
  } catch {
    void 0;
  }

  return false;
}

if (require.main === module) {
  main().catch(function (err) {
    error('Failed to start proxy server', { error: err.message });
    console.error(err.stack);
    process.exit(1);
  });
}

module.exports = { shouldRender, serveStaticFileWins, handleRequest };
