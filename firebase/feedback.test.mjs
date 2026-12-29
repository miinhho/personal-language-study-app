import assert from "node:assert/strict";
import { test } from "node:test";
import { feedback } from "./feedback.mjs";

const app = "projects/123/apps/1:123:android:abc";
const releases = `/${app}/releases`;
const current = { name: `${app}/releases/new`, displayVersion: "0.2.0", buildVersion: "2000" };
const previous = { name: `${app}/releases/old`, displayVersion: "0.1.9", buildVersion: "1009" };

test("recent feedback spans release and report pages without disclosing private data", async () => {
    const report = {
        createTime: "2026-07-02T00:00:00Z",
        text: "private note",
        tester: "tester ID",
        screenshotUri: "signed URL",
        firebaseConsoleUri: "console URL",
    };
    const get = async (path, query) => {
        if (path === releases) return query.pageToken === "more releases"
            ? { releases: [previous] }
            : { releases: [current], nextPageToken: "more releases" };
        if (path === `/${current.name}/feedbackReports`) return {
            feedbackReports: [{ createTime: "2026-07-01T00:00:00Z" }],
        };
        assert.equal(path, `/${previous.name}/feedbackReports`);
        assert.equal(query.pageSize, 2);
        if (!query.pageToken) return {
            feedbackReports: [{ createTime: "2026-07-03T00:00:00Z" }], nextPageToken: "next",
        };
        assert.equal(query.pageToken, "next");
        return { feedbackReports: [report] };
    };
    assert.deepEqual(await feedback(get, app, { limit: 2 }), [
        { version: "0.1.9", build: "1009", created: "2026-07-03T00:00:00Z", screenshot: false },
        { version: "0.1.9", build: "1009", created: report.createTime, screenshot: true },
    ]);
    assert.deepEqual(await feedback(get, app, { version: "0.1.9", limit: 2, text: true }), [
        { version: "0.1.9", build: "1009", created: "2026-07-03T00:00:00Z", screenshot: false, text: "" },
        { version: "0.1.9", build: "1009", created: report.createTime, screenshot: true, text: "private note" },
    ]);
});

test("an empty release, missing version and incomplete read are distinct outcomes", async () => {
    const get = async path => {
        if (path === releases) return { releases: [current, previous] };
        if (path === `/${current.name}/feedbackReports`) return {};
        throw new Error("permission denied");
    };
    assert.deepEqual(await feedback(get, app, { version: "0.2.0" }), []);
    await assert.rejects(feedback(get, app, { version: "0.2.1" }), /unknown version/);
    await assert.rejects(feedback(get, app, {}), /permission denied/);
});
