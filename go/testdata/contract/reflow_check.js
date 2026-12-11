// Reflow, focus-obscured and field-overflow check for the slice 1 to 6 pages of a
// running Go server (WCAG 2.2 1.4.10 Reflow, 2.4.11 Focus Not Obscured).
//
// Each page is loaded at 1280x1024 (100%), at the CSS viewport a 1920x1080
// or 1280x1024 display has at 200% zoom, and at the 320 CSS px width of 400%
// zoom. On each one:
//
//   (a) header: no two parts of the header (logo, tagline, deployment
//       notice, user name, help, sign-in/out, nav links, page controls)
//       overlap;
//   (b) scroll button: the floating scroll-to-top / scroll-down button
//       covers no link, button, form control, label or table cell, at the
//       top, middle and bottom of the page, and never covers the focused
//       element while tabbing through the page with the keyboard;
//   (d) account controls: the header control area (help, user name,
//       sign in/out) is at the upper right, on the same row as the logo,
//       and does not overlap the deployment notice or tagline;
//   (c) no horizontal page scrolling and no content past the right edge
//       of the viewport, except inside a box that scrolls on its own (wide
//       data tables);
//   (e) form field overflow: in a .form-fields grid no field box (label
//       or value) overlaps another, no content of a field box is painted
//       above or below it or over another field unless a box inside the
//       field scrolls or clips it (the fixed-height checkbox lists), and no
//       checkbox-list item shows a list bullet;
//   (f) pager and grid: every pager (.pagination-controls) shows its links
//       on one row with no label broken inside a word, and on the manifest
//       grid editor the grid has a usable size (at least 90% of its
//       container's width; header row plus a data row visible, or 65% of
//       a viewport too short for that) and starts
//       directly under the button/pager row. The manifest and search pages
//       are also loaded at the desktop sizes 1280x720, 1366x768 and
//       1536x864 (a Windows desktop with display scaling).
//
// Usage (the slice 1-3 fixtures loaded, test sign-in enabled):
//   NODE_PATH=<dir with selenium-webdriver> CHROMEDRIVER=<path to chromedriver> \
//   node go/testdata/contract/reflow_check.js http://localhost:8098 \
//     <one id> <edit_example id> <delete_example id>
// Exit status 0 when no problem is found. `go test ./app -run TestReflow`
// runs it against a test server when REFLOW_CHECK=true.
const { Builder, Key } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const base = process.argv[2] || 'http://localhost:8098';
const oneId = process.argv[3] || '980190962';
const editId = process.argv[4] || '336732200';
const deleteId = process.argv[5] || '220024780';
const maxTabs = Number(process.env.REFLOW_MAX_TABS || 400);
// Optional filters while debugging: REFLOW_PAGES / REFLOW_VIEWPORTS (regexps).
const pageFilter = new RegExp(process.env.REFLOW_PAGES || '');
const viewportFilter = new RegExp(process.env.REFLOW_VIEWPORTS || '');

const viewports = [
  { name: '1280x1024 at 100%', width: 1280, height: 1024, scale: 1 },
  { name: '1920x1080 at 200%', width: 960, height: 540, scale: 2 },
  { name: '1280x1024 at 200%', width: 640, height: 512, scale: 2 },
  { name: '1280x1024 at 400%', width: 320, height: 256, scale: 4 },
  { name: '1280x720 at 100%', width: 1280, height: 720, scale: 1, only: /^\/(manifest|search)/ },
  { name: '1366x768 at 100%', width: 1366, height: 768, scale: 1, only: /^\/(manifest|search)/ },
  { name: '1536x864 at 100%', width: 1536, height: 864, scale: 1, only: /^\/(manifest|search)/ },
];

