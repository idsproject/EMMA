// upload-status.js (Go service addition; not part of the compiled Rails
// bundle). Announces the progress of the Uppy uploader of the upload
// entry form to assistive technology: changes to .uploaded-filename and
// the Uppy informer are copied into the form's role="status" region, and
// upload errors into its role="alert" region.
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

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
  document.addEventListener('turbolinks:load', init);
})();
