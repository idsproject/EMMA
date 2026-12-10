// upload-status.js (Go service addition; not part of the compiled Rails
// bundle). Announces the progress of the Uppy uploader of the upload
// entry form to assistive technology: changes to .uploaded-filename and
// the Uppy informer are copied into the form's role="status" region, and
// upload errors into its role="alert" region. It also makes sure that a
// failed upload is reported with a plain sentence, never with the raw
// response or an internal Uppy message (see below).
(function () {
  'use strict';

  function text(el) {
    return (el && el.textContent || '').replace(/\s+/g, ' ').trim();
  }

  function init() {
    var status = document.getElementById('upload-status');
    var alert  = document.getElementById('upload-alert');
    if (!status || !alert) { return; }
    var form = status.closest('form') || document;
    var last = '';

    function announce(region, msg) {
      if (msg && msg !== last) {
        last = msg;
        region.textContent = msg;
      }
    }

    function update() {
      var name = form.querySelector('.uploaded-filename');
      if (name && name.classList.contains('complete')) {
        announce(status, 'Upload complete: ' + text(name.querySelector('.filename')));
      }
      var progress = form.querySelector('.uppy-ProgressBar, .uppy-StatusBar-statusPrimary');
      if (progress && text(progress)) {
        announce(status, text(progress));
      }
      var error = form.querySelector('.uppy-Informer p, .uppy-StatusBar.is-error');
      if (error && text(error)) {
        announce(alert, text(error));
      }
    }

    new MutationObserver(update).observe(form.closest('.file-data-container') || form, {
      subtree: true, childList: true, characterData: true,
      attributes: true, attributeFilter: ['class']
    });
  }

  // Plain messages for failed uploads. The EMMA endpoint answers a failure
  // with {"message": "<sentence>"}, which the uploader shows. A response
  // that is not such JSON (an error page from the gateway, a redirect to
  // an HTML page) would be shown as raw text or as Uppy's own parsing
  // error, so the response of a failed POST /upload/upload is replaced
  // with a plain message before the uploader reads it.
  var UPLOAD_PATH = /\/upload\/upload(\?|$)/;

  function plainMessage(status) {
    switch (status) {
      case 401: return 'Your session has ended. Please sign in again, then reload the page.';
      case 404: return 'This form has expired. Please reload the page.';
      case 413: return 'This file is too large to upload.';
      default:  return 'The upload failed. Please try again.';
    }
  }

  function hasMessage(body) {
    try {
      var data = JSON.parse(body);
      return !!(data && typeof data.message === 'string' && data.message.trim());
    } catch (_e) {
      return false;
    }
  }

  function define(xhr, prop, value) {
    Object.defineProperty(xhr, prop, { configurable: true, get: function () { return value; } });
  }

  function override(xhr, status, message) {
    var body = JSON.stringify({ message: message });
    define(xhr, 'responseText', body);
    define(xhr, 'response', xhr.responseType === 'json' ? JSON.parse(body) : body);
    if (status !== xhr.status) {
      // A redirect followed to another page reports 200: report the
      // failure so the uploader does not try to read it as file data.
      define(xhr, 'status', status);
      define(xhr, 'statusText', '');
    }
  }

  if (!XMLHttpRequest.prototype.__emmaUploadMessages) {
    XMLHttpRequest.prototype.__emmaUploadMessages = true;
    var open = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function (method, url) {
      this.__emmaUpload = String(method).toUpperCase() === 'POST' && UPLOAD_PATH.test(String(url));
      return open.apply(this, arguments);
    };
    var send = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.send = function () {
      var xhr = this;
      if (xhr.__emmaUpload) {
        // readystatechange (DONE) is dispatched before the load handler
        // the uploader uses.
        xhr.addEventListener('readystatechange', function () {
          if (xhr.readyState !== 4) { return; }
          var status = xhr.status;
          var redirected = xhr.responseURL && !UPLOAD_PATH.test(xhr.responseURL);
          var failed = (status >= 400) || (status >= 200 && status < 300 && redirected);
          if (!failed) { return; }
          var text = '';
          try { text = xhr.responseText; } catch (_e) { text = ''; }
          if (redirected) {
            override(xhr, 404, plainMessage(404));
          } else if (!hasMessage(text)) {
            override(xhr, status, plainMessage(status));
          }
        });
      }
      return send.apply(this, arguments);
    };
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
  document.addEventListener('turbolinks:load', init);
})();