const adm = 'test_adm@virginia.edu';
const man = 'test_man_1@one_university.edu';
const dso = 'test_dso_1@one_university.edu';
const pages = [
  // slice 1
  [null, '/health/run_state'],
  [null, '/system_unavailable'],
  [null, '/health/run_state?modal=true'],
  // slice 2
  [null, '/users/sign_in'],
  [null, '/users/sign_in_local'],
  [null, '/users/password/new'],
  [null, '/users/password/edit?reset_password_token=x'],
  [null, '/users/new'],
  [adm, '/health/run_state'],
  [adm, '/account/list_all'],
  [adm, '/account/show_current'],
  [adm, '/account/new'],
  [adm, '/account/edit_current'],
  [adm, '/account/show_select'],
  [adm, '/account/edit_select'],
  [adm, '/account/delete_select'],
  [adm, `/account/edit/${editId}`],
  [adm, `/account/delete/${deleteId}`],
  [man, '/account/list_org'],
  [man, `/account/show/${editId}`],
  [dso, '/account/edit_current'],
  [dso, '/users/edit'],
  // slice 3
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
  // slice 4 (needs EMMA_INDEX_URL: seeded emma-index or the test fake)
  [null, '/search?title=man'],
  [null, '/search/direct?title=man'],
  [null, '/search/advanced'],
  [null, '/search?title=man&repository=bogus'],
  [dso, '/search/direct?title=man'],
  [adm, '/search_call'],
  [adm, '/search_call/787258272'],
  // slice 5
  [dso, '/upload/list_own'],
  [dso, '/upload/list_org'],
  [adm, '/upload/list_all'],
  [dso, `/upload/show/${deleteId}`],
  [null, `/upload/show/${deleteId}`],
  [dso, '/upload/show_select'],
  [dso, '/upload/edit_select'],
  [dso, '/upload/delete_select'],
  [dso, '/upload/new'],
  [dso, `/upload/edit/${editId}`],
  [dso, `/upload/delete/${deleteId}`],
  [dso, `/upload/check/${deleteId}?modal=true`],
  [adm, '/upload/admin'],
  [adm, `/account/show/${process.argv[6] || '934429272'}`],
  // slice 6 (the grid editor is a wide data table that scrolls on its own)
  [dso, '/manifest/list_own'],
  [dso, '/manifest/show/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5'],
  [dso, '/manifest/edit_select'],
  [dso, '/manifest/new'],
  [dso, '/manifest/edit/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5'],
  [dso, '/manifest/remit/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5'],
  [dso, '/manifest/delete/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5'],
  [dso, '/manifest_item/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5'],
  // slice 8 placeholders (until HomeController is translated)
  [null, '/home/welcome'],
  [dso, '/home/welcome'],
  [dso, '/home/dashboard'],
];

