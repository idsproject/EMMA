// Runs axe-core (tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa) on the
// slice 6 pages (manifest lists, details, menus, grid editor, submission
// page, removal page, manifest item pages, account/org pages with their
// manifests section) of a running Go server at 100%, 200% and 400% zoom
// (CSS viewports 1280x1024, 640x512 and 320x256), signing in through the
// test sign-in route (EMMA_TEST_SIGN_IN=true), with the fixtures loaded.
// The grid editor and the submission page are also checked with the lookup
// and submission modals open; run the server with WORLDCAT_ENABLED=true
// for the lookup controls.
//
// Usage:
//   NODE_PATH=<dir with selenium-webdriver and axe-core> \
//   CHROMEDRIVER=<path to chromedriver> \
//   node go/testdata/contract/axe_slice6.js http://localhost:8097 [<manifest id> <item id> <test_dso_1 id> <org id>]
const fs = require('fs');
const path = require('path');
const { Builder } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const mid = process.argv[3] || '4b4387f3-0755-5de4-a5a6-ffd36b4a40f5';
const itemId = process.argv[4] || '1017031995';
const dsoId = process.argv[5] || '934429272';
const oneId = process.argv[6] || '980190962';
const axeSource = fs.readFileSync(path.join(require.resolve('axe-core'), '..', 'axe.min.js'), 'utf8');
const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
const viewports = [
  { name: '100%', width: 1280, height: 1024, scale: 1 },
  { name: '200%', width: 640, height: 512, scale: 2 },
  { name: '400%', width: 320, height: 256, scale: 4 },
];

const adm = 'test_adm@virginia.edu';
const dso = 'test_dso_1@one_university.edu';
const staff = 'test_staff_1@one_university.edu';
const pages = [
  [dso, '/manifest/list_own'],
  [dso, '/manifest/list_org'],
  [adm, '/manifest/list_all'],
  [dso, `/manifest/show/${mid}`],
  [dso, '/manifest/show_select'],
  [dso, '/manifest/edit_select'],
  [dso, '/manifest/delete_select'],
  [dso, '/manifest/remit_select'],
  [dso, '/manifest/new'],
  [dso, `/manifest/edit/${mid}`],
  [dso, `/manifest/remit/${mid}`],
  [dso, `/manifest/delete/${mid}`],
  [dso, `/manifest_item/${mid}`],
  [dso, `/manifest_item/${mid}/${itemId}`],
  [dso, `/manifest_item/new/${mid}`],
  [staff, '/manifest/list_own'],
  [adm, `/account/show/${dsoId}`],
  [adm, `/org/show/${oneId}`],
  // with a modal open (the toggle is clicked before the check)
  [dso, `/manifest/remit/${mid}#open:.monitor-button`],
  // with a lookup service enabled (WORLDCAT_ENABLED=true): the row Lookup
  // buttons, the lookup modal, and the entry form's Lookup button
  [dso, `/manifest/edit/${mid}#open:.icon[data-action=lookup]`],
  [dso, '/upload/new'],
];

(async () => {
  const opts = new chrome.Options().addArguments('--headless=new', '--no-sandbox', '--window-size=1280,1024');
  const service = new chrome.ServiceBuilder(process.env.CHROMEDRIVER);
  const driver = await new Builder().forBrowser('chrome').setChromeOptions(opts).setChromeService(service).build();
  let total = 0;
  let current = undefined;
  try {
    for (const [user, page] of pages) {
      if (user !== current) {
        await driver.manage().deleteAllCookies();
        await driver.get(base + '/users/sign_in');
        if (user) {
          await driver.get(base + '/users/sign_in_as?id=' + encodeURIComponent(user));
        }
        current = user;
      }
      for (const vp of viewports) {
        await driver.sendDevToolsCommand('Emulation.setDeviceMetricsOverride',
          { width: vp.width, height: vp.height, deviceScaleFactor: vp.scale, mobile: false });
        const [url, open] = page.split('#open:');
        await driver.get(base + url);
        if (open) {
          await driver.sleep(1500);
          await driver.executeScript('document.querySelector(arguments[0]).click()', open);
          await driver.sleep(1000);
        }
        const title = await driver.getTitle();
        await driver.executeScript(axeSource);
        const result = await driver.executeAsyncScript(
          'const cb = arguments[arguments.length - 1];' +
          'axe.run(document, {runOnly: {type: "tag", values: arguments[0]}}).then(r => cb(r.violations.map(v => ({id: v.id, impact: v.impact, nodes: v.nodes.map(n => n.target.join(" "))})))).catch(e => cb([{id: "error", nodes: [String(e)]}]));',
          tags);
        total += result.length;
        console.log(`${result.length} violations: ${page} (${user || 'signed out'}) at ${vp.name} [${title}]`);
        for (const v of result) {
          console.log(`  ${v.id} [${v.impact}] ${v.nodes.slice(0, 5).join(' | ')}`);
        }
      }
    }
  } finally {
    await driver.quit();
  }
  console.log(`TOTAL ${total}`);
  process.exit(total === 0 ? 0 : 1);
})();
