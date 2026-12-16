"use strict";

const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const { constants } = require("node:os");
const path = require("node:path");

const root = path.resolve(__dirname, "..");
const npm = process.env.npm_execpath;

if (!npm) {
  console.error("Run this script with npm run publish.");
  process.exit(1);
}
if (process.env.npm_config_dry_run === "true") {
  console.error("npm run publish does not support --dry-run; use npm pack --dry-run instead.");
  process.exit(1);
}

function run(args, cwd = root) {
  const result = spawnSync(process.execPath, [npm, ...args], { cwd, stdio: "inherit" });
  if (result.error) {
    console.error(`Unable to run npm ${args[0]}: ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) {
    if (result.signal) {
      process.exit(128 + (constants.signals[result.signal] || 0));
    }
    process.exit(result.status || 1);
  }
}

run(["version", "patch", "--no-git-tag-version"]);
const pkg = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
const filename = `${pkg.name.replace(/^@/, "").replace("/", "-")}-${pkg.version}.tgz`;
const build = path.join(root, "build");

run(["run", "build"]);
run(["pack", "--ignore-scripts", "--pack-destination", "build", "--dry-run=false"]);

const current = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
if (current.name !== pkg.name || current.version !== pkg.version) {
  console.error("Package name or version changed during packaging; refusing to publish.");
  process.exit(1);
}
if (!fs.existsSync(path.join(build, filename))) {
  console.error(`Package not found: ${filename}`);
  process.exit(1);
}

run(["publish", `.${path.sep}${filename}`, "--registry=https://registry.npmjs.org/"], build);
