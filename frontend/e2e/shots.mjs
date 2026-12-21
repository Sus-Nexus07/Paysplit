import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import axe from 'axe-core'
import {
  FAKE_SUPABASE_STORAGE_KEY,
  buildFakeSupabaseSession,
  buildFixtures,
} from './fixtures.ts'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const FRONTEND_DIR = path.resolve(__dirname, '..')
const ROOT_DIR = path.resolve(FRONTEND_DIR, '..')
const SHOTS_DIR = path.join(FRONTEND_DIR, '.shots')
const FIGMA_KEY_DIR = path.join(ROOT_DIR, 'docs-private', 'figma-key')

const VIEWPORTS = [
  { name: '360x800', width: 360, height: 800 },
  { name: '390x844', width: 390, height: 844 },
  { name: '768x1024', width: 768, height: 1024 },
  { name: '1024x768', width: 1024, height: 768 },
  { name: '1280x800', width: 1280, height: 800 },
  { name: '1440x900', width: 1440, height: 900 },
]

const ROUTES = [
  { name: 'landing', path: '/', auth: false, mode: 'populated', figma: 'p-142.png', checkNoScrollDesktop: true },
  { name: 'about', path: '/about', auth: false, mode: 'populated' },
  { name: 'blog', path: '/blog', auth: false, mode: 'populated' },
  { name: 'contact', path: '/contact', auth: false, mode: 'populated' },
  { name: 'signin', path: '/signin', auth: false, mode: 'populated', figma: 'p-131.png' },
  { name: 'signup', path: '/signup', auth: false, mode: 'populated' },
  { name: 'dashboard', path: '/dashboard', auth: true, mode: 'populated', figma: 'p-103.png' },
  { name: 'dashboard-empty', path: '/dashboard', auth: true, mode: 'empty', figma: 'p-121.png' },
  { name: 'transactions', path: '/transactions', auth: true, mode: 'populated', figma: 'p-108.png' },
  { name: 'wallets', path: '/wallets', auth: true, mode: 'populated', figma: 'p-111.png' },
  { name: 'wallet-detail', path: '/wallets/wal-001', auth: true, mode: 'populated', figma: 'p-114.png' },
  { name: 'beneficiaries', path: '/beneficiaries', auth: true, mode: 'populated', figma: 'p-124.png' },
  { name: 'beneficiary-detail', path: '/beneficiaries/ben-001', auth: true, mode: 'populated', figma: 'p-127.png' },
  { name: 'rules', path: '/rules', auth: true, mode: 'populated', figma: 'p-115.png' },
  { name: 'rules-new', path: '/rules/new', auth: true, mode: 'populated', figma: 'p-117.png' },
  { name: 'splits', path: '/splits', auth: true, mode: 'populated' },
  { name: 'split-detail', path: '/splits/cyc-001', auth: true, mode: 'populated' },
  { name: 'kyc', path: '/onboarding/kyc', auth: true, mode: 'empty', figma: 'p-089.png' },
  { name: 'kyc-pending', path: '/onboarding/kyc', auth: true, mode: 'pending_kyc' },
  { name: 'salary-account', path: '/onboarding/salary-account', auth: true, mode: 'populated', figma: 'p-099.png' },
  { name: 'settings', path: '/settings', auth: true, mode: 'populated', figma: 'p-118.png' },
  { name: 'notifications', path: '/notifications', auth: true, mode: 'populated' },
  { name: 'admin', path: '/admin', auth: true, mode: 'admin', figma: 'p-132.png' },
  { name: 'admin-user', path: '/admin/users/00000000-0000-0000-0000-000000000001', auth: true, mode: 'admin', figma: 'p-134.png' },
]

async function waitForServer(url, timeoutMs = 20000) {
  const start = Date.now()
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(url)
      if (res.ok) return
    } catch {
      // retry
    }
    await new Promise((r) => setTimeout(r, 250))
  }
  throw new Error(`Timed out waiting for ${url}`)
}

function jsonOk(data, status = 200) {
  return {
    status,
    contentType: 'application/json',
    body: JSON.stringify({ success: true, data }),
  }
}

