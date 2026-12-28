#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";

const ROOT = process.cwd();
const IGNORED_DIRS = new Set([".git", "node_modules", "bin", "dist"]);
const TEXT_EXTS = new Set([
  ".go", ".js", ".mjs", ".cjs", ".ts", ".json", ".yml", ".yaml",
  ".sh", ".ps1", ".cmd", ".bat", ".html", ".css", ".md", ".txt"
]);

// Patterns that indicate malware, droppers, sabotage, or accidental secret leaks.
const RULES = [
  {
    id: "DESTRUCTIVE_UNIX_RM",
    label: "Comando destrutivo (rm -rf em raiz/home)",
    regex: /\brm\s+-[a-zA-Z]*r[a-zA-Z]*f[a-zA-Z]*\s+(\/(\s|$|\*)|~\/|\$HOME(\/|\s|$))/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "DESTRUCTIVE_WIN_DEL",
    label: "Comando destrutivo Windows (rd/del/format)",
    regex: /(\brd\s+\/s\s+\/q\s+[a-z]:\\|\bformat\s+[a-z]:|\bRemove-Item\b[^\n]*-Recurse[^\n]*\$env:USERPROFILE)/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "FORK_BOMB",
    label: "Fork bomb detectada",
    regex: /:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:/,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "PIPE_TO_SHELL",
    label: "Execucao remota perigosa (curl/wget | sh/bash)",
    regex: /\b(curl|wget)\b[^\n|]*\|\s*(sudo\s+)?(sh|bash|zsh|pwsh|powershell)\b/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "ENCODED_POWERSHELL",
    label: "PowerShell ofuscado (-EncodedCommand / Invoke-Expression)",
    regex: /(\bpowershell\b[^\n]*-(enc|encodedcommand)\b|\bInvoke-Expression\b|\bIEX\s*\()/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "CERTUTIL_DROPPER",
    label: "Dropper Windows (certutil -urlcache)",
    regex: /\bcertutil\b[^\n]*-urlcache/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "REVERSE_SHELL",
    label: "Padrao de reverse shell",
    regex: /(\/dev\/tcp\/[0-9a-zA-Z.-]+\/\d+|\bnc\s+(-e|--exec)\s+\/bin\/(sh|bash))/i,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "JS_OBFUSCATED_EXEC",
    label: "Execucao dinamica/ofuscada em JavaScript (eval/atob/new Function)",
    regex: /(\beval\s*\(|\bnew\s+Function\s*\(|atob\s*\(\s*['"][A-Za-z0-9+/=]{40,})/,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  },
  {
    id: "HARDCODED_SECRET",
    label: "Possivel token/chave secreta exposta",
    regex: /(ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|gk_live_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----)/,
    ignoreFiles: [".github/scripts/security-guard.mjs"]
  }
];

function walk(dir, out = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (IGNORED_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (entry.isFile()) out.push(full);
  }
  return out;
}

const findings = [];

// 1. Malware / sabotage / secret pattern scan
for (const file of walk(ROOT)) {
  const rel = path.relative(ROOT, file).replace(/\\/g, "/");
  const ext = path.extname(file).toLowerCase();
  if (!TEXT_EXTS.has(ext)) continue;

  const content = fs.readFileSync(file, "utf8");
  const lines = content.split(/\r?\n/);

  for (const rule of RULES) {
    if (rule.ignoreFiles.includes(rel)) continue;
    lines.forEach((line, idx) => {
      if (rule.regex.test(line)) {
        findings.push(`[${rule.id}] ${rel}:${idx + 1} - ${rule.label}`);
      }
    });
  }
}

// 2. Validate extension manifest, scripts and PNG icon integrity (broken images)
const manifestPath = path.join(ROOT, "extension", "manifest.json");
if (!fs.existsSync(manifestPath)) {
  findings.push("[MISSING_FILE] extension/manifest.json nao encontrado");
} else {
  const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
  if (manifest.manifest_version !== 3) {
    findings.push(`[MANIFEST_VERSION] Esperado manifest_version 3, encontrado ${manifest.manifest_version}`);
  }

  const assetRefs = new Set();
  if (manifest.background?.service_worker) assetRefs.add(manifest.background.service_worker);
  if (manifest.action?.default_popup) assetRefs.add(manifest.action.default_popup);
  for (const p of Object.values(manifest.icons || {})) assetRefs.add(p);
  for (const p of Object.values(manifest.action?.default_icon || {})) assetRefs.add(p);
  for (const cs of manifest.content_scripts || []) {
    for (const js of cs.js || []) assetRefs.add(js);
    for (const css of cs.css || []) assetRefs.add(css);
  }

  const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  for (const ref of assetRefs) {
    const full = path.join(ROOT, "extension", ref);
    if (!fs.existsSync(full)) {
      findings.push(`[BROKEN_ASSET] extension/${ref} referenciado no manifest.json nao existe`);
      continue;
    }
    const buf = fs.readFileSync(full);
    if (buf.length === 0) {
      findings.push(`[EMPTY_ASSET] extension/${ref} esta vazio (0 bytes)`);
      continue;
    }
    if (ref.toLowerCase().endsWith(".png")) {
      if (buf.length < 24 || !buf.subarray(0, 8).equals(PNG_MAGIC)) {
        findings.push(`[CORRUPT_IMAGE] extension/${ref} nao e um PNG valido`);
      } else {
        const w = buf.readUInt32BE(16);
        const h = buf.readUInt32BE(20);
        if (w === 0 || h === 0) {
          findings.push(`[CORRUPT_IMAGE] extension/${ref} tem dimensoes invalidas (${w}x${h})`);
        }
      }
    }
  }
}

// 3. Check relative links and images in README.md / README.en.md
const mdLinkRe = /!?\[[^\]]*\]\(([^)#?\s]+)(?:[?#][^)]*)?\)/g;
for (const mdName of ["README.md", "README.en.md"]) {
  const mdPath = path.join(ROOT, mdName);
  if (!fs.existsSync(mdPath)) continue;
  const text = fs.readFileSync(mdPath, "utf8");
  let match;
  while ((match = mdLinkRe.exec(text)) !== null) {
    const target = match[1];
    if (/^(https?:|mailto:|#)/i.test(target)) continue;
    const resolved = path.resolve(ROOT, target);
    if (!fs.existsSync(resolved)) {
      findings.push(`[BROKEN_LINK] ${mdName} -> "${target}" nao existe`);
    }
  }
}

if (findings.length > 0) {
  console.error("SECURITY/INTEGRITY GUARD FALHOU:");
  for (const f of findings) console.error("  - " + f);
  process.exit(1);
}

console.log("Security Guard OK: nenhum padrao malicioso, imagem quebrada ou link invalido encontrado.");
