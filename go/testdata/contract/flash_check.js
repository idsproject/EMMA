// Flash message keyboard and announcement check for a running Go server
// (WCAG 2.1.1 Keyboard, 2.4.3 Focus Order, 4.1.3 Status Messages), with the
// unmodified Rails JavaScript bundle and the Go layout script
// (internal/views/layout/flash.js):
//
//   roles     a notice is role="status", an error role="alert";
//   closer    each floating message has a focusable <button type="button">
//             with an accessible name;
//   tab       when a message appears while focus is elsewhere, Tab reaches
//             its close button and the next Tab returns to the element that
//             had focus (then Tab moves on normally);
//   escape    Escape closes the message from a form field and from a grid
//             cell editor, and focus (and the edit in progress) stays;
//   click     a mouse press elsewhere closes the message.
//
// The check leaves the data unchanged (a cell edit is typed and then
// reverted). Server messages are the "Signed in as ..." notice and the "You need to sign
// in" alert; the dynamic message is the grid editor's Export notice.
//
// Usage (fixtures loaded, test sign-in enabled):
//   NODE_PATH=<dir with selenium-webdriver> CHROMEDRIVER=<path> \
//   node go/testdata/contract/flash_check.js http://localhost:8098 [manifest id]
// Exit status 0 when every check passes. `go test ./app -run TestFlashKeyboard`
// runs it against a test server when FLASH_CHECK=true.
const { Builder, By, Key } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const manifest = process.argv[3] || '4b4387f3-0755-5de4-a5a6-ffd36b4a40f5';
const dso = 'test_dso_1@one_university.edu';

let failures = 0;
function check(ok, what) {
  console.log(`${ok ? 'PASS' : 'FAIL'} ${what}`);
  if (!ok) failures++;
}

const state = `
  const fc = document.querySelector('.flash-messages');
  const items = fc ? [...fc.children].filter(e => e.classList.contains('flash')) : [];
  const visible = !!fc && fc.classList.contains('visible') && items.length > 0 &&
    getComputedStyle(fc).visibility !== 'hidden';
  const c = items[0] && items[0].querySelector('.closer');
  const a = document.activeElement;
  return {
    visible, count: items.length,
    roles: items.map(i => (i.classList.contains('alert') ? 'alert:' : 'notice:') + i.getAttribute('role')),
    closer: c ? { tag: c.tagName, type: c.getAttribute('type'), name: c.getAttribute('aria-label') || c.textContent,
                  tabIndex: c.tabIndex, shown: c.getClientRects().length > 0 } : null,
    active: a ? (a.id || a.tagName + '.' + a.className) : null,
    activeIsCloser: !!c && a === c,
    activeValue: a && 'value' in a ? a.value : null,
  };`;

async function settle(d, ms = 300) { await d.sleep(ms); }
async function st(d) { return d.executeScript(state); }
async function press(d, key) { await d.actions().sendKeys(key).perform(); await settle(d, 200); }

async function signIn(d, user) {
  await d.manage().deleteAllCookies();
  await d.get(base + '/users/sign_in');
  if (user) await d.get(base + '/users/sign_in_as?id=' + encodeURIComponent(user));
}

