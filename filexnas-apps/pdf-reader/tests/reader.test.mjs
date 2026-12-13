import { test } from "node:test";
import assert from "node:assert/strict";
import { readBounded, MAX_BYTES } from "../src/reader.mjs";
const signal = () => new AbortController().signal;
test("combines sequential chunks without losing byte boundaries", async () => {
  let n = 0;
  const stream = new ReadableStream({
    pull(c) {
      if (n === 3) c.close();
      else c.enqueue(new Uint8Array([n++, 255]));
    },
  });
  const progress = [];
  assert.deepEqual(
    await readBounded(stream, 6, signal(), (n) => progress.push(n)),
    new Uint8Array([0, 255, 1, 255, 2, 255]),
  );
  assert.deepEqual(progress, [2, 4, 6]);
});
test("refuses declared oversized files and cancels source", async () => {
  let cancelled = false;
  const stream = new ReadableStream({
    cancel() {
      cancelled = true;
    },
  });
  await assert.rejects(
    readBounded(stream, MAX_BYTES + 1, signal()),
    /too_large/,
  );
  assert.equal(cancelled, true);
});
test("enforces actual bytes even when size metadata is false", async () => {
  let cancelled = false;
  const stream = new ReadableStream({
    start(c) {
      c.enqueue(new Uint8Array(MAX_BYTES));
      c.enqueue(new Uint8Array([1]));
    },
    cancel() {
      cancelled = true;
    },
  });
  await assert.rejects(readBounded(stream, 1, signal()), /too_large/);
  assert.equal(cancelled, true);
});
test("abort cancels a pending read promptly", async () => {
  const c = new AbortController();
  let cancelled = false;
  const stream = new ReadableStream({
    cancel() {
      cancelled = true;
    },
  });
  const result = readBounded(stream, 1, c.signal);
  c.abort();
  await assert.rejects(result, { name: "AbortError" });
  assert.equal(cancelled, true);
});
test("an already aborted read never returns partial data", async () => {
  const c = new AbortController();
  c.abort();
  await assert.rejects(readBounded(new ReadableStream(), 0, c.signal), {
    name: "AbortError",
  });
});
test("propagates revoked/failed stream reads", async () => {
  const stream = new ReadableStream({
    start(c) {
      c.error(new Error("revoked"));
    },
  });
  await assert.rejects(readBounded(stream, 1, signal()), /revoked/);
});
