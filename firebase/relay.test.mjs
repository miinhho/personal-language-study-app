import assert from "node:assert/strict";
import { test } from "node:test";
import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";

// Never use SDK credentials or send test data outside the local suite.
assert.equal(process.env.FIREBASE_AUTH_EMULATOR_HOST, "127.0.0.1:9099");
assert.equal(process.env.FIRESTORE_EMULATOR_HOST, "127.0.0.1:8080");
const documents = "projects/demo-study/databases/(default)/documents";
const endpoint = "http://127.0.0.1:8080/v1/" + documents;
const store = endpoint + "/users/";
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

const restorePath = () => "study-owner/restores/" + randomUUID().replaceAll("-", "");
const requested = { version: { integerValue: "1" }, status: { stringValue: "requested" } };

function write(path, fields, timestamp) {
    return {
        update: { name: documents + "/users/" + path, fields },
        updateTransforms: timestamp && [{ fieldPath: timestamp, setToServerValue: "REQUEST_TIME" }],
    };
}

async function commit(status, token, ...writes) {
    const response = await fetch(endpoint + ":commit", {
        method: "POST",
        headers: {
            ...token && { authorization: "Bearer " + token },
            "content-type": "application/json",
        },
        body: JSON.stringify({ writes }),
    });
    assert.equal(response.status, status, await response.text());
}

// REST equivalent of FieldValue.serverTimestamp() on the Android client.
function requestRestore(status, token, path, fields = requested) {
    return commit(status, token, write(path, fields, "requestedAt"));
}

function setStatus(token, path, value, expected = 403) {
    return check(expected, token, path + "?updateMask.fieldPaths=status", { status: { stringValue: value } });
}

test("only the owner can request a restore and only the PC can publish it", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = restorePath();
    await requestRestore(403, undefined, path);
    await requestRestore(403, other, path);
    await requestRestore(403, other, path.replace("study-owner", "stranger"));
    await requestRestore(403, owner, path + "0");
    await requestRestore(403, owner, path.slice(0, -1) + "Z");
    for (const change of [
        { version: { integerValue: "3" } },
        { version: { doubleValue: 1 } },
        { status: { stringValue: "ready" } },
        { count: { integerValue: "1" } },
    ]) await requestRestore(403, owner, path, { ...requested, ...change });
    await check(403, owner, path, requested);
    await check(403, owner, path, { ...requested, requestedAt: { timestampValue: "2020-01-01T00:00:00Z" } });
    await requestRestore(200, owner, path);
    await check(200, owner, path);
    await check(403, owner, "study-owner/restores");
    await check(403, owner, path, undefined, "DELETE");
    await setStatus(owner, path, "ready");
    await setStatus(owner, path, "done");
    await setStatus(owner, path, "cancelled", 200);
    await requestRestore(403, owner, path);
    const v2 = restorePath();
    await requestRestore(200, owner, v2, { ...requested, version });
    await setStatus(owner, v2, "ready");
    await setStatus(owner, v2, "cancelled", 200);
});

test("only an incomplete legacy restore request can be replaced by a new v2 request", async () => {
    const owner = await signIn("study-owner");
    const path = restorePath();
    const upgrade = { ...requested, version };
    await requestRestore(200, owner, path);
    await requestRestore(403, owner, path, upgrade);
    await check(200, "owner", path + "?updateMask.fieldPaths=issue", { issue: { stringValue: "incomplete" } });
    await requestRestore(403, await signIn("stranger"), path, upgrade);
    await requestRestore(403, owner, path, requested);
    await requestRestore(403, owner, path, { ...upgrade, count: version });
    await requestRestore(200, owner, path, upgrade);
    await requestRestore(403, owner, path, upgrade);
});

test("restore parts are read-only and available only while the manifest is ready", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    for (const [protocol, terminal] of [[1, "done"], [1, "cancelled"], [2, "done"], [2, "cancelled"]]) {
        const request = { ...requested, version: { integerValue: String(protocol) } };
        const path = restorePath();
        const part = path + "/parts/0";
        const data = { data: { bytesValue: "YQ==" } };
        await requestRestore(200, owner, path, request);
        await check(403, owner, part, data);
        await check(200, "owner", part, data);
        await check(403, owner, part);
        const ready = {
            ...request, requestedAt: { timestampValue: "2026-01-01T00:00:00Z" },
            status: { stringValue: "ready" }, count: { integerValue: "1" },
            sha256: { stringValue: "a".repeat(64) },
        };
        await check(200, "owner", path, ready);
        for (const token of [undefined, other]) {
            await check(403, token, path);
            await check(403, token, part);
            await setStatus(token, path, terminal);
        }
        await check(200, owner, part);
        await check(403, owner, path + "/parts");
        await check(403, owner, path + "/parts/1");
        await check(403, owner, path + "/parts/-1");
        await check(403, owner, part, data);
        await check(403, owner, part, undefined, "DELETE");
        for (const change of [
            { count: { integerValue: "2" } },
            { count: { doubleValue: 1 } },
            { version: { doubleValue: protocol } },
            { version: { integerValue: protocol === 1 ? "2" : "1" } },
        ]) await check(403, owner, path, { ...ready, status: { stringValue: terminal }, ...change });
        await setStatus(owner, path, terminal, 200);
        await check(403, owner, part);
        await setStatus(owner, path, "ready");
        await check(403, owner, path, undefined, "DELETE");
    }
});

