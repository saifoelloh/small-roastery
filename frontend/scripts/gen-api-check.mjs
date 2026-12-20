// Fails when lib/api/schema.d.ts is stale relative to backend/api/openapi.yaml.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

const target = "lib/api/schema.d.ts";
const before = readFileSync(target, "utf8");
execFileSync("npm", ["run", "gen:api", "--silent"], { stdio: "inherit" });
if (readFileSync(target, "utf8") !== before) {
  console.error(`${target} was stale and has been regenerated; commit the result.`);
  process.exit(1);
}