async function setupRoutes(page, mode) {
  const fx = buildFixtures(mode)

  await page.route('**/auth/v1/**', async (route) => {
    const url = route.request().url()
    if (url.includes('/user')) {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(buildFakeSupabaseSession(mode).user),
      })
    }
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(buildFakeSupabaseSession(mode)),
    })
  })

  await page.route('**/api/v1/**', async (route) => {
    const url = new URL(route.request().url())
    const p = url.pathname
    const method = route.request().method()

    if (p === '/api/v1/status') {
      return route.fulfill(
        jsonOk({
          api_version: '1.0.0',
          currency: 'NGN',
          unit: 'kobo',
          mode: {
            payment_env: 'sandbox',
            manual_kyc_review: false,
            simulated_payins: true,
            allow_unverified_beneficiary_names: true,
          },
        }),
      )
    }
    if (p === '/api/v1/me') {
      return route.fulfill(jsonOk({ profile: fx.profile, salary_account: fx.salaryAccount, latest_kyc: null }))
    }
    if (p === '/api/v1/me/salary-account') {
      if (!fx.salaryAccount) {
        return route.fulfill({
          status: 404,
          contentType: 'application/json',
          body: JSON.stringify({ success: false, error: { code: 'NOT_FOUND', message: 'Not yet provisioned' } }),
        })
      }
      return route.fulfill(jsonOk(fx.salaryAccount))
    }
    if (p === '/api/v1/dashboard') return route.fulfill(jsonOk(fx.dashboard))
    if (p === '/api/v1/wallets') return route.fulfill(jsonOk({ wallets: fx.wallets }))
    if (p.startsWith('/api/v1/wallets/')) {
      const id = p.split('/')[4]
      const w = fx.wallets.find((x) => x.id === id) || fx.wallets[0]
      const rule = fx.splitRules.find((r) => r.wallet_id === id) || null
      return route.fulfill(jsonOk({ wallet: w, split_rule: rule, recent_transactions: fx.transactions.slice(0, 5) }))
    }
    if (p === '/api/v1/beneficiaries') return route.fulfill(jsonOk({ beneficiaries: fx.beneficiaries }))
    if (p.startsWith('/api/v1/beneficiaries/')) {
      const id = p.split('/')[4]
      const b = fx.beneficiaries.find((x) => x.id === id) || fx.beneficiaries[0]
      const rule = fx.splitRules.find((r) => r.beneficiary_id === id) || null
      return route.fulfill(jsonOk({ beneficiary: b, split_rule: rule, recent_transactions: fx.transactions.slice(0, 5) }))
    }
    if (p === '/api/v1/split-rules') return route.fulfill(jsonOk({ split_rules: fx.splitRules }))
    if (p.startsWith('/api/v1/split-rules/')) {
      const id = p.split('/')[4]
      const r = fx.splitRules.find((x) => x.id === id) || fx.splitRules[0]
      return route.fulfill(jsonOk({ split_rule: r }))
    }
    if (p === '/api/v1/splits/executions') return route.fulfill(jsonOk({ executions: fx.executions }))
    if (p.startsWith('/api/v1/splits/executions/')) {
      const id = p.split('/')[5]
      const ex = fx.executions.find((x) => x.ID === id) || fx.executions[0]
      return route.fulfill(
        jsonOk({
          pay_cycle: ex,
          allocations: [
            {
              ID: 'alloc-1',
              PayCycleID: ex.ID,
              UserID: fx.profile.id,
              SplitRuleID: 'rule-001',
              RuleName: "Mother's Monthly Allowance",
              TargetType: 'beneficiary',
              WalletID: '',
              BeneficiaryID: 'ben-001',
              AllocationType: 'fixed',
              RequestedKobo: 5000000,
              ActualKobo: 5000000,
              Priority: 1,
              Status: 'completed',
              SkipReason: '',
              TransferID: 'tr-1',
              CreatedAt: ex.CreatedAt,
            },
          ],
        }),
      )
    }
    if (p === '/api/v1/transactions') {
      return route.fulfill(jsonOk({ transactions: fx.transactions, total: fx.transactions.length, limit: 20, offset: 0 }))
    }
    if (p.startsWith('/api/v1/transactions/') && p.endsWith('/receipt')) {
      return route.fulfill(
        jsonOk({
          transaction_id: 'tx-001',
          reference: 'PAY-20261125-9901',
          type: 'salary_in',
          description: 'Salary deposit from Talent Nation',
          amount_kobo: 85000000,
          amount_naira: '₦850,000.00',
          currency: 'NGN',
          status: 'completed',
          date: '2026-11-25T09:00:00Z',
          source: 'Monnify Sandbox',
          is_simulated: true,
          fee_kobo: 0,
        }),
      )
    }
    if (p === '/api/v1/notifications') return route.fulfill(jsonOk({ notifications: fx.notifications }))
    if (p === '/api/v1/notifications/preferences') return route.fulfill(jsonOk(fx.notificationPreferences))
    if (p === '/api/v1/banks') return route.fulfill(jsonOk({ banks: fx.banks }))
    if (p === '/api/v1/admin/users') return route.fulfill(jsonOk({ stats: fx.adminStats, users: fx.adminUsers }))
    if (p.startsWith('/api/v1/admin/users/')) return route.fulfill(jsonOk(fx.adminUserDetail))
    if (p === '/api/v1/admin/salary-transactions') return route.fulfill(jsonOk({ transactions: fx.adminSalaryTransactions }))
    if (p === '/api/v1/admin/kyc/pending') return route.fulfill(jsonOk({ verifications: fx.adminPendingKyc }))
    if (p === '/api/v1/admin/reconciliation') return route.fulfill(jsonOk(fx.reconciliation))
    if (p === '/api/v1/admin/simulate-payin' && method === 'GET') return route.fulfill(jsonOk({ runs: fx.simulatedRuns }))

    return route.fulfill(jsonOk({}))
  })
}