const hex = () => randomUUID().replaceAll("-", "");
const stream = hex();
const version = { integerValue: "2" };
const digest = { stringValue: "b".repeat(64) };
const upload = { ...pending, version, digest };
const download = { ...upload, practiceVersion: version, practiceId: { stringValue: "practice" } };
const receipt = { version, digest, acked: ack.acked };
const chunk = { data: { bytesValue: "YQ==" } };

test("only the PC advertises support and the owner may activate it once", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/transport/current";
    const available = { version, active: { booleanValue: false } };
    const enabled = { version, active: { booleanValue: true } };
    await check(403, owner, path, available);
    await check(200, "owner", path, available);
    for (const token of [undefined, other]) {
        await check(403, token, path);
        await check(403, token, path, enabled);
    }
    await check(200, owner, path);
    await check(403, owner, path, { ...enabled, version: pending.version });
    await check(403, owner, path, { ...enabled, extra: digest });
    await check(200, owner, path, enabled);
    await check(403, owner, path, available);
    await check(403, owner, path, undefined, "DELETE");
});

test("the sender cannot edit or acknowledge a batch, only remove a PC receipt", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/uplinkV2/" + stream + "-1";
    for (const token of [undefined, other]) await check(403, token, path, upload);
    for (const change of [
        { version: { doubleValue: 2 } }, { acked: ack.acked }, { digest: { stringValue: "g".repeat(64) } },
        { count: version }, { extra: version }, { payload: { stringValue: "" } },
    ]) await check(403, owner, path, { ...upload, ...change });
    await check(403, owner, path.replace("-1", "-0"), upload);
    await check(200, owner, path, upload);
    await check(200, owner, path);
    await check(403, owner, path, { ...upload, payload: digest });
    await check(403, owner, path, undefined, "DELETE");
    await commit(403, owner, write(path, receipt, "ackedAt"));
    await commit(200, "owner", write(path, receipt, "ackedAt"));
    for (const token of [undefined, other]) {
        await check(403, token, path);
        await check(403, token, path, undefined, "DELETE");
    }
    await check(403, owner, path, upload);
    await check(200, owner, path, undefined, "DELETE");
});

test("multipart uploads must publish all parts with the parent", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/uplinkV2/" + stream + "-2";
    const manifest = write(path, { version, digest, acked: pending.acked, count: { integerValue: "8" } });
    const parts = Array.from({ length: 8 }, (_, i) => write(path + "/parts/" + i, chunk));
    await commit(403, owner, parts[0]);
    await commit(403, owner, manifest, ...parts.slice(1));
    await commit(403, owner, manifest, ...parts, write(path + "/parts/8", chunk));
    await commit(403, owner, manifest, ...parts.slice(1), write(path + "/parts/0", { data: digest }));
    await commit(403, other, manifest, ...parts);
    await commit(200, owner, manifest, ...parts);
    await check(200, owner, path + "/parts/0");
    await check(403, other, path + "/parts/0");
    await check(403, owner, path + "/parts/0", chunk);
    await check(403, owner, path + "/parts/0", undefined, "DELETE");
    await check(403, owner, path + "/parts/8", chunk);
});

test("a practice can only be replaced by a matching server-timestamped receipt", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/downlinkV2/" + hex();
    await check(403, owner, path, download);
    await check(200, "owner", path, download);
    for (const token of [undefined, other]) {
        await check(403, token, path);
        await commit(403, token, write(path, receipt, "ackedAt"));
    }
    await check(200, owner, path);
    await check(403, owner, path, { ...receipt, ackedAt: { timestampValue: "2020-01-01T00:00:00Z" } });
    await commit(403, owner, write(path, { ...receipt, digest: { stringValue: "f".repeat(64) } }, "ackedAt"));
    await commit(403, owner, write(path, { ...receipt, payload: download.payload }, "ackedAt"));
    await commit(200, owner, write(path, receipt, "ackedAt"));
    await commit(403, owner, write(path, receipt, "ackedAt"));
    await check(403, owner, path, undefined, "DELETE");
});

