import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import http from 'node:http'
import * as client from 'openid-client'

const base = 'http://localhost:3665'
const config = await client.discovery(new URL(process.env.ISSUER), process.env.CLIENT_ID, process.env.CLIENT_SECRET, undefined, {
  execute: [client.allowInsecureRequests],
})
const pending = new Map()
const sessions = new Map()

function sessionOf(req) {
  const sid = /(?:^|;\s*)rp_sid=([^;]+)/.exec(req.headers.cookie ?? '')?.[1]
  return sid ? { sid, session: sessions.get(sid) } : {}
}

function json(res, status, body, headers = {}) {
  res.writeHead(status, { 'Content-Type': 'application/json', ...headers })
  res.end(JSON.stringify(body))
}

function redirect(res, location, headers = {}) {
  res.writeHead(303, { Location: String(location), ...headers })
  res.end()
}

function failure(err) {
  return { error: err.message, code: err.code, cause: err.cause?.error ?? err.cause?.message, description: err.cause?.error_description, reason: err.cause?.error_reason }
}

const routes = {
  '/healthz': (req, res) => json(res, 200, { ok: true }),
  '/version': (req, res) =>
    json(res, 200, {
      openidClient: JSON.parse(readFileSync('node_modules/openid-client/package.json', 'utf8')).version,
      node: process.version,
    }),
  '/login': async (req, res) => {
    const verifier = client.randomPKCECodeVerifier()
    const state = client.randomState()
    const nonce = client.randomNonce()
    pending.set(state, { verifier, nonce })
    const target = client.buildAuthorizationUrl(config, {
      redirect_uri: `${base}/callback`,
      scope: 'openid email profile groups offline_access',
      code_challenge: await client.calculatePKCECodeChallenge(verifier),
      code_challenge_method: 'S256',
      state,
      nonce,
    })
    redirect(res, target)
  },
  '/callback': async (req, res, url) => {
    const state = url.searchParams.get('state')
    const checks = pending.get(state)
    pending.delete(state)
    if (!checks) return json(res, 400, { error: 'unknown state' })
    const tokens = await client.authorizationCodeGrant(config, url, { pkceCodeVerifier: checks.verifier, expectedState: state, expectedNonce: checks.nonce })
    const sid = randomBytes(16).toString('hex')
    sessions.set(sid, { tokens, idToken: tokens.id_token })
    redirect(res, '/me', { 'Set-Cookie': `rp_sid=${sid}; HttpOnly; Path=/; SameSite=Lax` })
  },
  '/me': async (req, res) => {
    const { session } = sessionOf(req)
    if (!session) return json(res, 401, { error: 'signed out' })
    const claims = session.tokens.claims()
    const userinfo = await client.fetchUserInfo(config, session.tokens.access_token, claims.sub)
    const introspection = await client.tokenIntrospection(config, session.tokens.access_token)
    const alg = JSON.parse(Buffer.from(session.idToken.split('.')[0], 'base64url')).alg
    json(res, 200, { claims, userinfo, introspection: { active: introspection.active, client_id: introspection.client_id }, alg })
  },
  '/refresh': async (req, res) => {
    const { session } = sessionOf(req)
    if (!session) return json(res, 401, { error: 'signed out' })
    const before = session.tokens.refresh_token
    const tokens = await client.refreshTokenGrant(config, before)
    session.tokens = tokens
    if (tokens.id_token) session.idToken = tokens.id_token
    json(res, 200, { rotated: Boolean(tokens.refresh_token) && tokens.refresh_token !== before, claims: tokens.claims() })
  },
  '/logout': (req, res) => {
    if (req.method !== 'POST') return json(res, 405, { error: 'POST only' })
    const { sid, session } = sessionOf(req)
    if (!session) return redirect(res, '/signed-out')
    sessions.delete(sid)
    const target = client.buildEndSessionUrl(config, {
      id_token_hint: session.idToken,
      post_logout_redirect_uri: `${base}/signed-out`,
      state: client.randomState(),
    })
    redirect(res, target, { 'Set-Cookie': 'rp_sid=; HttpOnly; Path=/; Max-Age=0' })
  },
  '/signed-out': (req, res) => json(res, 200, { signedOut: true }),
}

http
  .createServer(async (req, res) => {
    const url = new URL(req.url, base)
    const route = routes[url.pathname]
    if (!route) return json(res, 404, { error: 'not found' })
    try {
      await route(req, res, url)
    } catch (err) {
      console.error(err)
      json(res, 500, failure(err))
    }
  })
  .listen(3665, '127.0.0.1', () => console.log('openid-client app on http://localhost:3665'))
