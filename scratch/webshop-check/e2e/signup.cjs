const { chromium } = require('playwright');
const base = process.argv[2] ?? 'http://localhost:3000';
const email = process.argv[3] ?? `shopper+${Date.now()}@example.com`;
const password = process.argv[4] ?? 'Shop-Test-2026!pw';
const out = process.argv[5] ?? '/home/user/e2e/out';
require('fs').mkdirSync(out, { recursive: true });
async function dump(p, tag) {
  await p.waitForTimeout(2500);
  await p.screenshot({ path: `${out}/${tag}.png` });
  const f = await p.locator('zitadel-login input, zitadel-login button, zitadel-login a, zitadel-login h1, zitadel-login h2, zitadel-login p, zitadel-login [role=alert]').evaluateAll(els => els.filter(e=>e.offsetParent!==null).map(e => `${e.tagName} name=${e.name||''} ac=${e.autocomplete||''} type=${e.type||''} text=${(e.innerText||'').trim().slice(0,80)}`));
  console.log(`--- ${tag} url=${p.url()}\n` + f.join('\n'));
}
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage();
  p.on('console', m => { if (m.type() === 'error') console.log('CONSOLE', m.text()); });
  p.on('response', r => { if (r.url().includes('__nextgen') && r.status() >= 400) console.log('HTTP', r.status(), r.request().method(), r.url()); });
  await p.goto(base + '/login');
  await p.waitForTimeout(3000);
  await p.locator('zitadel-login a', { hasText: 'Sign up' }).click();
  await dump(p, '01-signup');
  const fill = async (name, v) => { const l = p.locator(`zitadel-login input[name="${name}"]`); if (await l.count() && await l.first().isVisible()) { await l.first().fill(v); return true; } return false; };
  for (let i = 0; i < 8; i++) {
    if (p.url().includes('/account')) break;
    const ins = p.locator('zitadel-login input').filter({ visible: true });
    for (let j = 0; j < await ins.count(); j++) {
      const el = ins.nth(j); const t = await el.getAttribute('type'); const n = (await el.getAttribute('name')) || ''; const ac = (await el.getAttribute('autocomplete')) || '';
      if ((await el.inputValue()) !== '') continue;
      if (t === 'password') await el.fill(password);
      else if (t === 'email' || /email/.test(n)) await el.fill(email);
      else if (/given|first/.test(n + ac)) await el.fill('Ada');
      else if (/family|last/.test(n + ac)) await el.fill('Shopper');
      else if (t === 'text' && n) await el.fill('Ada Shopper');
    }
    const cb = p.locator('zitadel-login input[type=checkbox]');
    for (let j = 0; j < await cb.count(); j++) if (await cb.nth(j).isVisible() && !(await cb.nth(j).isChecked())) await cb.nth(j).check();
    const btn = p.locator('zitadel-login button[type=submit]').filter({ visible: true });
    if (!(await btn.count())) { console.log('no submit button'); break; }
    await btn.first().click();
    await dump(p, `step-${i}`);
  }
  await p.waitForTimeout(2000);
  console.log('FINAL URL', p.url());
  console.log('ACCOUNT', await p.locator('[data-testid=account-user]').innerText().catch(() => 'none'));
  await p.screenshot({ path: `${out}/final.png` });
  await p.context().storageState({ path: `${out}/state.json` });
  await b.close();
})();
