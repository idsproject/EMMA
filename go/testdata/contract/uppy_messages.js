// Uploader message check (slice 5 rework, problem (e)): the upload form
// must report a failed file upload with a plain sentence, never with the
// raw response or an internal Uppy message.
//
// Scenarios, each on /upload/new as test_dso_1:
//   expired   the draft entry is gone (canceled when the page was left,
//             then reached again with Back): "This form has expired..."
//   html413   a gateway answers with its own HTML error page (413)
//   json502   a gateway answers with its own JSON error (502)
//   redirect  the upload request is redirected to an HTML page
//   success   a normal upload still completes
// The gateway cases run through a local stand-in proxy.
//
// Usage (a Go server with DEPLOYMENT=local EMMA_TEST_SIGN_IN=true):
//   NODE_PATH=<dir with selenium-webdriver> CHROMEDRIVER=<path> \
//   node go/testdata/contract/uppy_messages.js http://localhost:8097
// Exit status 0 when every scenario shows the expected message.
const http = require('http');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { Builder, By } = require('selenium-webdriver');
const chrome = require('selenium-webdriver/chrome');

const target = new URL(process.argv[2] || 'http://localhost:8097');
const proxyPort = Number(process.env.UPPY_PROXY_PORT || 8089);
let mode = 'pass';

const proxy = http.createServer((req, res) => {
  if (req.method === 'POST' && req.url.startsWith('/upload/upload') && mode !== 'pass') {
    req.resume();
    if (mode === 'html413') {
      res.writeHead(413, { 'Content-Type': 'text/html' });
      return res.end('<html><body><h1>413 Request Entity Too Large</h1><img src=x onerror="window.__xss=1"></body></html>');
    }
    if (mode === 'json502') {
      res.writeHead(502, { 'Content-Type': 'application/json' });
      return res.end('{"error": "There was a problem proxying the request"}');
    }
    res.writeHead(302, { Location: '/upload/new' });
    return res.end();
  }
  const p = http.request({ host: target.hostname, port: target.port, path: req.url, method: req.method,
    headers: req.headers }, (r) => { res.writeHead(r.statusCode, r.headers); r.pipe(res); });
  req.pipe(p);
});

const scenarios = [
  { name: 'expired', mode: 'pass', cancel: true, want: 'This form has expired. Please reload the page.' },
  { name: 'html413', mode: 'html413', want: 'This file is too large to upload.' },
  { name: 'json502', mode: 'json502', want: 'The upload failed. Please try again.' },
  { name: 'redirect', mode: 'redirect', want: 'This form has expired. Please reload the page.' },
  { name: 'success', mode: 'pass', want: null },
];

(async () => {
  await new Promise((ok) => proxy.listen(proxyPort, ok));
  const base = `http://localhost:${proxyPort}`;
  const file = path.join(os.tmpdir(), 'uppy-messages.pdf');
  fs.writeFileSync(file, '%PDF-1.4\n' + 'x'.repeat(5000));
  const opts = new chrome.Options().addArguments('--headless=new', '--no-sandbox', '--window-size=1280,1024');
  const driver = await new Builder().forBrowser('chrome').setChromeOptions(opts)
    .setChromeService(new chrome.ServiceBuilder(process.env.CHROMEDRIVER)).build();
  let failures = 0;
  try {
    await driver.get(base + '/users/sign_in');
    await driver.get(base + '/users/sign_in_as?id=test_dso_1%40one_university.edu');
    for (const sc of scenarios) {
      mode = sc.mode;
      await driver.get(base + '/upload/new');
      await driver.sleep(1500);
      if (sc.cancel) {
        await driver.executeScript(`const id = document.querySelector('form.model-form').getAttribute('action').split('id=')[1];
          return fetch('/upload/cancel?id=' + id, { method: 'POST',
            headers: { 'X-CSRF-Token': document.querySelector('meta[name=csrf-token]').content } }).then(r => r.status);`);
      }
      await driver.executeScript(`window.__seen = []; new MutationObserver(() => {
        for (const e of document.querySelectorAll('.uppy-Informer, .uppy-StatusBar, .flash-messages .flash, #upload-alert, #upload-status')) {
          const t = (e.innerText || '').replace(/\\s*\\u2716\\s*$/, '').trim();
          if (t && !window.__seen.includes(t)) window.__seen.push(t);
        }}).observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });`);
      await driver.findElement(By.css('input.uppy-FileInput-input')).sendKeys(file);
      await driver.sleep(3500);
      const seen = await driver.executeScript('return window.__seen');
      const xss = await driver.executeScript('return window.__xss || 0');
      const shown = seen.filter(t => !t.startsWith('Uploading '));
      const ok = !xss && (sc.want ? shown.length > 0 && shown.every(t => t === sc.want)
                                  : shown.some(t => t.startsWith('Upload complete')));
      if (!ok) failures++;
      console.log(`${ok ? 'PASS' : 'FAIL'} ${sc.name}: ${JSON.stringify(shown)}${xss ? ' (markup executed)' : ''}`);
    }
  } finally {
    await driver.quit();
    proxy.close();
  }
  console.log(`TOTAL ${failures}`);
  process.exit(failures === 0 ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(2); });