test("a multipart practice is removed only with its receipt", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/downlinkV2/" + hex();
    const manifest = { ...download, payload: undefined, count: { integerValue: "8" } };
    const parts = Array.from({ length: 8 }, (_, i) => path + "/parts/" + i);
    const deletions = parts.map(p => ({ delete: documents + "/users/" + p }));
    const confirm = write(path, receipt, "ackedAt");
    await commit(200, "owner", write(path, manifest), ...parts.map(p => write(p, chunk)));
    await check(200, owner, parts[0]);
    await check(403, owner, path + "/parts/8");
    await check(403, owner, parts[0], chunk);
    await check(403, other, parts[0]);
    await commit(403, owner, ...deletions);
    await commit(403, owner, confirm, ...deletions.slice(1));
    await commit(200, owner, confirm, ...deletions);
    await check(403, owner, parts[0]);
});

test("PC recovery is restricted to the active challenge, stream and missing interval", async () => {
    const owner = await signIn("study-owner");
    const other = await signIn("stranger");
    const path = "study-owner/transport/recovery";
    const id = hex();
    const challenge = {
        id: { stringValue: id }, stream: { stringValue: stream }, through: { integerValue: "8" },
        status: { stringValue: "requested" }, digest,
    };
    const ready = { ...challenge, status: { stringValue: "ready" }, last: { integerValue: "10" }, baseline: digest };
    const batch = "study-owner/pcRecovery/" + id + "/batches/" + stream + "-9";
    await check(403, owner, path, challenge);
    await check(200, "owner", path, challenge);
    await check(403, owner, batch, upload);
    for (const token of [undefined, other]) {
        await check(403, token, path);
        await check(403, token, path, ready);
    }
    await check(403, owner, path, { ...ready, last: { integerValue: "7" } });
    await check(403, owner, path, { ...ready, last: { integerValue: "0" } });
    await check(403, owner, path, { ...ready, baseline: undefined });
    await check(403, owner, path, { ...ready, baseline: { stringValue: "A".repeat(64) } });
    await check(403, owner, path, { ...ready, stream: { stringValue: hex() } });
    await check(403, owner, path, { ...ready, through: version });
    await check(200, owner, path, ready);
    await check(403, owner, batch.replace(id, hex()), upload);
    await check(403, owner, batch.replace(stream, hex()), upload);
    await check(403, owner, batch.replace("-9", "-8"), upload);
    await check(403, owner, batch.replace("-9", "-11"), upload);
    await check(403, other, batch, upload);
    await check(200, owner, batch, upload);
    await check(200, owner, batch);
    await check(403, owner, batch, undefined, "DELETE");
    await commit(403, owner, write(batch, receipt, "ackedAt"));
    await check(200, "owner", path, { ...ready, status: { stringValue: "closed" } });
    await check(403, owner, batch);
    await check(403, owner, batch.replace("-9", "-10"), upload);
});

test("only a PC with an empty checkpoint may request the handset's original stream", async () => {
    const owner = await signIn("study-owner");
    const path = "study-owner/transport/recovery";
    const challenge = {
        id: { stringValue: hex() }, stream: { stringValue: "" }, through: { integerValue: "0" },
        status: { stringValue: "requested" }, digest: { stringValue: "" },
    };
    const ready = { ...challenge, status: { stringValue: "ready" }, stream: { stringValue: stream },
        last: { integerValue: "1" }, baseline: digest };
    await check(200, "owner", path, challenge);
    await check(403, owner, path, { ...ready, digest });
    await check(200, owner, path, ready);
    const batch = "study-owner/pcRecovery/" + challenge.id.stringValue + "/batches/" + stream + "-1";
    const part = batch + "/parts/0";
    await commit(200, owner, write(batch, { version, digest, acked: pending.acked, count: ready.last }), write(part, chunk));
    await check(200, owner, part);
    await check(403, owner, part, chunk);
    await check(200, "owner", path, { ...ready, status: { stringValue: "closed" } });
    await check(403, owner, part);
});

test("the PC may reject an empty archive after checking its baseline", async () => {
    const owner = await signIn("study-owner");
    const path = "study-owner/transport/recovery";
    const challenge = {
        id: { stringValue: hex() }, stream: { stringValue: "" }, through: { integerValue: "0" },
        status: { stringValue: "requested" }, digest: { stringValue: "" },
    };
    const ready = { ...challenge, status: { stringValue: "ready" }, stream: { stringValue: stream },
        last: { integerValue: "0" }, baseline: digest };
    await check(200, "owner", path, challenge);
    await setStatus(owner, path, "rejected");
    await check(200, owner, path, ready);
    await setStatus(owner, path, "rejected");
    await setStatus("owner", path, "rejected", 200);
    await check(200, owner, path);
    await check(403, owner, path, ready);
    await check(403, owner, "study-owner/pcRecovery/" + challenge.id.stringValue + "/batches/" + stream + "-1", upload);
});
