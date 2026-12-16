#!/usr/bin/env node
"use strict";

const { spawnSync } = require("node:child_process");
const { constants } = require("node:os");
const path = require("node:path");

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { stdio: "inherit", ...options });
  if (result.error) {
    console.error(`Unable to start ${command}: ${result.error.message}`);
    process.exitCode = 1;
  } else if (result.signal) {
    process.exitCode = 128 + (constants.signals[result.signal] || 0);
  } else {
    process.exitCode = result.status;
  }
}

const targets = {
  "win32-x64": "simone.exe",
  "linux-x64": "simone",
};

const target = `${process.platform}-${process.arch}`;
const executable = targets[target];
if (!executable) {
  console.error(`SimOne CLI does not support ${target}.`);
  process.exitCode = 1;
} else {
  const binary = path.join(__dirname, "..", "build", target, executable);
  run(binary, process.argv.slice(2));
}
