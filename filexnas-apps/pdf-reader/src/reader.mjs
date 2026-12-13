// The bridge exposes a sequential stream, not random HTTP Range requests.
export const MAX_BYTES = 128 * 1024 * 1024;
export async function readBounded(stream, size, signal, progress = () => {}) {
  const reader = stream.getReader();
  let chunks = [],
    total = 0;
  const abort = () => {
    void reader.cancel().catch(() => {});
  };
  signal.addEventListener("abort", abort, { once: true });
  try {
    if (signal.aborted) throw new DOMException("Cancelled", "AbortError");
    if (size > MAX_BYTES) throw new Error("too_large");
    while (true) {
      const { value, done } = await reader.read();
      if (signal.aborted) throw new DOMException("Cancelled", "AbortError");
      if (done) break;
      total += value.byteLength;
      if (total > MAX_BYTES) throw new Error("too_large");
      chunks.push(value);
      progress(total);
    }
    const result = new Uint8Array(total);
    let offset = 0;
    for (const chunk of chunks) {
      result.set(chunk, offset);
      offset += chunk.length;
    }
    return result;
  } finally {
    chunks = [];
    signal.removeEventListener("abort", abort);
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
