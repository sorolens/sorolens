// Offline isolated build smoke harness for @sorolens/extension.
//
// Stages only the extension's own source tree into a temporary directory
// outside the monorepo checkout, runs both Chrome and Firefox builds there,
// verifies every manifest / HTML / local JS entry point resolves inside each
// built bundle, and cleans up the staging directory in a finally block.
//
// Usage: node scripts/smoke-isolated.mjs

import { execFileSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  statSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const DEFAULT_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

export const TARGETS = ["chrome", "firefox"];

/** Files and directories staged into the isolated build directory. */
export const STAGED_ENTRIES = [
  "package.json",
  "manifest.json",
  "manifest.firefox.json",
  join("scripts", "build.mjs"),
  "src",
];

function toPosix(p) {
  return p.split(sep).join("/");
}

function isInside(baseDir, candidatePath) {
  const rel = relative(baseDir, candidatePath);
  return rel !== "" && !rel.startsWith("..") && !isAbsolute(rel);
}

function walkFiles(dir) {
  const out = [];
  if (!existsSync(dir)) return out;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walkFiles(full));
    else out.push(full);
  }
  return out;
}

/** Resolves a web_accessible_resources glob entry inside `buildDir`. */
function countResourceMatches(buildDir, pattern) {
  const normalized = pattern.replace(/\\/g, "/");
  const star = normalized.indexOf("*");
  if (star === -1) {
    const target = resolve(buildDir, normalized);
    return isInside(buildDir, target) && existsSync(target) ? 1 : 0;
  }
  const prefix = normalized.slice(0, star);
  const suffix = normalized.slice(star + 1);
  const slash = prefix.lastIndexOf("/");
  const dirRel = slash === -1 ? "" : prefix.slice(0, slash);
  const base = slash === -1 ? prefix : prefix.slice(slash + 1);
  const dirAbs = resolve(buildDir, dirRel);
  if (
    (dirRel !== "" && !isInside(buildDir, dirAbs)) ||
    !existsSync(dirAbs) ||
    !statSync(dirAbs).isDirectory()
  ) {
    return 0;
  }
  return readdirSync(dirAbs).filter(
    (name) => name.startsWith(base) && name.endsWith(suffix)
  ).length;
}

/**
 * Copy only the extension package's build inputs into a fresh temporary
 * directory under `os.tmpdir()`.
 */
export function stageExtensionSources(sourceRoot = DEFAULT_ROOT) {
  const stageDir = mkdtempSync(join(tmpdir(), "sorolens-extension-isolated-"));
  try {
    for (const rel of STAGED_ENTRIES) {
      const from = join(sourceRoot, rel);
      if (!existsSync(from)) {
        throw new Error(
          `cannot stage isolated extension: missing source entry "${toPosix(rel)}"`
        );
      }
      const to = join(stageDir, rel);
      cpSync(from, to, { recursive: true });
    }
    return stageDir;
  } catch (err) {
    rmSync(stageDir, { recursive: true, force: true });
    throw err;
  }
}

/**
 * Verify that a built unpacked extension directory (`dist/chrome` or
 * `dist/firefox`) resolves every referenced local entry point and asset.
 */
