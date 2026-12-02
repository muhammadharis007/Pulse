/**
 * Pulse SDK — Lightweight browser analytics
 * Include this script and call Pulse.init({ apiKey, serverUrl }) to start tracking.
 */
(function (root, factory) {
  if (typeof module === "object" && module.exports) {
    module.exports = factory();
  } else {
    root.Pulse = factory();
  }
})(typeof self !== "undefined" ? self : this, function () {
  "use strict";

  var _config = null;
  var _queue = [];
  var _flushTimer = null;
  var FLUSH_INTERVAL = 100; // ms debounce

  /**
   * Initialize the Pulse SDK.
   * @param {Object} opts
   * @param {string} opts.apiKey      - Your project API key (pk_...)
   * @param {string} opts.serverUrl   - Pulse server URL (e.g. http://localhost:8080)
   * @param {boolean} [opts.autoTrack=true] - Auto-track page views, errors, and clicks
   */
  function init(opts) {
    if (!opts || !opts.apiKey || !opts.serverUrl) {
      console.error("[Pulse] init() requires { apiKey, serverUrl }");
      return;
    }

    _config = {
      apiKey: opts.apiKey,
      serverUrl: opts.serverUrl.replace(/\/+$/, ""),
      autoTrack: opts.autoTrack !== false,
    };

    if (_config.autoTrack) {
      _trackPageView();
      _trackErrors();
      _trackClicks();
    }

    console.log("[Pulse] Initialized — tracking to " + _config.serverUrl);
  }

  /**
   * Track a custom event.
   * @param {string} type - Event type (e.g. "signup", "purchase")
   * @param {Object} [payload] - Optional extra data
   */
  function track(type, payload) {
    if (!_config) {
      console.warn("[Pulse] Not initialized. Call Pulse.init() first.");
      return;
    }

    var event = {
      type: type,
      path: window.location.pathname,
      payload: payload || {},
    };

    // Try to get a user identifier
    var userId = _getUserId();
    if (userId) {
      event.user_id = userId;
    }

    _queue.push(event);
    _scheduleFlush();
  }

  /**
   * Identify the current user (stored in sessionStorage).
   * @param {string} userId
   */
  function identify(userId) {
    if (userId) {
      try {
        sessionStorage.setItem("_pulse_uid", userId);
      } catch (e) {
        // sessionStorage unavailable
      }
    }
  }

  // ── Internal ──────────────────────────────────────────

  function _getUserId() {
    try {
      return sessionStorage.getItem("_pulse_uid") || null;
    } catch (e) {
      return null;
    }
  }

  function _trackPageView() {
    track("page_view", {
      title: document.title,
      referrer: document.referrer,
      url: window.location.href,
    });

    // Track SPA navigation via History API
    var origPushState = history.pushState;
    history.pushState = function () {
      origPushState.apply(this, arguments);
      track("page_view", {
        title: document.title,
        url: window.location.href,
      });
    };

    window.addEventListener("popstate", function () {
      track("page_view", {
        title: document.title,
        url: window.location.href,
      });
    });
  }

  function _trackErrors() {
    window.addEventListener("error", function (e) {
      track("error", {
        message: e.message,
        filename: e.filename,
        lineno: e.lineno,
        colno: e.colno,
      });
    });

    window.addEventListener("unhandledrejection", function (e) {
      track("error", {
        message: e.reason ? e.reason.toString() : "Unhandled Promise Rejection",
        type: "unhandled_rejection",
      });
    });
  }

  function _trackClicks() {
    document.addEventListener(
      "click",
      function (e) {
        var target = e.target;
        // Only track clicks on interactive elements
        var tagName = target.tagName.toLowerCase();
        if (
          tagName === "a" ||
          tagName === "button" ||
          target.getAttribute("role") === "button" ||
          target.closest("a") ||
          target.closest("button")
        ) {
          var el = target.closest("a") || target.closest("button") || target;
          track("click", {
            tag: el.tagName.toLowerCase(),
            text: (el.textContent || "").trim().substring(0, 100),
            id: el.id || undefined,
            href: el.href || undefined,
          });
        }
      },
      true
    );
  }

  function _scheduleFlush() {
    if (_flushTimer) return;
    _flushTimer = setTimeout(_flush, FLUSH_INTERVAL);
  }

  function _flush() {
    _flushTimer = null;
    if (!_config || _queue.length === 0) return;

    // Send each event individually (simple and reliable)
    var events = _queue.splice(0);
    events.forEach(function (event) {
      _send(event);
    });
  }

  function _send(event) {
    var url = _config.serverUrl + "/events";
    var body = JSON.stringify(event);

    // Use sendBeacon for page unload, fetch otherwise
    if (navigator.sendBeacon && document.visibilityState === "hidden") {
      var blob = new Blob([body], { type: "application/json" });
      navigator.sendBeacon(url, blob);
      return;
    }

    fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-API-Key": _config.apiKey,
      },
      body: body,
      keepalive: true,
    }).catch(function (err) {
      console.warn("[Pulse] Failed to send event:", err.message);
    });
  }

  // Flush remaining events before page unload
  if (typeof window !== "undefined") {
    window.addEventListener("visibilitychange", function () {
      if (document.visibilityState === "hidden") {
        _flush();
      }
    });
  }

  return {
    init: init,
    track: track,
    identify: identify,
  };
});
