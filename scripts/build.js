"use strict";

const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

const root = path.resolve(__dirname, "..");
const targets = [
  { goos: "windows", goarch: "amd64", directory: "win32-x64", binary: "simone.exe" },
  { goos: "linux", goarch: "amd64", directory: "linux-x64", binary: "simone" },
];

for (const target of targets) {
  const directory = path.join(root, "build", target.directory);
  fs.mkdirSync(directory, { recursive: true });
  const output = path.join(directory, target.binary);
  console.error(`Building ${target.goos}/${target.goarch}...`);
  const result = spawnSync("go", ["build", "-trimpath", "-o", output, "."], {
    cwd: root,
    env: { ...process.env, GOOS: target.goos, GOARCH: target.goarch, CGO_ENABLED: "0" },
    stdio: "inherit",
  });
  if (result.error) {
    console.error(`Unable to build SimOne CLI: ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) {
    process.exit(result.status || 1);
  }
}
