// shot.js URL OUT.png [--full] : sign in at Keycloak as $U with $PW (env), then screenshot URL
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ channel: 'chrome', headless: true });
  const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
  const url = process.argv[2];
  await p.goto(url, { waitUntil: 'load' });
  const start = p.locator('button[type=submit], a:has-text("Sign in")').first();
  if (!(await p.locator('#username').count()) && await start.count() && /sign in/i.test(await p.content())) await start.click();
  if (await p.locator('#username').waitFor({ timeout: 8000 }).then(() => true, () => false)) {
    await p.fill('#username', process.env.U); await p.fill('#password', process.env.PW); await p.click('#kc-login');
    await p.waitForLoadState('load');
    if (!p.url().startsWith(url)) await p.goto(url, { waitUntil: 'load' });
  }
  await p.waitForTimeout(6000);
  console.log('final URL:', p.url().split('?')[0], '| title:', await p.title());
  await p.screenshot({ path: process.argv[3], fullPage: process.argv.includes('--full') });
  await b.close();
})().catch(e => { console.error(e.message.split('\n')[0]); process.exit(1); });