async function generateSideBySide(page, figmaFile, shotPath, outPath) {
  const figmaPath = path.join(FIGMA_KEY_DIR, figmaFile)
  if (!fs.existsSync(figmaPath) || !fs.existsSync(shotPath)) return
  const figmaB64 = fs.readFileSync(figmaPath).toString('base64')
  const shotB64 = fs.readFileSync(shotPath).toString('base64')
  await page.setViewportSize({ width: 1600, height: 900 })
  await page.setContent(`
    <html><body style="margin:0;background:#111;display:flex;gap:12px;padding:12px;align-items:flex-start;font-family:sans-serif;">
      <div style="flex:1;text-align:center;">
        <div style="color:#fff;font-size:12px;margin-bottom:6px;">FIGMA (${figmaFile})</div>
        <img src="data:image/png;base64,${figmaB64}" style="width:100%;height:auto;border:1px solid #333;" />
      </div>
      <div style="flex:1;text-align:center;">
        <div style="color:#fff;font-size:12px;margin-bottom:6px;">RENDERED</div>
        <img src="data:image/png;base64,${shotB64}" style="width:100%;height:auto;border:1px solid #333;" />
      </div>
    </body></html>
  `)
  await page.evaluate(async () => {
    await Promise.all(Array.from(document.images).map((img) => img.decode().catch(() => {})))
  })
  fs.mkdirSync(path.dirname(outPath), { recursive: true })
  await page.screenshot({ path: outPath, fullPage: false })
}