(async () => {
  const opts = new chrome.Options().addArguments('--headless=new', '--no-sandbox', '--window-size=1280,1024');
  const d = await new Builder().forBrowser('chrome').setChromeOptions(opts)
    .setChromeService(new chrome.ServiceBuilder(process.env.CHROMEDRIVER)).build();
  try {
    // Server messages: the "You need to sign in" alert on the sign-in page
    // (signed out, after /manifest/new) and the "Signed in as" notice on the
    // dashboard. On each: role, close button, Tab to it and back, Escape from
    // a form field or link.
    const server = [
      ['sign-in alert', null, '/manifest/new', 'alert:alert'],
      ['dashboard notice', dso, null, 'notice:status'],
    ];
    let s;
    for (const [label, user, page, role] of server) {
      await signIn(d, user);
      if (page) await d.get(base + page);
      await settle(d, 1500);
      const where = label + ' ' + (await d.getCurrentUrl()).replace(base, '');
      s = await st(d);
      check(s.visible && s.roles.includes(role), `${where}: ${role.replace(':', ' role=')} (${JSON.stringify(s.roles)})`);
      check(!!s.closer && s.closer.tag === 'BUTTON' && s.closer.type === 'button' && s.closer.tabIndex >= 0 &&
            s.closer.shown && /\S/.test(s.closer.name) && s.closer.name !== '\u2716',
            `${where}: close button is a named, focusable button (${JSON.stringify(s.closer)})`);
      const field = await d.executeScript(`
        const f = [...document.querySelectorAll('main input:not([type=hidden]):not([type=checkbox]):not([type=radio]):not([type=submit]), main textarea, main a[href]')]
          .find(e => e.getClientRects().length > 0);
        if (!f) return null;
        if (!f.id) f.id = 'flash-check-target';
        f.focus(); return f.id;`);
      await settle(d, 200);
      await press(d, Key.TAB);
      s = await st(d);
      check(s.activeIsCloser, `${where}: Tab from #${field} reaches the close button (active ${s.active})`);
      await press(d, Key.TAB);
      s = await st(d);
      check(s.active === field, `${where}: next Tab returns to #${field} (active ${s.active})`);
      await press(d, Key.TAB);
      s = await st(d);
      check(!s.activeIsCloser, `${where}: a further Tab moves on (active ${s.active})`);
      await d.executeScript('document.getElementById(arguments[0]).focus();', field);
      await press(d, Key.ESCAPE);
      s = await st(d);
      check(!s.visible, `${where}: Escape in #${field} closes the message`);
      check(s.active === field, `${where}: focus stays in #${field} (active ${s.active})`);
    }

    // Dynamic notice on the grid editor (Export).
    await signIn(d, dso);
    await d.get(base + '/manifest/edit/' + manifest);
    await settle(d, 2500);
    await d.executeScript('const fc = document.querySelector(".flash-messages"); [...fc.querySelectorAll(".closer")].forEach(c => c.click());');
    await settle(d);
    const exportFlash = 'document.querySelector(".export-button").click();';
    await d.executeScript(exportFlash);
    await settle(d, 500);
    s = await st(d);
    check(s.visible && s.roles.includes('notice:status'), `grid: dynamic notice role=status (${JSON.stringify(s.roles)})`);
    // The page returns focus elsewhere (here the title Edit button).
    await d.executeScript('document.querySelector("button.title-edit").focus();');
    await settle(d, 200);
    await press(d, Key.TAB);
    s = await st(d);
    check(s.activeIsCloser, `grid: Tab from the title Edit button reaches the close button (active ${s.active})`);
    await press(d, Key.TAB);
    s = await st(d);
    check(/title-edit/.test(s.active || ''), `grid: next Tab returns to the title Edit button (active ${s.active})`);
    // Enter on the close button (where shared/flash.js puts focus) closes the
    // message and leaves focus on an element, not <body>.
    await d.executeScript(exportFlash);
    await settle(d, 500);
    s = await st(d);
    check(s.visible && s.activeIsCloser, `grid: a new message focuses its close button (active ${s.active})`);
    await press(d, Key.ENTER);
    s = await st(d);
    check(!s.visible && s.active && !/^BODY/.test(s.active),
      `grid: Enter on the close button closes it and keeps a focused element (active ${s.active})`);

    // Escape inside a grid cell editor: a message is shown, focus is in a
    // grid cell (keyboard), Enter opens the editor, the user types, Escape.
    await d.executeScript(exportFlash);
    await settle(d, 500);
    await d.executeScript('document.querySelector("#cell-Title-1").focus();');
    await settle(d, 200);
    await press(d, Key.ENTER);
    await settle(d, 500);
    let editor = await d.executeScript('const e = document.activeElement; return e && e.id === "edit-Title-1" ? e.id : (e && (e.id || e.tagName));');
    check(editor === 'edit-Title-1', `grid: Enter opened the cell editor with the message shown (active ${editor})`);
    if (editor === 'edit-Title-1') {
      const original = await d.executeScript('return document.activeElement.value;');
      await press(d, ' kept');
      s = await st(d);
      check(s.visible, 'grid: message still shown while editing a cell');
      await press(d, Key.ESCAPE);
      s = await st(d);
      check(!s.visible, 'grid: Escape in the cell editor closes the message');
      check(s.active === 'edit-Title-1' && (s.activeValue || '').includes('kept'),
        `grid: focus and the edit stay in the cell editor (active ${s.active}, value ${JSON.stringify(s.activeValue)})`);
      // Put the original text back so leaving the editor changes nothing.
      await d.executeScript('const e = document.activeElement; e.value = arguments[0]; e.dispatchEvent(new Event("input", { bubbles: true }));', original);
      await press(d, Key.ESCAPE);
      s = await st(d);
      check(s.active !== 'edit-Title-1', `grid: a second Escape reaches the grid and leaves the editor (active ${s.active})`);
    }

    // Mouse press elsewhere.
    await d.executeScript(exportFlash);
    await settle(d, 500);
    await d.findElement(By.css('main h1, main .heading')).click();
    await settle(d, 300);
    s = await st(d);
    check(!s.visible, 'grid: a click elsewhere closes the message');
  } finally {
    await d.quit();
  }
  console.log(`FAILURES ${failures}`);
  process.exit(failures === 0 ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(2); });
