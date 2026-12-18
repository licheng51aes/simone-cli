"use strict";

const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const { constants } = require("node:os");
const path = require("node:path");

const root = path.resolve(__dirname, "..");
const npm = process.env.npm_execpath;
const registry = "--registry=https://registry.npmjs.org/";
const manifest = path.join(root, "package.json");
const releaseInputs = ["bin", "cmd", "internal", "scripts", "skills", "go.mod", "go.sum", "main.go", "LICENSE", "README.md"];

function npmCommand(args, { cwd = root, capture = false } = {}) {
  const result = spawnSync(process.execPath, [npm, ...args], {
    cwd,
    encoding: "utf8",
    stdio: capture ? ["ignore", "pipe", "pipe"] : "inherit",
  });
  if (result.error) {
    throw new Error(`Unable to run npm ${args[0]}: ${result.error.message}`, { cause: result.error });
  }
  return result;
}

function requireSuccess(result, command) {
  if (result.status === 0) return result.stdout;
  if (result.stderr) process.stderr.write(result.stderr);
  if (result.stdout) process.stderr.write(result.stdout);
  const reason = result.signal ? `signal ${result.signal}` : `exit code ${result.status}`;
  const error = new Error(`${command} failed (${reason}).`);
  error.exitCode = result.signal ? 128 + (constants.signals[result.signal] || 0) : result.status || 1;
  throw error;
}

function run(args, options) {
  return requireSuccess(npmCommand(args, options), `npm ${args[0]}`);
}

function publishedVersions(name) {
  const result = npmCommand(["view", name, "versions", "--json", "--prefer-online", registry], { capture: true });
  let data;
  try {
    data = JSON.parse(result.stdout);
  } catch (error) {
    requireSuccess(result, `Looking up published versions of ${name}`);
    throw new Error(`npm returned invalid version metadata for ${name}.`, { cause: error });
  }
  if (result.status !== 0) {
    if (data?.error?.code === "E404") {
      console.error(`npm could not find ${name} in the registry; using the local version without a bump.`);
      return new Set();
    }
    requireSuccess(result, `Looking up published versions of ${name}`);
  }
  const versions = typeof data === "string" ? [data] : data;
  if (!Array.isArray(versions) || versions.some((version) => typeof version !== "string" || !version)) {
    throw new Error(`npm returned invalid version metadata for ${name}.`);
  }
  return new Set(versions);
}

function patchBase(version, published) {
  const match = /^(\d+\.\d+)\.(\d+)(?:[-+].+)?$/.exec(version);
  if (!match) return version;
  let base = version;
  let patch = BigInt(match[2]);
  for (const candidate of published) {
    const stable = /^(\d+\.\d+)\.(\d+)$/.exec(candidate);
    if (stable?.[1] !== match[1]) continue;
    const number = BigInt(stable[2]);
    if (number > patch || (number === patch && base.includes("-"))) {
      base = candidate;
      patch = number;
    }
  }
  return base;
}

function checkWorkingManifest(original) {
  if (!fs.readFileSync(manifest).equals(original)) {
    throw new Error("Local package.json changed during the release.");
  }
}

function publish() {
  if (!npm) throw new Error("Run this script with npm run publish.");
  if (process.env.npm_config_dry_run === "true" || process.argv.includes("--dry-run")) {
    throw new Error("npm run publish does not support --dry-run; use npm pack --dry-run instead.");
  }

  const login = npmCommand(["whoami", registry], { capture: true });
  const account = requireSuccess(login, `Checking npm login (run npm login ${registry} if needed)`);
  if (!account.trim()) throw new Error("npm whoami did not return a logged-in account.");

  const original = fs.readFileSync(manifest);
  const pkg = JSON.parse(original.toString("utf8"));
  if (typeof pkg.name !== "string" || !pkg.name || typeof pkg.version !== "string" || !pkg.version) {
    throw new Error("Local package.json must specify a package name and version.");
  }
  const published = publishedVersions(pkg.name);
  const build = path.join(root, "build");
  fs.mkdirSync(build, { recursive: true });
  const stage = fs.mkdtempSync(path.join(build, ".publish-"));
  const stagedManifest = path.join(stage, "package.json");

  try {
    fs.writeFileSync(stagedManifest, original);
    for (const input of releaseInputs) {
      fs.cpSync(path.join(root, input), path.join(stage, input), { recursive: true });
    }

    if (published.has(pkg.version)) {
      const base = patchBase(pkg.version, published);
      const versionFlags = ["--no-git-tag-version", "--ignore-scripts"];
      const options = { cwd: stage, capture: true };
      if (base !== pkg.version) run(["version", base, ...versionFlags], options);
      run(["version", "patch", ...versionFlags], options);
    }
    const releaseManifest = fs.readFileSync(stagedManifest);
    const staged = JSON.parse(releaseManifest.toString("utf8"));
    if (staged.name !== pkg.name || typeof staged.version !== "string" || !staged.version || published.has(staged.version)) {
      throw new Error("Could not select an unpublished version of the package.");
    }
    const release = `${staged.name}@${staged.version}`;
    console.log(`Preparing ${release}...`);

    run(["run", "build"], { cwd: stage });
    const packed = JSON.parse(run(["pack", "--json", "--ignore-scripts", "--dry-run=false", "--pack-destination", stage], {
      cwd: stage,
      capture: true,
    }));
    const filename = `${staged.name.replace(/^@/, "").replace("/", "-")}-${staged.version}.tgz`;
    if (!Array.isArray(packed) || packed.length !== 1 || packed[0]?.name !== staged.name || packed[0].version !== staged.version ||
        packed[0].filename !== filename || path.basename(filename) !== filename) {
      throw new Error(`The tarball does not match ${release}; refusing to publish.`);
    }
    const archive = path.join(stage, filename);
    if (!fs.statSync(archive).isFile()) throw new Error(`Missing package tarball: ${filename}`);
    const savedArchive = path.join(build, filename);

    checkWorkingManifest(original);
    if (!fs.readFileSync(stagedManifest).equals(releaseManifest)) {
      throw new Error("The staged package.json changed during packaging; refusing to publish.");
    }
    fs.copyFileSync(archive, savedArchive);
    run(["publish", archive, registry, "--ignore-scripts"]);
    if (staged.version !== pkg.version) {
      try {
        checkWorkingManifest(original);
        fs.writeFileSync(stagedManifest, releaseManifest);
        fs.renameSync(stagedManifest, manifest);
      } catch (error) {
        throw new Error(`Published ${release}, but could not update local package.json: ${error.message}`, { cause: error });
      }
    }
    console.log(`Published ${release}. Tarball: ${savedArchive}`);
  } finally {
    try {
      fs.rmSync(stage, { recursive: true, force: true, maxRetries: 3 });
    } catch (error) {
      console.warn(`Could not remove the release staging directory ${stage}: ${error.message}`);
    }
  }
}

try {
  publish();
} catch (error) {
  console.error(error.message);
  process.exitCode = error.exitCode || 1;
}
