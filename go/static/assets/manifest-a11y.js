// manifest-a11y.js (Go service addition; not part of the compiled Rails
// bundle). Accessibility support for the manifest grid editor and the
// submission page, which the Rails scripts render without it:
//
// - lookup modal: the editable field values that lookup-modal.js builds
//   (".lookup-entries .row textarea[data-field]") get an accessible name
//   from their column heading;
// - lookup progress: the services being searched and the lookup notice are
//   announced in the modal's role="status" region (.lookup-status);
// - submission page: changes of an item's step status
//   (.submission-status-grid status cells) are announced in
//   #submission-announce (the counts are a polite live region already);
// - grid editor: the result of a save or cancel (.comm-status) is spoken by
//   its role="status" region; the row controls keep their visible labels.
(function () {
  'use strict';

  function text(el) {
    return (el && el.textContent || '').replace(/\s+/g, ' ').trim();
  }

  // Lookup modal entry fields.
  function labelLookupFields(root) {
    var list = root.querySelectorAll('.lookup-entries textarea[data-field], .lookup-entries input[type=text][data-field]');
    list.forEach(function (field) {
      if (field.hasAttribute('aria-label') || field.hasAttribute('aria-labelledby') || field.labels && field.labels.length) {
        return;
      }
      var name  = field.getAttribute('data-field');
      var entries = field.closest('.lookup-entries');
      var head  = entries && entries.querySelector('.row.head [data-field="' + name + '"]');
      var label = text(head) || name.replace(/^[a-z]+_/, '').replace(/([a-z])([A-Z])/g, '$1 $2');
      field.setAttribute('aria-label', label);
    });
    // The row selection radios: "Select <row tag>" (the tag column).
    root.querySelectorAll('.lookup-entries .selection input[type=radio]').forEach(function (radio, i) {
      if (radio.hasAttribute('aria-label') || radio.labels && radio.labels.length) { return; }
      var row = radio.closest('.row');
      var tag = row && row.querySelector('[data-field=tag]');
      radio.setAttribute('aria-label', 'Select ' + (text(tag) || 'row ' + (i + 1)));
    });
  }

  // Submission step status changes.
  function watchSubmission(grid, region) {
    var labels = {};
    try { labels = JSON.parse(grid.getAttribute('data-labels') || '{}'); } catch (e) { labels = {}; }
    var headings = {};
    grid.querySelectorAll('tr.head [aria-colindex]').forEach(function (th) {
      headings[th.getAttribute('aria-colindex')] = text(th.querySelector('.text')) || text(th);
    });
    var pending = [];
    var timer = null;
    function flush() {
      timer = null;
      if (pending.length) {
        region.textContent = pending.slice(-5).join('. ');
        pending = [];
      }
    }
    function statusOf(cell) {
      for (var cls in labels) {
        if (Object.prototype.hasOwnProperty.call(labels, cls) && cell.classList.contains(cls)) {
          return labels[cls];
        }
      }
      return '';
    }
    var seen = new WeakMap();
    grid.querySelectorAll('td.status').forEach(function (cell) { seen.set(cell, statusOf(cell)); });
    new MutationObserver(function (changes) {
      changes.forEach(function (c) {
        var cell = c.target;
        if (!(cell instanceof Element) || !cell.matches('td.status')) { return; }
        var now = statusOf(cell);
        if (now && now !== seen.get(cell)) {
          seen.set(cell, now);
          var n = cell.getAttribute('data-number');
          var step = headings[cell.getAttribute('aria-colindex')] || '';
          pending.push('Item ' + n + ' ' + step + ': ' + now);
          if (!timer) { timer = setTimeout(flush, 750); }
        }
      });
    }).observe(grid, { attributes: true, attributeFilter: ['class'], subtree: true });
  }

  function init() {
    if (!document.body || document.body.hasAttribute('data-manifest-a11y')) { return; }
    document.body.setAttribute('data-manifest-a11y', 'true');
    var lookup = document.querySelector('.lookup-popup');
    if (lookup) {
      new MutationObserver(function () { labelLookupFields(lookup); })
        .observe(lookup, { childList: true, subtree: true });
      labelLookupFields(lookup);
    }
    var grid = document.querySelector('.submission-status-grid');
    var region = document.getElementById('submission-announce');
    if (grid && region) {
      watchSubmission(grid, region);
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
  document.addEventListener('turbolinks:load', init);
}());
