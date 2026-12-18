"use strict";

const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { test } = require("node:test");

const original = '{\n  "name": "simone-cli",\n  "version": "0.1.3"\n}\n';
const registry = "--registry=https://registry.npmjs.org/";
const fakeNpm = String.raw`
const fs = require("node:fs");
const path = require("node:path");
const [command, ...args] = process.argv.slice(2);
const root = process.env.FIXTURE_ROOT;
const plan = JSON.parse(process.env.FIXTURE_PLAN);
const manifest = "package.json";
const local = JSON.parse(fs.readFileSync(path.join(root, manifest), "utf8"));
const staged = JSON.parse(fs.readFileSync(manifest, "utf8"));
fs.appendFileSync(path.join(root, "calls.jsonl"), JSON.stringify({
  command, args, local: local.version, staged: staged.version, cwd: process.cwd(),
}) + "\n");
if (plan.fail === command) {
  console.error("mock npm " + command + " failure");
  process.exit(17);
}
switch (command) {
  case "whoami":
    console.log("publisher");
    break;
  case "view":
    if (plan.notFound) {
      console.log(JSON.stringify({ error: { code: "E404" } }));
      process.exitCode = 1;
    } else {
      console.log(JSON.stringify(plan.versions));
    }
    break;
  case "version": {
    const parts = staged.version.split(".");
    staged.version = args[0] === "patch"
      ? parts.slice(0, 2).join(".") + "." + (Number(parts[2]) + 1)
      : args[0];
    fs.writeFileSync(manifest, JSON.stringify(staged));
    break;
  }
  case "run":
    if (args[0] !== "build") throw new Error("Unexpected npm run command");
    break;
  case "pack": {
    const version = plan.wrongTarball ? "0.0.0" : staged.version;
    const filename = staged.name + "-" + version + ".tgz";
    fs.writeFileSync(filename, JSON.stringify({ ...staged, version }));
    console.log(JSON.stringify([{ name: staged.name, version, filename }]));
    break;
  }
  case "publish":
    if (!fs.statSync(args[0]).isFile()) throw new Error("No archive passed to npm publish");
    break;
  default:
    throw new Error("Unexpected npm command: " + command);
}
`;

function release(t, plan) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "simone-test-publish-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 3 }));
  for (const dir of ["bin", "cmd", "internal", "scripts", "skills"]) {
    fs.mkdirSync(path.join(root, dir));
  }
  for (const file of ["go.mod", "go.sum", "main.go", "LICENSE", "README.md"]) {
    fs.writeFileSync(path.join(root, file), "");
  }
  const entry = path.join(root, "scripts", "publish.js");
  const manifest = path.join(root, "package.json");
  const npm = path.join(root, "fake-npm.js");
  fs.copyFileSync(path.join(__dirname, "publish.js"), entry);
  fs.writeFileSync(manifest, original);
  fs.writeFileSync(npm, fakeNpm);

  const result = spawnSync(process.execPath, [entry], {
    cwd: root,
    encoding: "utf8",
    timeout: 30_000,
    env: { ...process.env, npm_execpath: npm, npm_config_dry_run: "false",
      FIXTURE_ROOT: root, FIXTURE_PLAN: JSON.stringify(plan) },
  });
  if (result.error) throw result.error;
  const log = fs.readFileSync(path.join(root, "calls.jsonl"), "utf8");
  return {
    root,
    result,
    calls: log.trim().split("\n").map((line) => JSON.parse(line)),
    manifest: fs.readFileSync(manifest, "utf8"),
  };
}

test("reuses the local version when it is not published", async (t) => {
  for (const plan of [{ versions: ["0.1.2"] }, { notFound: true }]) {
    await t.test(plan.notFound ? "new package" : "retry", (t) => {
      const { result, calls, manifest, root } = release(t, plan);
      assert.equal(result.status, 0, result.stderr);
      assert.deepEqual(calls.map(({ command }) => command), ["whoami", "view", "run", "pack", "publish"]);
      assert.equal(manifest, original);
      assert.deepEqual(fs.readdirSync(path.join(root, "build")), ["simone-cli-0.1.3.tgz"]);
      assert.equal(calls[2].staged, "0.1.3");
    });
  }
});

test("picks a new patch and updates the working manifest only after publishing", (t) => {
  const { result, calls, manifest, root } = release(t, { versions: ["0.1.3", "0.1.5"] });
  assert.equal(result.status, 0, result.stderr);
  assert.ok(calls.every(({ local }) => local === "0.1.3"));
  const build = calls.find(({ command }) => command === "run");
  assert.equal(build.staged, "0.1.6");
  assert.notEqual(build.cwd, root);
  const publishing = calls.at(-1);
  assert.equal(publishing.command, "publish");
  assert.equal(publishing.cwd, root);
  assert.ok([calls[0], calls[1], publishing].every(({ args }) => args.includes(registry)));
  assert.equal(path.basename(publishing.args[0]), "simone-cli-0.1.6.tgz");
  assert.equal(JSON.parse(manifest).version, "0.1.6");
});

test("failed releases do not change the working version", async (t) => {
  for (const [fail, last] of [["whoami", "whoami"], ["view", "view"], ["run", "run"], ["publish", "publish"]]) {
    await t.test(fail, (t) => {
      const { result, calls, manifest } = release(t, { versions: ["0.1.3"], fail });
      assert.equal(result.status, 17, result.stderr);
      assert.equal(calls.at(-1).command, last);
      assert.equal(manifest, original);
    });
  }
});

test("refuses to publish a tarball for a different version", (t) => {
  const { result, calls, manifest } = release(t, { versions: ["0.1.3"], wrongTarball: true });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /tarball does not match simone-cli@0\.1\.4/);
  assert.equal(calls.at(-1).command, "pack");
  assert.equal(manifest, original);
});