async function main() {
  const filterRoute = process.argv[2] || ''
  fs.mkdirSync(SHOTS_DIR, { recursive: true })

  const port = 4180 + Math.floor(Math.random() * 200)
  const baseUrl = `http://127.0.0.1:${port}`
  const server = spawn(
    'node',
    ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', String(port), '--strictPort', '--bypass-lock'],
    {
      cwd: FRONTEND_DIR,
      env: {
        ...process.env,
        VITE_API_BASE_URL: 'http://localhost:8080',
        VITE_SUPABASE_URL: 'https://ieigsedlivzrozurzoxn.supabase.co',
        VITE_SUPABASE_PUBLISHABLE_KEY: 'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJyb2xlIjoiYW5vbiJ9.shots-placeholder',
      },
      stdio: 'pipe',
    },
  )
  let serverLog = ''
  let serverReady = false
  server.stdout.on('data', (d) => {
    const s = d.toString()
    serverLog += s
    if (s.includes(`127.0.0.1:${port}`)) serverReady = true
  })
  server.stderr.on('data', (d) => { serverLog += d.toString() })

  try {
    try {
      const start = Date.now()
      while (!serverReady && Date.now() - start < 30000) {
        await new Promise((r) => setTimeout(r, 150))
      }
      if (!serverReady) await waitForServer(baseUrl, 5000)
    } catch (e) {
      console.error('Vite server output:\n' + serverLog)
      throw e
    }
    const browser = await chromium.launch()

    const axeFailures = []
    const overflowFailures = []
    const desktopScrollFailures = []

    const targetRoutes = filterRoute ? ROUTES.filter((r) => r.name === filterRoute) : ROUTES

    for (const r of targetRoutes) {
      const routeDir = path.join(SHOTS_DIR, r.name)
      fs.mkdirSync(routeDir, { recursive: true })

      for (const vp of VIEWPORTS) {
        const context = await browser.newContext({ viewport: { width: vp.width, height: vp.height } })
        const page = await context.newPage()
        await setupRoutes(page, r.mode)

        if (r.auth) {
          const fakeSession = buildFakeSupabaseSession(r.mode)
          await page.addInitScript(
            ({ key, val }) => {
              window.localStorage.setItem(key, JSON.stringify(val))
            },
            { key: FAKE_SUPABASE_STORAGE_KEY, val: fakeSession },
          )
        }

        await page.goto(`${baseUrl}${r.path}`, { waitUntil: 'networkidle' })
        await page.waitForTimeout(300)

        const outPath = path.join(routeDir, `${vp.name}.png`)
        await page.screenshot({ path: outPath, fullPage: true })

        if (vp.width === 360) {
          const hasOverflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
          if (hasOverflow) {
            overflowFailures.push(`${r.name} @ ${vp.name}`)
          }
        }

        if (vp.width === 360 || vp.width === 1280) {
          await page.addScriptTag({ content: axe.source })
          const results = await page.evaluate(async () => await window.axe.run())
          const bad = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')
          if (bad.length > 0) {
            axeFailures.push(`${r.name} @ ${vp.name}: ${bad.map((v) => `${v.id}(${v.impact}): ${v.nodes?.[0]?.html || ''}`).join(' | ')}`)
          }
        }

        await context.close()
      }

      if (r.checkNoScrollDesktop) {
        const context = await browser.newContext({ viewport: { width: 1280, height: 720 } })
        const page = await context.newPage()
        await setupRoutes(page, r.mode)
        await page.goto(`${baseUrl}${r.path}`, { waitUntil: 'networkidle' })
        await page.waitForTimeout(300)
        await page.screenshot({ path: path.join(routeDir, '1280x720.png'), fullPage: false })
        const scrollCheck = await page.evaluate(() => ({
          scrollHeight: document.documentElement.scrollHeight,
          innerHeight: window.innerHeight,
        }))
        if (scrollCheck.scrollHeight > scrollCheck.innerHeight) {
          desktopScrollFailures.push(`${r.name} @ 1280x720: scrollHeight=${scrollCheck.scrollHeight} > innerHeight=${scrollCheck.innerHeight}`)
        }
        await context.close()
      }

      if (r.figma) {
        const compareCtx = await browser.newContext()
        const comparePage = await compareCtx.newPage()
        await generateSideBySide(
          comparePage,
          r.figma,
          path.join(routeDir, '1280x800.png'),
          path.join(SHOTS_DIR, '_compare', `${r.name}.png`),
        )
        await compareCtx.close()
      }
    }

    await browser.close()

    console.log(`Screenshots saved to ${SHOTS_DIR}`)
    console.log(`360px overflow failures: ${overflowFailures.length}`)
    if (overflowFailures.length) console.log(overflowFailures.join('\n'))
    console.log(`Axe serious/critical failures: ${axeFailures.length}`)
    if (axeFailures.length) console.log(axeFailures.join('\n'))
    console.log(`Desktop 1280x720 scroll failures: ${desktopScrollFailures.length}`)
    if (desktopScrollFailures.length) console.log(desktopScrollFailures.join('\n'))

    if (overflowFailures.length || axeFailures.length || desktopScrollFailures.length) {
      process.exitCode = 1
    }
  } finally {
    server.kill('SIGKILL')
  }
  process.exit(process.exitCode || 0)
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})
