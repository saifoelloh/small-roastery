export const ANSWER_MS = 10_000;

/** The server did not answer in time. The request may still have been handled, so this is not a refusal. */
export class NoAnswer extends Error {
  constructor() {
    super("no answer from the server");
  }
}

/** `fetch` that gives up after `ms`. The caller's own abort stays an AbortError. */
export async function fetchWithin(input: string | URL, init: RequestInit = {}, ms = ANSWER_MS): Promise<Response> {
  const ac = new AbortController();
  const outer = init.signal;
  const relay = () => ac.abort();
  if (outer?.aborted) ac.abort();
  else outer?.addEventListener("abort", relay, { once: true });
  let late = false;
  const timer = setTimeout(() => {
    late = true;
    ac.abort();
  }, ms);
  try {
    const res = await fetch(input, { ...init, signal: ac.signal });
    await res.clone().arrayBuffer(); // the limit covers the body too: headers alone are not an answer
    return res;
  } catch (err) {
    if (late) throw new NoAnswer();
    throw err;
  } finally {
    clearTimeout(timer);
    outer?.removeEventListener("abort", relay);
  }
}
