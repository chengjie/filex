import fs from "node:fs";
import path from "node:path";
import { randomBytes } from "node:crypto";
import { spawn } from "node:child_process";
import net from "node:net";
const runtime = process.env.PDF_TEST_RUNTIME;
const binary = process.env.PDF_TEST_HOST_BINARY;
if (
  !runtime ||
  !binary ||
  !path.isAbsolute(runtime) ||
  !path.isAbsolute(binary)
)
  throw Error("Absolute PDF_TEST_RUNTIME and PDF_TEST_HOST_BINARY required");
fs.mkdirSync(runtime, { recursive: true, mode: 0o700 });
const check = net.createServer();
await new Promise((res, rej) =>
  check.once("error", rej).listen(18085, "127.0.0.1", res),
);
await new Promise((res) => check.close(res));
const cp = path.join(runtime, "credentials.json");
if (!fs.existsSync(cp))
  fs.writeFileSync(
    cp,
    JSON.stringify({
      email: "pdf-admin@local.test",
      password: randomBytes(24).toString("base64url"),
      secret: randomBytes(32).toString("hex"),
    }),
    { mode: 0o600 },
  );
const c = JSON.parse(fs.readFileSync(cp));
fs.writeFileSync(path.join(runtime, "config.yaml"), "{}\n");
const env = Object.fromEntries(
  Object.entries(process.env).filter(([k]) => !k.startsWith("FILEX_")),
);
Object.assign(env, {
  FILEX_CONFIG: path.join(runtime, "config.yaml"),
  FILEX_LISTEN: "127.0.0.1:18085",
  FILEX_PUBLIC_URL: "http://127.0.0.1:18085",
  FILEX_DATA_DIR: path.join(runtime, "state"),
  FILEX_DEFAULT_STORAGE_DRIVER: "local",
  FILEX_DEFAULT_STORAGE_NAME: "Team",
  FILEX_DEFAULT_STORAGE_PATH: path.join(runtime, "storage"),
  FILEX_ADMIN_EMAIL: c.email,
  FILEX_ADMIN_PASSWORD: c.password,
  FILEX_SECRET_KEY: c.secret,
  FILEX_S3: "0",
  FILEX_DAV: "0",
  FILEX_SFTP: "0",
  FILEX_FTPS: "0",
  FILEX_NFS: "0",
  FILEX_UPDATE_CHECK: "0",
  FILEX_UPDATE_POLICY: "off",
  FILEX_PLUGINS_DISABLED: "1",
  FILEX_APP_PLUGINS_DISABLED: "0",
  FILEX_SEARCH_CONTENT: "0",
});
const fd = fs.openSync(path.join(runtime, "server.log"), "a", 0o600);
const child = spawn(binary, ["serve"], {
  cwd: runtime,
  env,
  stdio: ["ignore", fd, fd],
});
fs.closeSync(fd);
for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => child.kill(sig));
child.on("exit", (c) => process.exit(c ?? 0));
console.log("Isolated PDF reader server: http://127.0.0.1:18085");
