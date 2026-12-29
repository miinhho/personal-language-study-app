import assert from "node:assert/strict";
import { test } from "node:test";
import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";

// Never use SDK credentials or send test data outside the local suite.
assert.equal(process.env.FIREBASE_AUTH_EMULATOR_HOST, "127.0.0.1:9099");
assert.equal(process.env.FIRESTORE_EMULATOR_HOST, "127.0.0.1:8080");
const store = "http://127.0.0.1:8080/v1/projects/demo-study/databases/(default)/documents/users/";
const auth = "http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signInWithCustomToken?key=demo";

async function signIn(uid) {
    const encode = (obj) => Buffer.from(JSON.stringify(obj)).toString("base64url");
    const aud = "https://identitytoolkit.googleapis.com/google.identity.identitytoolkit.v1.IdentityToolkit";
    const token = encode({ alg: "none" }) + "." + encode({ uid, aud }) + ".";
    const response = await fetch(auth, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ token, returnSecureToken: true }),
    });
    const result = await response.json();
    assert.equal(response.status, 200, JSON.stringify(result.error));
    assert.equal(JSON.parse(Buffer.from(result.idToken.split(".")[1], "base64url")).sub, uid);
    return result.idToken;
}

async function check(status, token, path, fields, method = fields ? "PATCH" : "GET") {
    const response = await fetch(store + path, {
        method,
        headers: {
            ...token && { authorization: "Bearer " + token },
            "content-type": "application/json",
        },
        body: fields && JSON.stringify({ fields }),
    });
    const text = await response.text();
    assert.equal(response.status, status, method + " " + path + ": " + text);
}

const pending = {
    version: { integerValue: "1" },
    payload: { stringValue: '{"id":"example"}' },
    acked: { booleanValue: false },
};
const ack = { ...pending, acked: { booleanValue: true } };

test("only the owner may read deliveries or create pending events", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const event = "study-owner/events/" + randomUUID();
    await check(403, undefined, event, pending);
    await check(403, other, event, pending);
    await check(403, other, "stranger/events/private", pending);
    await check(403, owner, "stranger/events/private", pending);
    await check(403, owner, event + ".bad", pending);
    for (const invalid of [
        ack,
        { ...pending, version: { integerValue: "2" } },
        { ...pending, version: { doubleValue: 1 } },
        { ...pending, payload: { stringValue: "" } },
        { ...pending, payload: { integerValue: "1" } },
        { ...pending, extra: { stringValue: "field" } },
        { ...pending, acked: undefined },
    ]) {
        await check(403, owner, event, invalid);
    }
    await check(200, owner, event, pending);
    await check(200, owner, event);
    await check(403, undefined, event);
    await check(403, other, event);
    await check(403, owner, event, ack);
    await check(403, owner, event, undefined, "DELETE");
});

test("generation settings use the same immutable owner-only event envelope", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const id = randomUUID();
    const path = "study-owner/events/" + id;
    const payload = JSON.stringify({
        id, kind: "generation", lang: "en", at: 1798156800000, day: "2026-12-25",
        generation: { daily: 0, unreadLimit: 20 },
    });
    const fields = { ...pending, payload: { stringValue: payload } };
    await check(403, other, path, fields);
    await check(200, owner, path, fields);
    await check(403, other, path);
    await check(403, owner, path, {
        ...fields, payload: { stringValue: payload.replace('"daily":0', '"daily":10') },
    });
    await check(403, owner, path, { ...fields, acked: ack.acked });
    await check(403, owner, path, undefined, "DELETE");
});

for (const [version, file] of [[1, "practice.json"], [2, "practice-ja-v2.json"]]) {
    test(`v${version} practice updates are limited to one forward ACK`, async () => {
        const owner = await signIn("study-owner");
        const other = await signIn("stranger");
        const payload = await readFile(new URL("../contracts/" + file, import.meta.url), "utf8");
        const path = "study-owner/practices/" + JSON.parse(payload).id;
        const fields = {
            version: { integerValue: String(version) },
            payload: { stringValue: payload },
            acked: pending.acked,
        };
        const confirmed = { ...fields, acked: ack.acked };
        await check(403, owner, path, fields);
        await check(200, "owner", path, fields); // emulator admin, like the Go SDK
        await check(200, owner, "study-owner/practices");
        await check(403, other, "study-owner/practices");
        await check(403, undefined, path);
        await check(403, undefined, path, confirmed);
        await check(403, other, path, confirmed);
        await check(403, owner, path, { ...confirmed, version: { doubleValue: version } });
        await check(403, owner, path, { ...confirmed, version: { integerValue: version === 1 ? "2" : "1" } });
        await check(403, owner, path, { ...confirmed, payload: { stringValue: "changed" } });
        await check(403, owner, path, { ...confirmed, unknown: { integerValue: "0" } });
        await check(200, owner, path, confirmed);
        await check(403, owner, path, confirmed);
        await check(403, owner, path, fields);
        await check(403, owner, path, undefined, "DELETE");
    });
}

test("unknown or malformed practice envelopes cannot be acknowledged", async () => {
    const owner = await signIn("study-owner");
    for (const invalid of [
        { ...pending, version: { integerValue: "3" } },
        { ...pending, version: { doubleValue: 1 } },
        { ...pending, payload: { stringValue: "" } },
        { ...pending, extra: { stringValue: "field" } },
    ]) {
        const path = "study-owner/practices/" + randomUUID();
        await check(200, "owner", path, invalid);
        await check(403, owner, path, { ...invalid, acked: ack.acked });
    }
});
