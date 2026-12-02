/**
 * Pulse Dashboard — app.js
 * Fetches analytics, renders charts, and streams live events via WebSocket.
 */

(function () {
  "use strict";

  // ── Configuration ──────────────────────────────────────
  const API_BASE = window.location.origin;
  const WS_URL = `ws://${window.location.host}/ws`;
  const REFRESH_INTERVAL = 30000; // 30 seconds

  // ── State ──────────────────────────────────────────────
  let currentProjectId = null;
  let ws = null;
  let wsRetryCount = 0;
  let refreshTimer = null;
  let feedEvents = [];
  const MAX_FEED_ITEMS = 100;

  // ── DOM Elements ───────────────────────────────────────
  const projectSelect = document.getElementById("project-select");
  const statTotal = document.getElementById("stat-total");
  const statToday = document.getElementById("stat-today");
  const statQuota = document.getElementById("stat-quota");
  const statWs = document.getElementById("stat-ws");
  const cacheBadge = document.getElementById("cache-badge");
  const typeBreakdown = document.getElementById("type-breakdown");
  const liveFeed = document.getElementById("live-feed");
  const feedCount = document.getElementById("feed-count");
  const wsDot = document.getElementById("ws-dot");
  const wsText = document.getElementById("ws-text");
  const apiKeyCard = document.getElementById("api-key-card");
  const apiKeyValue = document.getElementById("api-key-value");

  // ── Initialize ─────────────────────────────────────────
  document.addEventListener("DOMContentLoaded", () => {
    loadProjects();
    connectWebSocket();

    projectSelect.addEventListener("change", (e) => {
      currentProjectId = e.target.value || null;
      if (currentProjectId) {
        refreshAnalytics();
        loadProjectDetails(currentProjectId);
        startAutoRefresh();
      } else {
        clearDashboard();
        stopAutoRefresh();
      }
    });
  });

  // ── Projects ───────────────────────────────────────────
  async function loadProjects() {
    try {
      const res = await fetch(`${API_BASE}/projects`);
      const projects = await res.json();

      projectSelect.innerHTML = '<option value="">Select a project...</option>';
      projects.forEach((p) => {
        const opt = document.createElement("option");
        opt.value = p.id;
        opt.textContent = `${p.name} (${formatNumber(p.total_events)} events)`;
        projectSelect.appendChild(opt);
      });

      // Auto-select if only one project
      if (projects.length === 1) {
        projectSelect.value = projects[0].id;
        projectSelect.dispatchEvent(new Event("change"));
      }
    } catch (err) {
      console.error("Failed to load projects:", err);
    }
  }

  async function loadProjectDetails(id) {
    try {
      const res = await fetch(`${API_BASE}/projects/${id}`);
      const project = await res.json();
      statQuota.textContent = formatNumber(project.daily_quota);
      apiKeyCard.style.display = "block";
      apiKeyValue.textContent = project.api_key;
    } catch (err) {
      console.error("Failed to load project details:", err);
    }
  }

  // ── Analytics ──────────────────────────────────────────
  window.refreshAnalytics = async function () {
    if (!currentProjectId) return;

    try {
      const res = await fetch(
        `${API_BASE}/analytics?project_id=${currentProjectId}`
      );
      const data = await res.json();
      const cacheStatus = res.headers.get("X-Cache") || "UNKNOWN";

      // Update stats
      statTotal.textContent = formatNumber(data.total_events);
      statToday.textContent = formatNumber(data.today_events);
      cacheBadge.textContent = `Cache: ${cacheStatus}`;

      // Update type breakdown
      renderTypeBreakdown(data.by_type);

      // Render timeline chart
      renderTimelineChart(data.by_hour);
    } catch (err) {
      console.error("Failed to fetch analytics:", err);
    }
  };

  function renderTypeBreakdown(byType) {
    if (!byType || Object.keys(byType).length === 0) {
      typeBreakdown.innerHTML =
        '<div class="loading-state"><span>No events yet</span></div>';
      return;
    }

    const maxCount = Math.max(...Object.values(byType));
    const icons = {
      page_view: "👁",
      error: "⚠️",
      click: "👆",
    };

    typeBreakdown.innerHTML = Object.entries(byType)
      .sort((a, b) => b[1] - a[1])
      .map(([type, count]) => {
        const pct = maxCount > 0 ? (count / maxCount) * 100 : 0;
        const iconClass = ["page_view", "error", "click"].includes(type)
          ? type
          : "custom";
        const icon = icons[type] || "📊";
        return `
        <div class="type-row">
          <div class="type-icon ${iconClass}">${icon}</div>
          <div class="type-info">
            <div class="type-name">${type.replace(/_/g, " ")}</div>
            <div class="type-bar-bg">
              <div class="type-bar ${iconClass}" style="width: ${pct}%"></div>
            </div>
          </div>
          <div class="type-count">${formatNumber(count)}</div>
        </div>`;
      })
      .join("");
  }

  // ── Canvas Chart ───────────────────────────────────────
  function renderTimelineChart(byHour) {
    const canvas = document.getElementById("timeline-chart");
    const ctx = canvas.getContext("2d");

    // Set actual resolution
    const rect = canvas.parentElement.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    canvas.width = rect.width * dpr;
    canvas.height = rect.height * dpr;
    ctx.scale(dpr, dpr);

    const W = rect.width;
    const H = rect.height;
    const PAD = { top: 20, right: 20, bottom: 40, left: 50 };
    const chartW = W - PAD.left - PAD.right;
    const chartH = H - PAD.top - PAD.bottom;

    ctx.clearRect(0, 0, W, H);

    if (!byHour || byHour.length === 0) {
      ctx.fillStyle = "#64748b";
      ctx.font = '14px "Inter", sans-serif';
      ctx.textAlign = "center";
      ctx.fillText("No data for the last 24 hours", W / 2, H / 2);
      return;
    }

    const counts = byHour.map((b) => b.count);
    const maxVal = Math.max(...counts, 1);

    // Grid lines
    ctx.strokeStyle = "rgba(255,255,255,0.05)";
    ctx.lineWidth = 1;
    for (let i = 0; i <= 4; i++) {
      const y = PAD.top + (chartH / 4) * i;
      ctx.beginPath();
      ctx.moveTo(PAD.left, y);
      ctx.lineTo(W - PAD.right, y);
      ctx.stroke();

      // Y-axis labels
      const val = Math.round(maxVal - (maxVal / 4) * i);
      ctx.fillStyle = "#64748b";
      ctx.font = '11px "Inter", sans-serif';
      ctx.textAlign = "right";
      ctx.fillText(formatNumber(val), PAD.left - 8, y + 4);
    }

    // Draw gradient area
    const gradient = ctx.createLinearGradient(0, PAD.top, 0, H - PAD.bottom);
    gradient.addColorStop(0, "rgba(99, 102, 241, 0.3)");
    gradient.addColorStop(1, "rgba(99, 102, 241, 0.0)");

    ctx.beginPath();
    ctx.moveTo(PAD.left, H - PAD.bottom);

    for (let i = 0; i < counts.length; i++) {
      const x = PAD.left + (chartW / Math.max(counts.length - 1, 1)) * i;
      const y = PAD.top + chartH - (counts[i] / maxVal) * chartH;

      if (i === 0) ctx.lineTo(x, y);
      else {
        // Smooth curve
        const prevX =
          PAD.left + (chartW / Math.max(counts.length - 1, 1)) * (i - 1);
        const prevY =
          PAD.top + chartH - (counts[i - 1] / maxVal) * chartH;
        const cpx = (prevX + x) / 2;
        ctx.bezierCurveTo(cpx, prevY, cpx, y, x, y);
      }
    }

    ctx.lineTo(
      PAD.left + (chartW / Math.max(counts.length - 1, 1)) * (counts.length - 1),
      H - PAD.bottom
    );
    ctx.closePath();
    ctx.fillStyle = gradient;
    ctx.fill();

    // Draw line
    ctx.beginPath();
    for (let i = 0; i < counts.length; i++) {
      const x = PAD.left + (chartW / Math.max(counts.length - 1, 1)) * i;
      const y = PAD.top + chartH - (counts[i] / maxVal) * chartH;

      if (i === 0) ctx.moveTo(x, y);
      else {
        const prevX =
          PAD.left + (chartW / Math.max(counts.length - 1, 1)) * (i - 1);
        const prevY =
          PAD.top + chartH - (counts[i - 1] / maxVal) * chartH;
        const cpx = (prevX + x) / 2;
        ctx.bezierCurveTo(cpx, prevY, cpx, y, x, y);
      }
    }
    ctx.strokeStyle = "#6366f1";
    ctx.lineWidth = 2.5;
    ctx.stroke();

    // Draw dots
    for (let i = 0; i < counts.length; i++) {
      const x = PAD.left + (chartW / Math.max(counts.length - 1, 1)) * i;
      const y = PAD.top + chartH - (counts[i] / maxVal) * chartH;

      ctx.beginPath();
      ctx.arc(x, y, 3, 0, Math.PI * 2);
      ctx.fillStyle = "#6366f1";
      ctx.fill();
      ctx.strokeStyle = "#0a0e1a";
      ctx.lineWidth = 2;
      ctx.stroke();
    }

    // X-axis labels
    const step = Math.max(1, Math.floor(counts.length / 8));
    ctx.fillStyle = "#64748b";
    ctx.font = '11px "Inter", sans-serif';
    ctx.textAlign = "center";
    for (let i = 0; i < byHour.length; i += step) {
      const x = PAD.left + (chartW / Math.max(counts.length - 1, 1)) * i;
      const label = byHour[i].hour.split("T")[1] || byHour[i].hour;
      ctx.fillText(label, x, H - PAD.bottom + 20);
    }
  }

  // ── WebSocket ──────────────────────────────────────────
  function connectWebSocket() {
    try {
      ws = new WebSocket(WS_URL);

      ws.onopen = () => {
        wsRetryCount = 0;
        wsDot.classList.remove("disconnected");
        wsText.textContent = "Connected";
        updateHealth();
      };

      ws.onmessage = (msg) => {
        try {
          const event = JSON.parse(msg.data);
          addFeedItem(event);
        } catch (e) {
          console.warn("Invalid WS message:", e);
        }
      };

      ws.onclose = () => {
        wsDot.classList.add("disconnected");
        wsText.textContent = "Disconnected";
        // Exponential backoff reconnect
        const delay = Math.min(1000 * Math.pow(2, wsRetryCount), 30000);
        wsRetryCount++;
        setTimeout(connectWebSocket, delay);
      };

      ws.onerror = () => {
        ws.close();
      };
    } catch (e) {
      console.error("WebSocket connection failed:", e);
      setTimeout(connectWebSocket, 5000);
    }
  }

  function addFeedItem(event) {
    feedEvents.unshift(event);
    if (feedEvents.length > MAX_FEED_ITEMS) {
      feedEvents = feedEvents.slice(0, MAX_FEED_ITEMS);
    }

    // Only show events for current project (or show all if none selected)
    if (currentProjectId && event.project_id != currentProjectId) return;

    const typeClass = ["page_view", "error", "click"].includes(event.type)
      ? event.type
      : "custom";
    const time = new Date(event.timestamp).toLocaleTimeString();
    const path = event.path || "—";

    const item = document.createElement("div");
    item.className = "feed-item";
    item.innerHTML = `
      <div class="feed-dot ${typeClass}"></div>
      <span class="feed-type">${event.type}</span>
      <span class="feed-path">${escapeHtml(path)}</span>
      <span class="feed-time">${time}</span>
    `;

    // Remove empty state
    const empty = liveFeed.querySelector(".feed-empty");
    if (empty) empty.remove();

    liveFeed.prepend(item);

    // Limit DOM items
    while (liveFeed.children.length > MAX_FEED_ITEMS) {
      liveFeed.removeChild(liveFeed.lastChild);
    }

    feedCount.textContent = `${Math.min(feedEvents.length, MAX_FEED_ITEMS)} events`;
  }

  // ── Health Check ───────────────────────────────────────
  async function updateHealth() {
    try {
      const res = await fetch(`${API_BASE}/health`);
      const data = await res.json();
      statWs.textContent = data.ws_clients;
    } catch (e) {
      // ignore
    }
  }

  // ── Auto Refresh ───────────────────────────────────────
  function startAutoRefresh() {
    stopAutoRefresh();
    refreshTimer = setInterval(() => {
      refreshAnalytics();
      updateHealth();
    }, REFRESH_INTERVAL);
  }

  function stopAutoRefresh() {
    if (refreshTimer) {
      clearInterval(refreshTimer);
      refreshTimer = null;
    }
  }

  // ── Create Project ─────────────────────────────────────
  window.openCreateModal = function () {
    document.getElementById("create-modal").classList.add("active");
    document.getElementById("project-name").focus();
  };

  window.closeCreateModal = function () {
    document.getElementById("create-modal").classList.remove("active");
  };

  window.createProject = async function () {
    const name = document.getElementById("project-name").value.trim();
    const quota =
      parseInt(document.getElementById("project-quota").value) || 10000;

    if (!name) {
      alert("Please enter a project name");
      return;
    }

    try {
      const res = await fetch(`${API_BASE}/projects`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name, daily_quota: quota }),
      });

      if (!res.ok) {
        const err = await res.json();
        alert("Error: " + err.error);
        return;
      }

      const project = await res.json();
      closeCreateModal();

      // Reload project list and select the new one
      await loadProjects();
      projectSelect.value = project.id;
      projectSelect.dispatchEvent(new Event("change"));
    } catch (err) {
      alert("Failed to create project: " + err.message);
    }
  };

  // ── Copy API Key ───────────────────────────────────────
  window.copyApiKey = function () {
    const key = apiKeyValue.textContent;
    navigator.clipboard
      .writeText(key)
      .then(() => {
        const btn = document.querySelector(".btn-copy");
        btn.textContent = "✓";
        setTimeout(() => (btn.textContent = "📋"), 2000);
      })
      .catch(() => {
        // Fallback
        const input = document.createElement("input");
        input.value = key;
        document.body.appendChild(input);
        input.select();
        document.execCommand("copy");
        document.body.removeChild(input);
      });
  };

  // ── Helpers ────────────────────────────────────────────
  function clearDashboard() {
    statTotal.textContent = "—";
    statToday.textContent = "—";
    statQuota.textContent = "—";
    cacheBadge.textContent = "—";
    apiKeyCard.style.display = "none";
    typeBreakdown.innerHTML =
      '<div class="loading-state"><span>Select a project</span></div>';

    const canvas = document.getElementById("timeline-chart");
    const ctx = canvas.getContext("2d");
    ctx.clearRect(0, 0, canvas.width, canvas.height);
  }

  function formatNumber(n) {
    if (n == null) return "—";
    if (n >= 1000000) return (n / 1000000).toFixed(1) + "M";
    if (n >= 1000) return (n / 1000).toFixed(1) + "K";
    return n.toLocaleString();
  }

  function escapeHtml(str) {
    const div = document.createElement("div");
    div.textContent = str;
    return div.innerHTML;
  }
})();