// Browser-side helpers, installed on every page as window.__reflow.
const helpers = `
window.__reflow = (() => {
  const shown = (e) => {
    const r = e.getBoundingClientRect();
    if (r.width < 1 || r.height < 1) return false;
    for (let n = e; n && n.nodeType === 1; n = n.parentElement) {
      const cs = getComputedStyle(n);
      if (cs.display === 'none' || cs.visibility === 'hidden' || cs.opacity === '0') return false;
    }
    return true;
  };
  const overlap = (a, b) => {
    const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
    const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
    return w > 0.5 && h > 0.5;
  };
  // The part of e's box not clipped away by an overflow box around it (cells
  // of a table scrolled sideways in its own box).
  const clipped = (e) => {
    const r = e.getBoundingClientRect();
    let { left, top, right, bottom } = r;
    for (let n = e.parentElement; n && n !== document.documentElement; n = n.parentElement) {
      const cs = getComputedStyle(n);
      if (cs.position === 'fixed') break;
      if (cs.overflowX !== 'visible' || cs.overflowY !== 'visible') {
        const c = n.getBoundingClientRect();
        if (cs.overflowX !== 'visible') { left = Math.max(left, c.left); right = Math.min(right, c.right); }
        if (cs.overflowY !== 'visible') { top = Math.max(top, c.top); bottom = Math.min(bottom, c.bottom); }
      }
    }
    return { left, top, right, bottom };
  };
  // True when the scroll button is painted on top of part of e: hit-test a
  // grid of points in the intersection of the two boxes, so content painted
  // above the button (popups, the floating flash) does not count.
  const under = (e, b) => {
    const re = clipped(e), rb = b.getBoundingClientRect();
    if (!overlap(re, rb)) return false;
    const l = Math.max(re.left, rb.left), r = Math.min(re.right, rb.right);
    const t = Math.max(re.top, rb.top), btm = Math.min(re.bottom, rb.bottom);
    for (const fx of [0.1, 0.5, 0.9]) {
      for (const fy of [0.1, 0.5, 0.9]) {
        const hit = document.elementFromPoint(l + (r - l) * fx, t + (btm - t) * fy);
        if (hit && (hit === b || b.contains(hit))) return true;
      }
    }
    return false;
  };
  const name = (e) => {
    let s = e.tagName.toLowerCase();
    if (e.id) s += '#' + e.id;
    const cls = (typeof e.className === 'string') ? e.className.trim() : '';
    if (cls) s += '.' + cls.split(/\\s+/).join('.');
    const txt = (e.innerText || e.value || '').trim().replace(/\\s+/g, ' ').slice(0, 30);
    return txt ? s + ' "' + txt + '"' : s;
  };
  const box = (r) => '[' + [r.left, r.top, r.right, r.bottom].map(Math.round).join(',') + ']';
  const button = () => {
    const b = document.querySelector('.scroll-to-top');
    return (b && !b.classList.contains('hidden') && shown(b)) ? b : null;
  };
  const HEADER_PARTS = [
    '.layout-banner .logo', '.layout-banner .tagline',
    '.layout-banner .notice-area > *', '.layout-banner .control-area > *',
    '.layout-navbar .links > :not([aria-hidden])', '.layout-navbar .dev-controls',
    '.page-controls > .label', '.page-controls .controls > *',
  ].join(', ');
  const CONTENT = [
    'a[href]', 'button', 'input:not([type=hidden])', 'select', 'textarea',
    '[tabindex]:not([tabindex="-1"])', '[role=button]', 'label', 'td', 'th',
  ].join(', ');
  return {
    // (a) parts of the header that overlap each other.
    header() {
      const parts = [...document.querySelectorAll(HEADER_PARTS)].filter(shown);
      const out = [];
      for (let i = 0; i < parts.length; i++) {
        for (let j = i + 1; j < parts.length; j++) {
          const a = parts[i], b = parts[j];
          if (a.contains(b) || b.contains(a)) continue;
          const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect();
          if (overlap(ra, rb)) out.push('header overlap: ' + name(a) + ' ' + box(ra) + ' and ' + name(b) + ' ' + box(rb));
        }
      }
      return out;
    },
    // (d) the account controls stay at the upper right on the logo row.
    controls() {
      const ca = document.querySelector('.layout-banner .control-area');
      const logo = document.querySelector('.layout-banner .logo');
      const banner = document.querySelector('.layout-banner');
      if (!ca || !logo || !banner || !shown(ca)) return [];
      const rc = ca.getBoundingClientRect(), rl = logo.getBoundingClientRect(), rb = banner.getBoundingClientRect();
      const out = [];
      const style = getComputedStyle(banner);
      const padRight = parseFloat(style.paddingRight) || 0;
      if (rb.right - padRight - rc.right > 2) out.push('controls not at the right edge: ' + box(rc) + ' in ' + box(rb));
      if (rc.top > rl.bottom || rc.bottom < rl.top) out.push('controls not on the logo row: ' + box(rc) + ' logo ' + box(rl));
      for (const e of document.querySelectorAll('.layout-banner .notice-area > *, .layout-banner .tagline')) {
        if (shown(e) && overlap(rc, e.getBoundingClientRect())) out.push('controls overlap ' + name(e));
      }
      return out;
    },
    // (b) content under the scroll button at the current scroll position.
    covered() {
      const b = button();
      if (!b) return [];
      const rb = b.getBoundingClientRect();
      return [...document.querySelectorAll(CONTENT)]
        .filter(e => e !== b && !b.contains(e) && shown(e) && under(e, b))
        .map(e => 'scroll button ' + box(rb) + ' covers ' + name(e) + ' ' + box(e.getBoundingClientRect()));
    },
    // (b) the focused element under the scroll button.
    focusCovered() {
      const f = document.activeElement;
      const b = button();
      if (!b || !f || f === document.body || f === b) return null;
      const rf = f.getBoundingClientRect(), rb = b.getBoundingClientRect();
      return under(f, b) ? 'scroll button ' + box(rb) + ' covers focused ' + name(f) + ' ' + box(rf) : null;
    },
    focusKey() {
      const f = document.activeElement;
      return (!f || f === document.body) ? null : name(f) + '@' + [...document.querySelectorAll('*')].indexOf(f);
    },
    // (e) form fields that overflow their box or overlap each other.
    overflow() {
      const out = [];
      const within = (e, box) => {
        // e's box clipped by the scrolling/clipping boxes between it and box.
        const r = e.getBoundingClientRect();
        let { left, top, right, bottom } = r;
        for (let n = e.parentElement; n && n !== box.parentElement; n = n.parentElement) {
          const cs = getComputedStyle(n);
          const c = n.getBoundingClientRect();
          if (cs.overflowX !== 'visible') { left = Math.max(left, c.left); right = Math.min(right, c.right); }
          if (cs.overflowY !== 'visible') { top = Math.max(top, c.top); bottom = Math.min(bottom, c.bottom); }
        }
        return { left, top, right, bottom };
      };
      const leaf = (e) => ['INPUT', 'SELECT', 'TEXTAREA', 'BUTTON', 'IMG', 'svg', 'LI'].includes(e.tagName) ||
        [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim() !== '');
      for (const grid of document.querySelectorAll('.form-fields')) {
        if (!shown(grid)) continue;
        // Field boxes in the grid flow (Select2 keeps the original <select>
        // as a 1px visually hidden element, positioned out of the flow).
        const boxes = [...grid.children].filter(e => shown(e) &&
          !e.classList.contains('select2-hidden-accessible') &&
          !['absolute', 'fixed'].includes(getComputedStyle(e).position));
        for (let i = 0; i < boxes.length; i++) {
          for (let j = i + 1; j < boxes.length; j++) {
            const ra = boxes[i].getBoundingClientRect(), rb = boxes[j].getBoundingClientRect();
            if (overlap(ra, rb)) out.push('field overlap: ' + name(boxes[i]) + ' ' + box(ra) + ' and ' + name(boxes[j]) + ' ' + box(rb));
          }
        }
        for (const fb of boxes) {
          const rf = fb.getBoundingClientRect();
          for (const e of fb.querySelectorAll('*')) {
            if (!leaf(e) || !shown(e)) continue;
            if (e.closest('.select2-container--open, .select2-dropdown')) continue; // popup
            const r = within(e, fb);
            if (r.right <= r.left || r.bottom <= r.top) continue; // scrolled out of view
            // Painted above or below its own field box (into the rows
            // around it), or over another field.
            if (r.top < rf.top - 1 || r.bottom > rf.bottom + 1) {
              out.push('field overflow: ' + name(e) + ' ' + box(r) + ' outside ' + name(fb) + ' ' + box(rf));
              continue;
            }
            const other = boxes.find(b => b !== fb && overlap(r, b.getBoundingClientRect()));
            if (other) out.push('field overflow: ' + name(e) + ' ' + box(r) + ' over ' + name(other));
          }
        }
        for (const li of grid.querySelectorAll('.menu.multi li')) {
          const cs = getComputedStyle(li);
          if (cs.display === 'list-item' && cs.listStyleType !== 'none') out.push('list bullet: ' + name(li));
        }
      }
      return out.slice(0, 50);
    },
    // (f) pagers on one row; the manifest grid has a usable size directly
    // under the button/pager row.
    pager() {
      const out = [];
      for (const nav of document.querySelectorAll('.pagination-controls')) {
        if (!shown(nav)) continue;
        const links = [...nav.querySelectorAll('.first, .prev, .next, .last')].filter(shown);
        const tops = links.map(e => e.getBoundingClientRect().top);
        const lh = parseFloat(getComputedStyle(nav).lineHeight) || 24;
        const r = nav.getBoundingClientRect();
        if (tops.length && Math.max(...tops) - Math.min(...tops) > 4) out.push('pager links on several rows: ' + name(nav) + ' ' + box(r));
        if (r.height > 2.5 * lh) out.push('pager taller than one row: ' + name(nav) + ' ' + box(r));
        for (const l of nav.querySelectorAll('.label')) {
          if (!shown(l)) continue;
          const range = document.createRange(); range.selectNodeContents(l);
          if (range.getClientRects().length > 1) out.push('pager label broken across lines: ' + name(l));
        }
      }
      const grid = document.querySelector('table.manifest_item-grid');
      if (grid && shown(grid)) {
        const g = grid.getBoundingClientRect();
        const c = grid.parentElement.getBoundingClientRect();
        if (g.width < 0.9 * c.width) out.push('grid narrower than its container: ' + box(g) + ' in ' + box(c));
        const head = grid.querySelector('tr.head > *');
        const row = grid.querySelector('tr.manifest_item-grid-item:not(.head):not(.hidden) > *');
        const need = (head ? head.getBoundingClientRect().height : 0) + (row ? row.getBoundingClientRect().height : 0);
        // At 400% zoom the viewport is only 256 CSS px tall and the grid is
        // limited to 80vh (Rails), so there it must fill at least 65% of
        // the viewport height (80vh less its border and scroll bar) instead.
        if (!row || grid.clientHeight < Math.min(need, 0.65 * innerHeight) - 1) out.push('grid shorter than its header row and a data row: ' + box(g));
        const top = grid.parentElement.querySelector('.pagination-top');
        if (top) {
          const t = top.getBoundingClientRect();
          const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
          if (g.top - t.bottom > 3 * rem) out.push('grid starts ' + Math.round(g.top - t.bottom) + 'px below the button/pager row');
        }
      }
      return out;
    },
    // (c) horizontal page scrolling and content past the right edge.
    reflow() {
      const html = document.documentElement;
      const width = html.clientWidth;
      const out = [];
      if (html.scrollWidth > width + 1) out.push('horizontal page scrolling: scrollWidth ' + html.scrollWidth + ' > ' + width);
      const scroller = (e) => {
        for (let n = e.parentElement; n && n !== document.body; n = n.parentElement) {
          const ox = getComputedStyle(n).overflowX;
          if (ox === 'auto' || ox === 'scroll') return true;
        }
        return false;
      };
      const leaf = (e) => ['INPUT', 'SELECT', 'TEXTAREA', 'BUTTON', 'IMG', 'svg'].includes(e.tagName) ||
        [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim() !== '');
      const seen = new Set();
      for (const e of document.body.querySelectorAll('*')) {
        if (!leaf(e) || !shown(e) || scroller(e)) continue;
        if (e.closest('.skip-nav')) continue; // off-screen until focused
        const r = e.getBoundingClientRect();
        if (r.right > width + 1 || r.left < -1) {
          const s = 'past the viewport edge (' + width + '): ' + name(e) + ' ' + box(r);
          if (!seen.has(s)) { seen.add(s); out.push(s); }
        }
      }
      return out;
    },
  };
})();`;

