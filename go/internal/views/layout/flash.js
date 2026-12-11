/*
 * Go layout script for flash messages, emitted inline after the application
 * bundle on full and modal pages (the compiled Rails JavaScript is copied
 * unmodified; shared/flash.js still builds, shows and closes the messages).
 *
 * - Roles by type (WCAG 4.1.3 Status Messages): notices are role="status",
 *   errors role="alert". A notice added after the page has loaded is
 *   re-filled once so the status region announces it.
 * - The close button is a type="button" element with a name.
 * - Tab (WCAG 2.1.1, 2.4.3): the floating flash sits before <main> in the
 *   DOM, and the page often returns focus to the control that caused the
 *   message (a Lookup button, a grid cell), so Tab never reached the close
 *   button. When a floating message appears while focus is elsewhere, the
 *   next Tab or Shift+Tab moves to its close button; Tab or Shift+Tab from
 *   the (last) close button returns to the element that had focus, once
 *   per message.
 * - Escape closes the floating messages wherever focus is (a form field, a
 *   grid cell editor, a modal), before the field, grid or modal sees the
 *   key, so they keep their state and focus stays where it was. A mouse
 *   press outside a message also closes them. Closing clicks each message's
 *   close button so shared/flash.js runs its own close logic.
 */
(function () {
    "use strict";
    if (window.__emmaFlashA11y) { return; }
    window.__emmaFlashA11y = true;

    var CONTAINER = ".flash-messages";
    var returnTo  = null;  // last focused element outside the messages
    var visited   = false; // the Tab detour was taken for the current messages
    var swallowEscapeUp = false;
    var loaded    = false;
    var observed  = null;

    function container() { return document.querySelector(CONTAINER); }
    function floating(fc) { return !!fc && !fc.classList.contains("inline"); }
    function items(fc) {
        return fc ? Array.prototype.filter.call(fc.children, function (e) {
            return e.classList.contains("flash");
        }) : [];
    }
    function showing(fc) {
        return floating(fc) && fc.classList.contains("visible") && items(fc).length > 0;
    }
    function closers(fc) {
        return items(fc).map(function (i) { return i.querySelector(".closer"); })
            .filter(function (c) { return !!c; });
    }
    function inside(fc, el) { return !!fc && !!el && fc.contains(el); }
    function usable(el) {
        return !!el && el.isConnected && el !== document.body &&
            el !== document.documentElement && typeof el.focus === "function";
    }
    function focusOn(el) {
        try { el.focus({ preventScroll: true }); } catch (_e) { el.focus(); }
    }

    function roleFor(item) {
        return (item.classList.contains("alert") || item.classList.contains("error")) ? "alert" : "status";
    }

    function fixItem(fc, item) {
        var role = roleFor(item);
        if (item.getAttribute("role") !== role) { item.setAttribute("role", role); }
        if (role === "status") { item.setAttribute("aria-atomic", "true"); }
        var c = item.querySelector(".closer");
        if (c) {
            var label = (fc && fc.getAttribute("data-closer-label")) || "Close";
            if (c.tagName === "BUTTON" && c.getAttribute("type") !== "button") { c.setAttribute("type", "button"); }
            if (c.tagName !== "BUTTON") {
                if (!c.hasAttribute("role")) { c.setAttribute("role", "button"); }
                if (!c.hasAttribute("tabindex")) { c.setAttribute("tabindex", "0"); }
            }
            if (c.getAttribute("aria-label") !== label) { c.setAttribute("aria-label", label); }
            if (!c.hasAttribute("title")) { c.setAttribute("title", label); }
        }
    }

    // Re-fill a notice added after load so its (now existing) status region
    // announces it.
    function announce(item) {
        if (roleFor(item) !== "status") { return; }
        var text = item.querySelector(".text") || item;
        var html = text.innerHTML;
        text.innerHTML = "";
        setTimeout(function () { if (text.innerHTML === "") { text.innerHTML = html; } }, 100);
    }

    // Close every message. With focus on a close button, the buttons are
    // clicked so shared/flash.js closes the messages and returns focus to
    // the control that caused them (its "refocus" option). With focus
    // elsewhere (a field, a grid cell editor) the messages are removed here
    // instead, so that "refocus" does not pull focus away from where the
    // user is working.
    function closeAll() {
        var fc = container();
        if (!fc) { return; }
        var hadFocus = inside(fc, document.activeElement);
        items(fc).forEach(function (item) {
            var c = item.querySelector(".closer");
            if (hadFocus && c) { c.click(); }
            if (item.isConnected) { item.remove(); }
        });
        if (fc.classList.contains("visible") && items(fc).length === 0) {
            fc.classList.remove("visible");
            fc.setAttribute("aria-hidden", "true");
        }
        var active = document.activeElement;
        if (hadFocus && !usable(active) && usable(returnTo) && !inside(fc, returnTo)) {
            focusOn(returnTo);
        }
        visited = false;
    }

    function onFocusIn(event) {
        var fc = container();
        if (!inside(fc, event.target)) { returnTo = event.target; }
    }

    function onKeyDown(event) {
        var fc = container();
        if (!showing(fc)) { return; }
        var key = event.key;
        var mods = event.ctrlKey || event.altKey || event.metaKey;
        if (key === "Escape" && !mods && !event.shiftKey) {
            event.preventDefault();
            event.stopImmediatePropagation();
            swallowEscapeUp = true;
            closeAll();
        } else if (key === "Tab" && !mods) {
            var list = closers(fc);
            if (list.length === 0) { return; }
            var i = list.indexOf(document.activeElement);
            if (i >= 0) {
                var next = event.shiftKey ? i - 1 : i + 1;
                if (next >= 0 && next < list.length) {
                    event.preventDefault();
                    focusOn(list[next]);
                } else if (usable(returnTo) && !inside(fc, returnTo)) {
                    event.preventDefault();
                    visited = true;
                    focusOn(returnTo);
                }
            } else if (!visited && !inside(fc, document.activeElement)) {
                event.preventDefault();
                event.stopImmediatePropagation();
                if (usable(document.activeElement)) { returnTo = document.activeElement; }
                focusOn(event.shiftKey ? list[list.length - 1] : list[0]);
            }
        }
    }

    function onKeyUp(event) {
        if (event.key === "Escape" && swallowEscapeUp) {
            swallowEscapeUp = false;
            event.preventDefault();
            event.stopImmediatePropagation();
        }
    }

    function onMouseDown(event) {
        var fc = container();
        if (!showing(fc)) { return; }
        var t = event.target;
        var inItem = items(fc).some(function (item) { return item.contains(t); });
        if (!inItem) { closeAll(); }
    }

    // A click on a close button removes the focused button; keep the user's
    // place by returning focus to where it was before the message.
    function onClick(event) {
        var fc = container();
        var c = event.target && event.target.closest ? event.target.closest(".closer") : null;
        if (!c || !inside(fc, c)) { return; }
        setTimeout(function () {
            if (!usable(document.activeElement) && usable(returnTo) && !inside(fc, returnTo)) {
                focusOn(returnTo);
            }
        }, 0);
    }

    function onMutations(mutations) {
        var fc = container();
        if (!fc) { return; }
        items(fc).forEach(function (item) { fixItem(fc, item); });
        var added = false;
        mutations.forEach(function (m) {
            if (m.type !== "childList" || m.target !== fc) { return; }
            Array.prototype.forEach.call(m.addedNodes, function (n) {
                if (n.nodeType === 1 && n.classList.contains("flash")) {
                    added = true;
                    if (loaded) { announce(n); }
                }
            });
        });
        if (added) { visited = false; }
    }

    function setup() {
        var fc = container();
        if (!fc || fc === observed) { return; }
        observed = fc;
        items(fc).forEach(function (item) { fixItem(fc, item); });
        new MutationObserver(onMutations).observe(fc, { childList: true, subtree: true });
    }

    window.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("keyup", onKeyUp, true);
    window.addEventListener("mousedown", onMouseDown, true);
    window.addEventListener("click", onClick, true);
    document.addEventListener("focusin", onFocusIn, true);
    document.addEventListener("DOMContentLoaded", setup);
    document.addEventListener("turbolinks:load", function () { setup(); loaded = true; });
    window.addEventListener("load", function () { setup(); loaded = true; });
})();
