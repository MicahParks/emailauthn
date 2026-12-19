import { readFileSync } from 'node:fs'
import { getToken } from '@auth/core/jwt'
import { ExpressAuth, getSession } from '@auth/express'
import express from 'express'

const base = 'http://localhost:3666'
const issuer = process.env.ISSUER
const discovery = await (await fetch(`${issuer}/.well-known/openid-configuration`)).json()

const authConfig = {
  secret: process.env.AUTH_SECRET,
  trustHost: true,
  providers: [
    {
      id: 'example',
      name: 'Example',
      type: 'oidc',
      issuer,
      clientId: process.env.CLIENT_ID,
      clientSecret: process.env.CLIENT_SECRET,
      checks: ['pkce', 'state', 'nonce'],
      authorization: { params: { scope: 'openid email profile groups' } },
    },
  ],
  callbacks: {
    jwt({ token, profile, account }) {
      if (profile) token.groups = profile.groups ?? []
      if (account) token.idToken = account.id_token
      return token
    },
    session({ session, token }) {
      session.user.groups = token.groups
      return session
    },
  },
}

const app = express()
app.set('trust proxy', true)
app.use('/auth', ExpressAuth(authConfig))

app.get('/healthz', (req, res) => res.json({ ok: true }))
app.get('/version', (req, res) =>
  res.json({
    authCore: JSON.parse(readFileSync('node_modules/@auth/core/package.json', 'utf8')).version,
    authExpress: JSON.parse(readFileSync('node_modules/@auth/express/package.json', 'utf8')).version,
    express: JSON.parse(readFileSync('node_modules/express/package.json', 'utf8')).version,
    node: process.version,
  }),
)
app.get('/me', async (req, res) => {
  const session = await getSession(req, authConfig)
  if (!session) return res.status(401).json({ error: 'signed out' })
  res.json(session)
})
app.post('/logout', async (req, res) => {
  const secureCookie = req.protocol === 'https'
  const token = await getToken({ req: { headers: req.headers }, secret: authConfig.secret, secureCookie })
  res.clearCookie(secureCookie ? '__Secure-authjs.session-token' : 'authjs.session-token', { path: '/', secure: secureCookie })
  if (!token?.idToken) return res.redirect(303, '/signed-out')
  const target = new URL(discovery.end_session_endpoint)
  target.searchParams.set('id_token_hint', token.idToken)
  target.searchParams.set('post_logout_redirect_uri', `${base}/signed-out`)
  res.redirect(303, target.toString())
})
app.get('/signed-out', (req, res) => res.json({ signedOut: true }))

app.listen(3666, '127.0.0.1', () => console.log('Auth.js app on http://localhost:3666'))