async function settle(driver) {
  // Let scroll handlers (scroll-to-top button) and layout run.
  await driver.executeAsyncScript('const cb = arguments[0]; requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(cb, 30)));');
}

async function checkPage(driver) {
  const problems = [];
  await driver.executeScript(helpers);
  problems.push(...await driver.executeScript('return __reflow.header()'));
  problems.push(...await driver.executeScript('return __reflow.controls()'));
  problems.push(...await driver.executeScript('return __reflow.reflow()'));
  problems.push(...await driver.executeScript('return __reflow.overflow()'));
  problems.push(...await driver.executeScript('return __reflow.pager()'));
  for (const pos of ['top', 'middle', 'bottom']) {
    await driver.executeScript(`const m = document.documentElement.scrollHeight - innerHeight;
      window.scrollTo(0, ${pos === 'top' ? 0 : pos === 'middle' ? 'Math.round(m / 2)' : 'm'});`);
    await settle(driver);
    for (const p of await driver.executeScript('return __reflow.covered()')) problems.push(`${p} (scrolled to ${pos})`);
  }
  // Keyboard pass: Tab through the page from the top.
  await driver.executeScript('window.scrollTo(0, 0); document.activeElement && document.activeElement.blur();');
  await settle(driver);
  const seen = new Set();
  for (let i = 0; i < maxTabs; i++) {
    await driver.actions().sendKeys(Key.TAB).perform();
    await settle(driver);
    const key = await driver.executeScript('return __reflow.focusKey()');
    if (key === null || seen.has(key)) break;
    seen.add(key);
    const p = await driver.executeScript('return __reflow.focusCovered()');
    if (p) problems.push(`${p} (Tab ${i + 1})`);
  }
  return problems;
}

