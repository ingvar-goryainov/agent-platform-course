const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ channel: 'chrome', headless: true });
  const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
  const base = 'http://agentgateway.localhost:8080/ui/llm/';
  await p.goto(base + 'logs');
  await p.fill('#username', 'alice'); await p.fill('#password', process.env.PW); await p.click('#kc-login');
  await p.waitForURL(/agentgateway\.localhost/); await p.goto(base + 'logs'); await p.waitForTimeout(4000);
  const shot = n => p.screenshot({ path: process.env.HW + '/screenshots/' + n, fullPage: true });
  const pick = async (cur, opt) => { await p.getByText(cur, { exact: true }).filter({ visible: true }).last().click({ force: true }); await p.waitForTimeout(700); await p.getByText(opt, { exact: true }).filter({ visible: true }).last().click({ force: true }); await p.waitForTimeout(1500); };
  await pick('Any status', '401 Unauthorized'); await p.keyboard.press('Escape'); await p.waitForTimeout(2000);
  await shot('agentgateway-L3.1-logs-401.png');
  await p.goto(base + 'analytics'); await p.waitForTimeout(4000);
  await p.locator('.date-range-picker').click(); await p.waitForTimeout(900);
  await p.screenshot({ path: process.env.S + '/range.png' });
  const hour = p.getByText(/(last|past).*hour|^1 ?h/i).filter({ visible: true }).filter({ hasNotText: /24|6|12/ }).first();
  if (await hour.count()) { console.log('range:', await hour.innerText()); await hour.click(); } else { console.log('no one-hour range'); await p.keyboard.press('Escape'); }
  await p.waitForTimeout(2000);
  const group = p.getByRole('combobox', { name: 'Group by' });
  const toggle = async n => { await p.locator('.ant-select-dropdown:visible').getByText(n, { exact: true }).click(); await p.waitForTimeout(400); };
  await group.click({ force: true }); await toggle('Provider'); await p.keyboard.press('Escape'); await p.waitForTimeout(2500);
  await shot('agentgateway-L3.1-analytics-provider.png');
  await group.click({ force: true }); await toggle('Model'); await toggle('Provider'); await p.keyboard.press('Escape'); await p.waitForTimeout(2500);
  await shot('agentgateway-L3.1-analytics-model.png');
  await b.close();
})().catch(e => { console.error(e.message.split('\n')[0]); process.exit(1); });
