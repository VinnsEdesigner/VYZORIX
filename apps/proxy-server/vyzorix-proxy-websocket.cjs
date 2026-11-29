'use strict';

const net = require('node:net');
const { URL } = require('node:url');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');

var config = cfg.config;
var debug = logger.debug;
var error = logger.error;
var info = logger.info;
var getSession = sessionStore.getSession;

function attachWebSocketProxy(server) {
  server.on('upgrade', function (req, socket, head) {
    handleUpgrade(req, socket, head).catch(function (err) {
      error('WS upgrade error', { error: err.message });
      try {
        socket.write('HTTP/1.1 500 Internal Server Error\r\n\r\n');
        socket.destroy();
      } catch {  }
    });
  });

  info('WebSocket proxy ready for GraphQL subscriptions');
}

async function handleUpgrade(req, socket, head) {
  var rawPathname = new URL(req.url || '/', 'http://localhost').pathname;

  var pathname = rawPathname;
  if (pathname.startsWith('/api/') || pathname === '/api') {
    pathname = pathname.slice(4);
  }

  var isGraphQLWs = pathname.endsWith('/graphql/ws');
  var isDeviceStream = /^\/v1\/device\/[^/]+\/stream$/.test(pathname);

  if (!isGraphQLWs && !isDeviceStream) {

    socket.write('HTTP/1.1 404 Not Found\r\n\r\n');
    socket.destroy();
    return;
  }

  var cookieHeader = req.headers.cookie;
  var sess = getSession(cookieHeader);

  if (isGraphQLWs && (!sess || !sess.apiSessionCookie)) {
    debug('WS upgrade rejected: no session for GraphQL subscription', { path: pathname });
    socket.write('HTTP/1.1 401 Unauthorized\r\n\r\n');
    socket.destroy();
    return;
  }

  var apiTargetUrl = new URL(config.apiTarget);
  var apiPort = parseInt(apiTargetUrl.port, 10) || (apiTargetUrl.protocol === 'https:' ? 443 : 80);
  var apiHost = apiTargetUrl.hostname;

  var search = new URL(req.url || '/', 'http://localhost').search;
  var forwardUrl = search ? pathname + search : pathname;
  var reqLine = 'GET ' + forwardUrl + ' HTTP/1.1\r\n';
  var headerLines = [];

  var headersToCopy = [
    'host', 'upgrade', 'connection', 'sec-websocket-key',
    'sec-websocket-version', 'sec-websocket-protocol',
    'sec-websocket-extensions', 'origin',
  ];

  headersToCopy.forEach(function (h) {
    var val = req.headers[h];
    if (val !== undefined) {

      if (h === 'host') {
        headerLines.push('Host: ' + apiHost + ':' + apiPort);
      } else {
        headerLines.push(h + ': ' + val);
      }
    }
  });

  if (isGraphQLWs && sess && sess.apiSessionCookie) {
    headerLines.push('Cookie: vyz_session=' + sess.apiSessionCookie);
  }

  if (!req.headers.origin) {
    headerLines.push('Origin: ' + config.apiTarget);
  }

  var rawRequest = reqLine + headerLines.join('\r\n') + '\r\n\r\n';

  debug('WS upgrade forwarding', { path: pathname, target: apiHost + ':' + apiPort });

  var upstream = net.connect(apiPort, apiHost, function () {

    upstream.write(rawRequest);

    if (head && head.length > 0) {
      upstream.write(head);
    }

    debug('WS upstream connected', { path: pathname });

    socket.pipe(upstream);
    upstream.pipe(socket);
  });

  var cleaned = false;
  function cleanup(reason) {
    if (cleaned) return;
    cleaned = true;
    debug('WS connection closed', { path: pathname, reason: reason });
    try { socket.destroy(); } catch {  }
    try { upstream.destroy(); } catch {  }
  }

  socket.on('error', function (err) {
    error('WS browser socket error', { error: err.message, path: pathname });
    cleanup('browser_error');
  });

  upstream.on('error', function (err) {
    error('WS upstream socket error', { error: err.message, path: pathname });
    cleanup('upstream_error');
  });

  socket.on('close', function () { cleanup('browser_close'); });
  upstream.on('close', function () { cleanup('upstream_close'); });
}

module.exports = { attachWebSocketProxy };