(async () => {
  const opts = new chrome.Options().addArguments('--headless=new', '--no-sandbox', '--window-size=1280,1024');
  const service = new chrome.ServiceBuilder(process.env.CHROMEDRIVER);
  const driver = await new Builder().forBrowser('chrome').setChromeOptions(opts).setChromeService(service).build();
  let total = 0;
  try {
    for (const vp of viewports) {
      if (!viewportFilter.test(vp.name)) continue;
      await driver.sendDevToolsCommand('Emulation.setDeviceMetricsOverride',
        { width: vp.width, height: vp.height, deviceScaleFactor: vp.scale, mobile: false });
      let current;
      for (const [user, page] of pages) {
        if (!pageFilter.test(page) || (vp.only && !vp.only.test(page))) continue;
        if (user !== current) {
          await driver.manage().deleteAllCookies();
          await driver.get(base + '/users/sign_in');
          if (user) await driver.get(base + '/users/sign_in_as?id=' + encodeURIComponent(user));
          current = user;
        }
        await driver.get(base + page);
        await settle(driver);
        const problems = await checkPage(driver);
        total += problems.length;
        console.log(`${problems.length} problems: ${page} (${user || 'signed out'}) at ${vp.name} [${vp.width}x${vp.height} CSS px]`);
        for (const p of problems.slice(0, 10)) console.log('  ' + p);
        if (problems.length > 10) console.log(`  ... and ${problems.length - 10} more`);
      }
    }
  } finally {
    await driver.quit();
  }
  console.log(`TOTAL ${total}`);
  process.exit(total === 0 ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(2); });
