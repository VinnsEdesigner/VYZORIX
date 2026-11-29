'use strict';

const crypto = require('node:crypto');

function computeSignature(method, path, nonce, timestamp, body, signingKey) {
  var canonical = method.toUpperCase() + '\n' + path + '\n' + nonce + '\n' + timestamp + '\n';
  var hmac = crypto.createHmac('sha512', signingKey);
  hmac.update(canonical, 'utf8');
  hmac.update(body);
  return hmac.digest('base64');
}

function signRequest(method, path, body, signingKey) {
  var timestamp = Date.now().toString();
  var nonce = crypto.randomBytes(16).toString('hex');
  var signature = computeSignature(method, path, nonce, timestamp, body, signingKey);
  return {
    'X-Vyzorix-Timestamp': timestamp,
    'X-Vyzorix-Nonce': nonce,
    'X-Vyzorix-Signature': signature,
  };
}

function deriveAPIKeySigningSecret(fullKey) {
  var hash = crypto.createHash('sha512');
  hash.update(fullKey);
  return hash.digest('hex');
}

module.exports = { computeSignature, signRequest, deriveAPIKeySigningSecret };
