"use strict";

const rememberedPhone = (() => {
  const storageKey = "syncvoice-remembered-key-v1";
  const proofContext = "SyncVoice reconnect v1\n";
  let keys;

  function encode(bytes) {
    return btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }

  function load() {
    if (typeof nacl === "undefined") return null;
    try {
      const saved = localStorage.getItem(storageKey);
      if (!/^[A-Za-z0-9_-]{43}$/.test(saved || "")) return null;
      const bytes = Uint8Array.from(atob(saved.replace(/-/g, "+").replace(/_/g, "/") + "="), c => c.charCodeAt(0));
      return nacl.sign.keyPair.fromSeed(bytes);
    } catch {
      return null;
    }
  }

  keys = load();
  return {
    available() { return keys !== null; },
    pairingKey() {
      if (keys) return encode(keys.publicKey);
      if (typeof nacl === "undefined") return "";
      try {
        const seed = crypto.getRandomValues(new Uint8Array(32));
        const candidate = nacl.sign.keyPair.fromSeed(seed);
        localStorage.setItem(storageKey, encode(seed));
        keys = candidate;
        return encode(keys.publicKey);
      } catch {
        return "";
      }
    },
    // sign proves to the PC that a request comes from this phone. Without a
    // saved key the PC asks its owner every time.
    sign(message) {
      return keys ? encode(nacl.sign.detached(new TextEncoder().encode(message), keys.secretKey)) : "";
    },
    clear() {
      keys = null;
      try { localStorage.removeItem(storageKey); } catch { /* The browser can still use a QR session. */ }
    },
    async reconnect(request, interactive, controller) {
      if (!keys) return null;
      const key = encode(keys.publicKey);
      const result = await request("/api/remember/challenge", { key, interactive }, controller);
      if (result.status !== 200) return result;
      const challenge = result.data.challenge;
      if (!/^[A-Za-z0-9_-]{20,80}$/.test(challenge || "")) throw new Error("Invalid reconnect challenge");
      const message = new TextEncoder().encode(proofContext + challenge);
      const signature = encode(nacl.sign.detached(message, keys.secretKey));
      return request("/api/remember/connect", { challenge, signature }, controller);
    },
  };
})();
