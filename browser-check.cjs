const assert = require('node:assert/strict');
const path = require('node:path');
const { chromium } = require(process.env.NEXUS_PLAYWRIGHT_MODULE || 'playwright');

(async () => {
  const origin = process.argv[2];
  assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
  const browser = await chromium.launch({channel: 'msedge', headless: true});
  try {
    async function signIn(email, password) {
      const page = await browser.newPage({viewport:{width:1280,height:900}});
      await page.goto(origin);
      await page.getByLabel('Email').fill(email);
      await page.getByLabel('Password').fill(password);
      await page.getByRole('button', {name:'Sign in'}).click();
      await page.getByRole('heading',{name:'Import audit'}).waitFor();
      return page;
    }

    const owner = await signIn('owner@nexus.local','nexus-owner-demo');
    await owner.goto(origin + '/projects/imports');
    await owner.locator('input[name=bundle]').setInputFiles(path.join(__dirname,'nexus','fixtures','native-open-project.nexus.json'));
    await owner.getByRole('button',{name:'Verify and import'}).click();
    await owner.getByRole('heading',{name:'Preserved files and lineage'}).waitFor();
    assert.ok(await owner.getByText('Manifest SHA-256:',{exact:false}).isVisible());
    const details = owner.url();
    assert.match(details, /\/projects\/imports\/[^/]+$/);

    const member = await signIn('member@nexus.local','nexus-member-demo');
    assert.equal((await member.goto(details)).status(),404);
    console.log('PASS Edge: both accounts sign in, upload via form, view provenance, deny cross-workspace access');
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode=1 });
