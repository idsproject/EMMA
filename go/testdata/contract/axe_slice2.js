// Runs axe-core (tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa) on the
// slice 2 pages of a running Go server, signing in through the test sign-in
// route (EMMA_TEST_SIGN_IN=true) for the signed-in pages.
//
// Usage:
//   NODE_PATH=<dir with selenium-webdriver and axe-core> \
//   CHROMEDRIVER=<path to chromedriver> \
//   node go/testdata/contract/axe_slice2.js http://localhost:8098 <edit_example id> <delete_example id>
const fs = require('fs');
const path = require('path');
const { Builder } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const editId = process.argv[3];
const deleteId = process.argv[4];
const axeSource = fs.readFileSync(path.join(require.resolve('axe-core'), '..', 'axe.min.js'), 'utf8');
const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

const pages = [
  [null, '/users/sign_in'],
  [null, '/users/sign_in_local'],
  [null, '/users/password/new'],
  [null, '/users/password/edit?reset_password_token=x'],
  [null, '/users/new'],
  ['test_adm@virginia.edu', '/account/list_all'],
  ['test_adm@virginia.edu', '/account/show_current'],
  ['test_adm@virginia.edu', '/account/new'],
  ['test_adm@virginia.edu', '/account/edit_current'],
  ['test_adm@virginia.edu', '/account/show_select'],
  ['test_adm@virginia.edu', '/account/edit_select'],
  ['test_adm@virginia.edu', '/account/delete_select'],
  ['test_adm@virginia.edu', `/account/edit/${editId}`],
  ['test_adm@virginia.edu', `/account/delete/${deleteId}`],
  ['test_man_1@one_university.edu', '/account/list_org'],
  ['test_man_1@one_university.edu', `/account/show/${editId}`],
  ['test_dso_1@one_university.edu', '/account/edit_current'],
  ['test_dso_1@one_university.edu', '/users/edit'],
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
