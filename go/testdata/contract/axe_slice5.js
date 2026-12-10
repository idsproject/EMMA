// Runs axe-core (tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa) on the
// slice 5 pages (upload lists, details, menus, entry form, removal page,
// status check, S3 admin page) and the account/org pages with their uploads
// section, of a running Go server at 100%, 200% and 400% zoom (CSS viewports 1280x1024,
// 640x512 and 320x256, as reflow_check.js), signing in through the test
// sign-in route (EMMA_TEST_SIGN_IN=true) for the signed-in pages, with the
// slice 1-5 fixtures loaded.
//
// Usage:
//   NODE_PATH=<dir with selenium-webdriver and axe-core> \
//   CHROMEDRIVER=<path to chromedriver> \
//   node go/testdata/contract/axe_slice5.js http://localhost:8098 <one id> <edit_example id> <delete_example id> <test_dso_1 id>
const fs = require('fs');
const path = require('path');
const { Builder } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const oneId = process.argv[3] || '980190962';
const editId = process.argv[4] || '336732200';
const deleteId = process.argv[5] || '220024780';
const dsoId = process.argv[6] || '934429272';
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
  [null, `/upload/show/${deleteId}`],
  [dso, '/upload/list_own'],
  [dso, '/upload/list_own?group=done'],
  [dso, '/upload/list_org'],
  [adm, '/upload/list_all'],
  [dso, `/upload/show/${deleteId}`],
  [dso, '/upload/show_select'],
  [dso, '/upload/edit_select'],
  [dso, '/upload/delete_select'],
  [dso, '/upload/new'],
  [dso, `/upload/edit/${editId}`],
  [dso, `/upload/delete/${deleteId}`],
  [dso, `/upload/check/${deleteId}?modal=true`],
  [staff, '/upload/list_own'],
  [adm, '/upload/admin'],
  [adm, `/account/show/${dsoId}`],
  [adm, `/org/show/${oneId}`],
  // slice 8 placeholders (rework of slice 5)
  [null, '/home/welcome'],
  [dso, '/home/welcome'],
  [dso, '/home/dashboard'],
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
        await driver.get(base + page);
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
