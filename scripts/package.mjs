import { execFile } from "node:child_process";
import { promisify } from "node:util";

const plugin = {
  prepare(_options, { nextRelease }) {
    return promisify(execFile)("scripts/provider.sh", ["package", nextRelease.version]);
  },
};

export default plugin;
