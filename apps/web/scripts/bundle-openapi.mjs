import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { bundle, createConfig, stringifyYaml } from "@redocly/openapi-core";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const contractsDir = path.resolve(scriptDir, "../../../contracts");
const rootPath = path.join(contractsDir, "root.yaml");
const outPath = path.join(contractsDir, "openapi.yaml");

const config = await createConfig({});
const result = await bundle({
  ref: rootPath,
  config,
  dereference: false,
});

const errors = result.problems.filter((p) => p.severity === "error");
if (errors.length > 0) {
  for (const err of errors) {
    console.error(`OpenAPI bundle error: ${err.message}`);
  }
  process.exit(1);
}

const header =
  "# GENERATED from contracts/root.yaml via `make gen` — DO NOT EDIT DIRECTLY.\n";
fs.writeFileSync(outPath, header + stringifyYaml(result.bundle.parsed), "utf8");
console.log(`Bundled ${path.relative(process.cwd(), rootPath)} -> ${path.relative(process.cwd(), outPath)}`);
