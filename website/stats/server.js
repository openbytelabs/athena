const http = require('http')
const fs = require('fs')
const path = require('path')

const DATA_FILE = process.env.DATA_FILE || '/data/stats.json'
const PORT = Number(process.env.PORT || 2211)
const MAX_BODY = 2048
const MAX_VISITORS = 50000
const SLUGS = new Set([
  'macos-arm64',
  'macos-amd64',
  'windows-amd64',
  'linux-amd64',
  'linux-arm64'
])

function load() {
  try {
    const parsed = JSON.parse(fs.readFileSync(DATA_FILE, 'utf8'))
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed
  } catch (error) {
    return {}
  }
  return {}
}

let state = load()

function save() {
  fs.mkdirSync(path.dirname(DATA_FILE), { recursive: true })
  const tmp = DATA_FILE + '.tmp'
  fs.writeFileSync(tmp, JSON.stringify(state))
  fs.renameSync(tmp, DATA_FILE)
}

function record(slug, visitorId) {
  const entry = state[slug] || (state[slug] = { downloads: 0, visitors: [] })
  entry.downloads += 1
  if (visitorId && !entry.visitors.includes(visitorId) && entry.visitors.length < MAX_VISITORS) {
    entry.visitors.push(visitorId)
  }
  save()
}

function summary() {
  const packages = {}
  const allVisitors = new Set()
  let totalDownloads = 0

  for (const slug of SLUGS) {
    const entry = state[slug] || { downloads: 0, visitors: [] }
    const visitors = Array.isArray(entry.visitors) ? entry.visitors : []
    packages[slug] = { downloads: entry.downloads || 0, visitors: visitors.length }
    totalDownloads += entry.downloads || 0
    for (const visitor of visitors) allVisitors.add(visitor)
  }

  return {
    totalDownloads,
    uniqueVisitors: allVisitors.size,
    packages,
    updatedAt: new Date().toISOString()
  }
}

function sendJson(response, status, payload) {
  const body = JSON.stringify(payload)
  response.writeHead(status, {
    'Content-Type': 'application/json; charset=utf-8',
    'Cache-Control': 'no-store',
    'Content-Length': Buffer.byteLength(body)
  })
  response.end(body)
}

function readBody(request) {
  return new Promise((resolve, reject) => {
    let size = 0
    const chunks = []

    request.on('data', chunk => {
      size += chunk.length
      if (size > MAX_BODY) {
        reject(new Error('body too large'))
        request.destroy()
        return
      }
      chunks.push(chunk)
    })

    request.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')))
    request.on('error', reject)
  })
}

const server = http.createServer(async (request, response) => {
  const url = new URL(request.url, 'http://localhost')

  if (url.pathname === '/healthz') {
    response.writeHead(200, { 'Content-Type': 'text/plain' })
    response.end('ok')
    return
  }

  if (url.pathname === '/api/stats' && request.method === 'GET') {
    sendJson(response, 200, summary())
    return
  }

  if (url.pathname === '/api/downloads' && request.method === 'POST') {
    try {
      const raw = await readBody(request)
      const payload = JSON.parse(raw || '{}')
      const slug = typeof payload.slug === 'string' ? payload.slug : ''
      const visitorId = typeof payload.visitorId === 'string' ? payload.visitorId.slice(0, 64) : ''

      if (!SLUGS.has(slug)) {
        sendJson(response, 400, { error: 'unknown package' })
        return
      }

      if (visitorId && !/^[a-zA-Z0-9-]+$/.test(visitorId)) {
        sendJson(response, 400, { error: 'invalid visitor' })
        return
      }

      record(slug, visitorId)
      sendJson(response, 202, { ok: true })
    } catch (error) {
      sendJson(response, 400, { error: 'invalid request' })
    }
    return
  }

  sendJson(response, 404, { error: 'not found' })
})

server.listen(PORT, '0.0.0.0', () => {
  console.log('download stats listening on ' + PORT)
})
