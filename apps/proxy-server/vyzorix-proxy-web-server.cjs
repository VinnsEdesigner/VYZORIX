'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const stream = require('node:stream');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var config = cfg.config;
var debug = logger.debug;
var warn = logger.warn;
var error = logger.error;

var MIME_TYPES = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.mjs': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.gif': 'image/gif',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
  '.eot': 'application/vnd.ms-fontobject',
  '.webp': 'image/webp',
  '.webmanifest': 'application/manifest+json',
  '.map': 'application/json; charset=utf-8',
  '.txt': 'text/plain; charset=utf-8',
  '.xml': 'application/xml; charset=utf-8',
  '.wasm': 'application/wasm',
};

var DOCUMENT_CSP = [
  "default-src 'self'",

  "script-src 'self' 'wasm-unsafe-eval'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  "connect-src 'self' ws: wss:",

  "worker-src 'self' blob:",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join('; ');

function documentHeaders() {
  return {
    'Content-Security-Policy': DOCUMENT_CSP,
    'X-Content-Type-Options': 'nosniff',
    'Referrer-Policy': 'strict-origin-when-cross-origin',
    'X-Frame-Options': 'DENY',

    'Cache-Control': 'no-store, must-revalidate',
  };
}

function cspWithNonce(nonce) {
  return DOCUMENT_CSP.split('; ')
    .map(function (d) {
      return d.indexOf('script-src ') === 0 ? d + " 'nonce-" + nonce + "'" : d;
    })
    .join('; ');
}

function injectScriptNonce(html, nonce) {
  return html.replace(/<script\b([^>]*)>/gi, function (whole, attrs) {
    if (/\bsrc\s*=/i.test(attrs)) return whole;
    if (/\bnonce\s*=/i.test(attrs)) return whole;
    return '<script nonce="' + nonce + '"' + attrs + '>';
  });
}

async function serveStaticFile(pathname, res) {
  var staticDir = config.webStaticDir;

  try {
    await fs.promises.stat(staticDir);
  } catch {
    var msg =
      '<!DOCTYPE html><html><body>' +
      '<h1>Vyzorix Proxy Server</h1>' +
      '<p>The web app has not been built: <code>dist/client</code> does not exist.</p>' +
      '<pre>cd apps/VyzoriX_web &amp;&amp; vite build</pre>' +
      '<p>Then restart the proxy.</p>' +
      '</body></html>';
    warn('Web app dist not found, serving placeholder', { dir: staticDir });
    res.writeHead(200, Object.assign({ 'Content-Type': 'text/html; charset=utf-8' }, documentHeaders()));
    res.end(msg);
    return;
  }

  var safePath = path.normalize(pathname).replace(/^(\.\.[/\\])+/, '');
  var filePath = path.join(staticDir, safePath);
  var ext = path.extname(safePath);

  if (!ext) {
    var dirIndex = path.join(filePath, 'index.html');
    try {
      var dirStats = await fs.promises.stat(dirIndex);
      if (dirStats.isFile()) {
        filePath = dirIndex;
        ext = '.html';
      } else {
        return notFound(res);
      }
    } catch {
      return notFound(res);
    }
  }

  try {
    var stats = await fs.promises.stat(filePath);
    if (!stats.isFile()) {
      return notFound(res);
    }

    var contentType = MIME_TYPES[ext] || 'application/octet-stream';
    var cacheControl;
    if (config.mode === 'production' && safePath.includes('/assets/')) {
      cacheControl = 'public, max-age=31536000, immutable';
    } else {
      cacheControl = 'no-cache';
    }

    var headers = {
      'Content-Type': contentType,
      'Cache-Control': cacheControl,
      'Content-Length': stats.size,
    };

    if (contentType.indexOf('text/html') === 0) {
      Object.assign(headers, documentHeaders());
    }

    res.writeHead(200, headers);

    var fileStream = fs.createReadStream(filePath);
    stream.pipeline(fileStream, res, function (err) {
      if (err) {
        error('File stream error', { path: filePath, error: err.message });
        if (!res.writableEnded) res.end();
      }
    });
    debug('Served static file', { path: safePath, type: contentType });
  } catch {
    return notFound(res);
  }
}

function notFound(res) {
  warn('no static file and no SSR document for this path');
  res.writeHead(404, Object.assign({ 'Content-Type': 'text/plain; charset=utf-8' }, documentHeaders()));
  res.end('Not found');
}

module.exports = {
  serveStaticFile,
  MIME_TYPES,
  DOCUMENT_CSP,
  documentHeaders,
  cspWithNonce,
  injectScriptNonce,
};