export function verifyBuiltTarget(buildDir, target) {
  const failures = [];
  const checkedPaths = new Set();

  const manifestPath = join(buildDir, "manifest.json");
  if (!existsSync(manifestPath)) {
    throw new Error(`${target}: built manifest.json is missing in ${buildDir}`);
  }

  let manifest;
  try {
    manifest = JSON.parse(readFileSync(manifestPath, "utf8"));
  } catch (err) {
    throw new Error(
      `${target}: built manifest.json is invalid JSON (${err.message})`
    );
  }

  if (manifest.manifest_version !== 3) {
    failures.push(`${target}: manifest.json must declare manifest_version 3`);
  }

  const background = manifest.background || {};
  if (target === "firefox") {
    if (!Array.isArray(background.scripts) || background.scripts.length === 0) {
      failures.push(`${target}: manifest.json is missing background.scripts`);
    }
    if (!manifest.browser_specific_settings?.gecko?.id) {
      failures.push(
        `${target}: manifest.json is missing browser_specific_settings.gecko.id`
      );
    }
  } else if (!background.service_worker) {
    failures.push(
      `${target}: manifest.json is missing background.service_worker`
    );
  }

  // 1. Manifest-declared local entry points and assets
  const manifestRefs = [];
  for (const [size, file] of Object.entries(manifest.icons || {})) {
    manifestRefs.push({ source: `manifest.json (icons.${size})`, file });
  }
  for (const [size, file] of Object.entries(
    manifest.action?.default_icon || {}
  )) {
    manifestRefs.push({
      source: `manifest.json (action.default_icon.${size})`,
      file,
    });
  }
  if (manifest.action?.default_popup) {
    manifestRefs.push({
      source: "manifest.json (action.default_popup)",
      file: manifest.action.default_popup,
    });
  }
  if (manifest.options_ui?.page) {
    manifestRefs.push({
      source: "manifest.json (options_ui.page)",
      file: manifest.options_ui.page,
    });
  }
  if (background.service_worker) {
    manifestRefs.push({
      source: "manifest.json (background.service_worker)",
      file: background.service_worker,
    });
  }
  for (const [i, file] of (background.scripts || []).entries()) {
    manifestRefs.push({
      source: `manifest.json (background.scripts[${i}])`,
      file,
    });
  }
  for (const [i, script] of (manifest.content_scripts || []).entries()) {
    for (const [j, file] of (script.js || []).entries()) {
      manifestRefs.push({
        source: `manifest.json (content_scripts[${i}].js[${j}])`,
        file,
      });
    }
    for (const [j, file] of (script.css || []).entries()) {
      manifestRefs.push({
        source: `manifest.json (content_scripts[${i}].css[${j}])`,
        file,
      });
    }
  }

  const htmlPages = new Set();
  for (const { source, file } of manifestRefs) {
    const resolved = resolve(buildDir, file);
    if (!isInside(buildDir, resolved)) {
      failures.push(
        `${target}: ${source} escapes build directory with path "${file}"`
      );
      continue;
    }
    if (!existsSync(resolved) || !statSync(resolved).isFile()) {
      failures.push(`${target}: ${source} references missing asset "${file}"`);
      continue;
    }
    checkedPaths.add(toPosix(relative(buildDir, resolved)));
    if (file.endsWith(".html")) htmlPages.add(file);
  }

  // 2. Web accessible resource globs
  const resources = (manifest.web_accessible_resources || []).flatMap(
    (entry) => entry.resources || []
  );
  if (resources.length === 0) {
    failures.push(`${target}: manifest.json web_accessible_resources is empty`);
  }
  for (const pattern of resources) {
    if (countResourceMatches(buildDir, pattern) === 0) {
      failures.push(
        `${target}: manifest.json (web_accessible_resources) matches no files for "${pattern}"`
      );
    }
  }

  // 3. Local asset references inside manifest-referenced HTML entry points
  for (const htmlFile of htmlPages) {
    const htmlAbs = resolve(buildDir, htmlFile);
    const htmlSource = readFileSync(htmlAbs, "utf8");
    for (const [, ref] of htmlSource.matchAll(/(?:src|href)="([^"]+)"/g)) {
      if (/^(https?:|data:|#|mailto:)/i.test(ref)) continue;
      const assetAbs = resolve(dirname(htmlAbs), ref);
      if (!isInside(buildDir, assetAbs)) {
        failures.push(
          `${target}: ${htmlFile} escapes build directory with asset "${ref}"`
        );
        continue;
      }
      if (!existsSync(assetAbs) || !statSync(assetAbs).isFile()) {
        failures.push(
          `${target}: ${htmlFile} references missing asset "${ref}" (resolved: "${toPosix(relative(buildDir, assetAbs))}")`
        );
        continue;
      }
      checkedPaths.add(toPosix(relative(buildDir, assetAbs)));
    }
  }

  // 4. Local relative ES module imports & runtime.getURL(...) references in JS
  const jsFiles = walkFiles(join(buildDir, "src")).filter((f) =>
    f.endsWith(".js")
  );
  for (const jsAbs of jsFiles) {
    const jsRel = toPosix(relative(buildDir, jsAbs));
    const source = readFileSync(jsAbs, "utf8");

    for (const [, spec] of source.matchAll(
      /\b(?:import|export)\s+(?:[^'"]*?\s+from\s+)?["'](\.[^"']+)["']/g
    )) {
      const targetAbs = resolve(dirname(jsAbs), spec);
      if (!isInside(buildDir, targetAbs)) {
        failures.push(
          `${target}: ${jsRel} escapes build directory with import "${spec}"`
        );
        continue;
      }
      if (!existsSync(targetAbs) || !statSync(targetAbs).isFile()) {
        failures.push(
          `${target}: ${jsRel} imports missing local module "${spec}" (resolved: "${toPosix(relative(buildDir, targetAbs))}")`
        );
        continue;
      }
      checkedPaths.add(toPosix(relative(buildDir, targetAbs)));
    }

    for (const [, assetRel] of source.matchAll(
      /\bruntime\.getURL\(\s*["']([^"']+)["']\s*\)/g
    )) {
      const targetAbs = resolve(buildDir, assetRel);
      if (!isInside(buildDir, targetAbs)) {
        failures.push(
          `${target}: ${jsRel} escapes build directory with runtime.getURL("${assetRel}")`
        );
        continue;
      }
      if (!existsSync(targetAbs) || !statSync(targetAbs).isFile()) {
        failures.push(
          `${target}: ${jsRel} references missing runtime.getURL asset "${assetRel}"`
        );
        continue;
      }
      checkedPaths.add(toPosix(relative(buildDir, targetAbs)));
    }
  }

  if (failures.length > 0) {
    throw new Error(
      `Isolated ${target} build verification failed:\n  - ${failures.join("\n  - ")}`
    );
  }

  return {
    target,
    checkedPaths: [...checkedPaths].sort(),
    manifest,
  };
}

/**
 * Run the full offline isolated build smoke test across Chrome and Firefox.
 * Always cleans up its temporary staging directory in `finally`.
 */
export function runIsolatedBuildSmoke(options = {}) {
  const sourceRoot = options.sourceRoot ?? DEFAULT_ROOT;
  const targets = options.targets ?? TARGETS;
  const stageDir = stageExtensionSources(sourceRoot);

  try {
    if (options.mutate) {
      options.mutate(stageDir);
    }

    const results = [];
    for (const target of targets) {
      try {
        execFileSync(
          process.execPath,
          [join(stageDir, "scripts", "build.mjs"), target],
          {
            cwd: stageDir,
            encoding: "utf8",
            stdio: "pipe",
          }
        );
      } catch (err) {
        const stderr = err.stderr?.toString().trim();
        const detail = stderr || err.message;
        throw new Error(
          `Isolated ${target} build command failed in ${stageDir}: ${detail}`
        );
      }

      const buildDir = join(stageDir, "dist", target);
      results.push(verifyBuiltTarget(buildDir, target));
    }

    return { stageDir, results };
  } finally {
    rmSync(stageDir, { recursive: true, force: true });
  }
}

const isDirectRun =
  process.argv[1] &&
  import.meta.url === pathToFileURL(resolve(process.argv[1])).href;

if (isDirectRun) {
  const { results } = runIsolatedBuildSmoke();
  for (const r of results) {
    console.log(
      `isolated ${r.target} build OK (${r.checkedPaths.length} verified local assets)`
    );
  }
}
