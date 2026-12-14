// A Durable Object owns one Go runtime. Different objects can share the JS
// isolate. Only the lookup during Go package initialization is global.
const starting = new Map();
globalThis.ngHosts = starting;

export class LoginRuntime {
  #tail = Promise.resolve();
  constructor(warm) {
    this.host = { warm };
  }

  async start(boot) {
    const key = crypto.randomUUID();
    starting.set(key, this.host);
    try {
      this.instance = await boot(key);
    } finally {
      starting.delete(key);
    }
  }

  // The callbacks in a single Go instance are request-specific. The next
  // request must wait for cleanup, even when the previous request failed.
  async run(handle) {
    const start = Date.now();
    const previous = this.#tail;
    let release;
    this.#tail = new Promise((resolve) => {
      release = resolve;
    });
    await previous;
    try {
      return await handle(Date.now() - start);
    } finally {
      release();
    }
  }
}
