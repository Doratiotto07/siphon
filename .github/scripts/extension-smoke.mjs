#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";

const ROOT = process.cwd();
const errors = [];

function read(rel) {
  const full = path.join(ROOT, rel);
  if (!fs.existsSync(full)) {
    errors.push(`[MISSING_FILE] ${rel} nao encontrado`);
    return "";
  }
  return fs.readFileSync(full, "utf8");
}

// 1. Validate every getElementById("...") in popup.js exists in popup.html
const popupHtml = read("extension/popup/popup.html");
const popupJs = read("extension/popup/popup.js");
if (popupHtml && popupJs) {
  const htmlIds = new Set();
  for (const m of popupHtml.matchAll(/\bid="([^"]+)"/g)) {
    htmlIds.add(m[1]);
  }
  for (const m of popupJs.matchAll(/document\.getElementById\("([^"]+)"\)/g)) {
    const id = m[1];
    if (!htmlIds.has(id)) {
      errors.push(`[BROKEN_DOM_ID] popup.js referencia #${id}, mas ele nao existe em popup.html`);
    }
  }
}

// 2. Validate every chrome.runtime.sendMessage({ type: "..." }) matches service_worker.js
const swJs = read("extension/background/service_worker.js");
const overlayJs = read("extension/content/overlay.js");
if (swJs) {
  const handled = new Set();
  for (const m of swJs.matchAll(/message\.type\s*===\s*"([^"]+)"/g)) {
    handled.add(m[1]);
  }
  for (const [label, src] of [
    ["popup.js", popupJs],
    ["overlay.js", overlayJs]
  ]) {
    if (!src) continue;
    for (const m of src.matchAll(/\btype:\s*"([A-Z][A-Z0-9_]+)"/g)) {
      const msgType = m[1];
      if (!handled.has(msgType)) {
        errors.push(`[BROKEN_MESSAGE] ${label} envia "${msgType}", mas service_worker.js nao tem handler para ela`);
      }
    }
  }
}

// 3. Validate manifest.json permissions and CSP safety (no unsafe-eval / remote code)
const manifestRaw = read("extension/manifest.json");
if (manifestRaw) {
  let manifest;
  try {
    manifest = JSON.parse(manifestRaw);
  } catch (err) {
    errors.push(`[INVALID_JSON] extension/manifest.json invalido: ${err.message}`);
  }
  if (manifest) {
    if (manifest.manifest_version !== 3) {
      errors.push(`[MANIFEST_V3] manifest_version deve ser 3 (encontrado: ${manifest.manifest_version})`);
    }
    const csp = JSON.stringify(manifest.content_security_policy || "");
    if (/unsafe-eval/i.test(csp)) {
      errors.push("[UNSAFE_CSP] manifest.json nao pode conter unsafe-eval");
    }
    const requiredPerms = ["activeTab", "scripting", "downloads", "storage"];
    const perms = new Set(manifest.permissions || []);
    for (const p of requiredPerms) {
      if (!perms.has(p)) {
        errors.push(`[MISSING_PERMISSION] manifest.json precisa da permissao "${p}"`);
      }
    }
  }
}

// 4. Validate CSS does not accidentally drop [hidden] fix in popup.css
const popupCss = read("extension/popup/popup.css");
if (popupCss && !/\[hidden\]\s*\{[^}]*display\s*:\s*none\s*!important/i.test(popupCss)) {
  errors.push("[CSS_REGRESSION] popup.css precisa manter [hidden] { display: none !important; }");
}

if (errors.length > 0) {
  console.error("EXTENSION SMOKE CHECK FALHOU:");
  for (const e of errors) console.error("  - " + e);
  process.exit(1);
}

console.log("Extension Smoke Check OK: DOM IDs, mensagens do service worker, permissoes MV3 e CSS validados.");
