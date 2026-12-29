(() => {
  "use strict";
  const frame = document.getElementById("frame");
  const status = document.getElementById("status");
  const mode = document.getElementById("mode");
  const endpoint = "session";
  const POLL_MS = 5000;
  let current = "";

  function setStatus(text, isError, title) {
    status.textContent = text;
    status.title = title || "";
    status.className = isError ? "status error" : "status";
  }

  function syncMode() {
    const full = !!document.fullscreenElement;
    mode.textContent = full ? "Switch to windowed mode" : "Enter full screen";
    mode.setAttribute("aria-label", full ? "Exit full screen and return to windowed mode" : "Enter full screen");
  }

  async function enterFull() {
    try {
      if (!document.fullscreenElement) await document.documentElement.requestFullscreen();
    } catch (e) {
      setStatus("Full screen was blocked by the browser. Use the window maximize control instead.", true);
    }
  }

  async function enterWindow() {
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
    } catch (e) {
      setStatus("Could not leave full screen. Press Escape or use the display-mode button.", true);
    }
  }

  const toggleMode = () => (document.fullscreenElement ? enterWindow() : enterFull());

  function linkLifetime(expiresAt) {
    const left = expiresAt ? Math.max(0, Math.floor((Date.parse(expiresAt) - Date.now()) / 1000)) : 0;
    return left > 0
      ? Math.floor(left / 3600) + "h " + Math.floor((left % 3600) / 60) + "m link lifetime"
      : "Link expiry reached";
  }

  async function update(force) {
    try {
      const r = await fetch(endpoint, { cache: "no-store", credentials: "same-origin" });
      if (!r.ok) throw new Error("Local viewer session unavailable");
      const d = await r.json();
      if (d.closed) throw new Error("Control Center viewer has closed");
      if (d.url && (force || d.url !== current)) {
        current = d.url;
        frame.src = current;
      }
      const time = linkLifetime(d.expiresAt);
      const display = d.displayWidth > 0
        ? " · " + (d.displayVerified ? "Verified" : "Reported") + " " + d.displayWidth + "×" + d.displayHeight
        : "";
      const warning = d.displayError ? " · Resolution warning: " + d.displayError : "";
      setStatus(
        (d.error ? d.error + " · " + time : "Connected · " + time) + display + warning,
        !!(d.error || d.displayError),
        d.displayError
      );
    } catch (e) {
      setStatus(e.message || "Connection unavailable", true);
    }
  }

  mode.addEventListener("click", toggleMode);
  document.getElementById("reconnect").addEventListener("click", () => update(true));
  document.addEventListener("fullscreenchange", syncMode);
  document.addEventListener("keydown", (e) => {
    if (e.key === "F11" || (e.altKey && e.key === "Enter")) {
      e.preventDefault();
      toggleMode();
    } else if (e.key === "Escape" && document.fullscreenElement) {
      e.preventDefault();
      enterWindow();
    }
  });

  // ---- File transfer (uploads and downloads go through the local app, never the browser's network)
  const panel = document.getElementById("filepanel");
  const drop = document.getElementById("drop");
  const pick = document.getElementById("pick");
  const log = document.getElementById("log");
  const dirInput = document.getElementById("remoteDir");

  function note(text, cls) {
    const li = document.createElement("li");
    li.textContent = text;
    if (cls) li.className = cls;
    log.prepend(li);
  }

  function togglePanel(show) {
    panel.hidden = show === undefined ? !panel.hidden : !show;
    document.getElementById("files").setAttribute("aria-expanded", String(!panel.hidden));
  }

  async function upload(file) {
    note("Uploading " + file.name + "…");
    try {
      const q = new URLSearchParams({ dir: dirInput.value.trim() || ".", name: file.name });
      const r = await fetch("files/upload?" + q, { method: "POST", body: file, headers: { "X-Requested-With": "instabox-viewer" } });
      if (!r.ok) throw new Error((await r.text()).trim() || "upload failed");
      note("Uploaded " + file.name, "ok");
    } catch (e) {
      note(file.name + ": " + (e.message || "upload failed"), "err");
    }
  }

  async function uploadAll(files) {
    for (const f of files) {
      if (f.size === 0 && !f.type && f.name.indexOf(".") < 0) { note(f.name + ": folders are not supported", "err"); continue; }
      await upload(f);
    }
  }

  document.getElementById("files").addEventListener("click", () => togglePanel());
  drop.addEventListener("click", () => pick.click());
  pick.addEventListener("change", () => { uploadAll([...pick.files]); pick.value = ""; });
  ["dragenter", "dragover"].forEach((t) => document.addEventListener(t, (e) => {
    if (!e.dataTransfer || ![...e.dataTransfer.types].includes("Files")) return;
    e.preventDefault();
    togglePanel(true);
    drop.classList.add("over");
  }));
  ["dragleave", "drop"].forEach((t) => document.addEventListener(t, (e) => {
    e.preventDefault();
    if (t === "drop" || e.target === document.documentElement) drop.classList.remove("over");
    if (t === "drop" && e.dataTransfer) uploadAll([...e.dataTransfer.files]);
  }));
  document.getElementById("download").addEventListener("click", async () => {
    const p = document.getElementById("remoteFile").value.trim();
    if (!p) { note("Enter the path of a file on the VPS", "err"); return; }
    const q = new URLSearchParams({ path: p });
    const probe = await fetch("files/download?" + q + "&check=1").catch(() => null);
    if (!probe || !probe.ok) { note(p + ": " + (probe ? (await probe.text()).trim() || "not found" : "viewer unavailable"), "err"); return; }
    const url = "files/download?" + q;
    const a = document.createElement("a");
    a.href = url; a.download = "";
    document.body.appendChild(a); a.click(); a.remove();
    note("Downloading " + p, "ok");
  });

  syncMode();
  update(true);
  setInterval(() => update(false), POLL_MS);
})();
