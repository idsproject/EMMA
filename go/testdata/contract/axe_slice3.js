// Runs axe-core (tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa) on the
// slice 3 pages (organizations and enrollment) of a running Go server, signing in through the test sign-in
// route (EMMA_TEST_SIGN_IN=true) for the signed-in pages.
//
// Usage:
//   NODE_PATH=<dir with selenium-webdriver and axe-core> \
//   CHROMEDRIVER=<path to chromedriver> \
//   node go/testdata/contract/axe_slice3.js http://localhost:8098 <one id> <edit_example id> <delete_example id>
const fs = require('fs');
const path = require('path');
const { Builder } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const oneId = process.argv[3];
const editId = process.argv[4];
const deleteId = process.argv[5];
const axeSource = fs.readFileSync(path.join(require.resolve('axe-core'), '..', 'axe.min.js'), 'utf8');
const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

const adm = 'test_adm@virginia.edu';
const man = 'test_man_1@one_university.edu';
const dso = 'test_dso_1@one_university.edu';
const pages = [
  [null, '/enrollment/new'],
  [adm, '/org/list_all'],
  [adm, `/org/show/${oneId}`],
  [adm, '/org/show_select'],
  [adm, '/org/edit_select'],
  [adm, '/org/delete_select'],
  [adm, '/org/new'],
  [adm, `/org/edit/${editId}`],
  [adm, `/org/delete/${deleteId}`],
  [adm, '/enrollment'],
  [adm, `/enrollment/show/${oneId}`],
  [adm, '/enrollment/show_select'],
  [adm, '/enrollment/edit_select'],
  [adm, '/enrollment/delete_select'],
  [adm, '/enrollment/new'],
  [adm, `/enrollment/edit/${oneId}`],
  [adm, `/enrollment/delete/${deleteId}`],
  [man, '/org/show_current'],
  [man, '/org/edit_current'],
  [man, '/org/show_select'],
  [dso, '/org/show_current'],
  [dso, '/enrollment/new'],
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
      await driver.get(base + page);
      const title = await driver.getTitle();
      await driver.executeScript(axeSource);
      const result = await driver.executeAsyncScript(
        'const cb = arguments[arguments.length - 1];' +
        'axe.run(document, {runOnly: {type: "tag", values: arguments[0]}}).then(r => cb(r.violations.map(v => ({id: v.id, impact: v.impact, nodes: v.nodes.map(n => n.target.join(" "))})))).catch(e => cb([{id: "error", nodes: [String(e)]}]));',
        tags);
      total += result.length;
      console.log(`${result.length} violations: ${page} (${user || "signed out"}) [${title}]`);
      for (const v of result) {
        console.log(`  ${v.id} [${v.impact}] ${v.nodes.slice(0, 5).join(' | ')}`);
      }
    }
  } finally {
    await driver.quit();
  }
  console.log(`TOTAL ${total}`);
  process.exit(total === 0 ? 0 : 1);
})();
