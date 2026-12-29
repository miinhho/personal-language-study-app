import { readFile } from "node:fs/promises";
import { parseArgs } from "node:util";

// Keep access to the pinned Firebase CLI's internal login API in one place.
async function connect(project) {
    const auth = await import("firebase-tools/lib/auth.js");
    const { requireAuth } = await import("firebase-tools/lib/requireAuth.js");
    const { Client } = await import("firebase-tools/lib/apiv2.js");
    const account = auth.getProjectDefaultAccount(import.meta.dirname);
    const options = { project };
    if (!account || process.env.FIREBASE_TOKEN) throw new Error("login");
    auth.setActiveAccount(options, account);
    if (!await requireAuth(options, true)) throw new Error("login");
    const client = new Client({
        urlPrefix: "https://firebaseappdistribution.googleapis.com",
        apiVersion: "v1",
    });
    return async (path, queryParams) => (await client.get(path, {
        queryParams, skipLog: { queryParams: true, resBody: true },
    })).body;
}

async function* pages(get, parent, collection, pageSize) {
    let pageToken;
    do {
        const query = pageToken ? { pageSize, pageToken } : { pageSize };
        const page = await get(`/${parent}/${collection}`, query);
        yield* page[collection] ?? [];
        pageToken = page.nextPageToken;
    } while (pageToken);
}

export async function feedback(get, app, { version, limit = 20, text = false }) {
    const results = [];
    let matched = false;
    // An older build can still receive today's newest feedback. Both list
    // methods return newest first, but only within their respective parents.
    for await (const release of pages(get, app, "releases", 100)) {
        if (version && release.displayVersion !== version) continue;
        matched = true;
        let count = 0;
        for await (const report of pages(get, release.name, "feedbackReports", Math.min(limit, 100))) {
            results.push({
                version: release.displayVersion,
                build: release.buildVersion,
                created: report.createTime,
                screenshot: Boolean(report.screenshotUri),
                ...(text && { text: report.text ?? "" }),
            });
            if (++count === limit) break;
        }
    }
    if (version && !matched) throw new Error("unknown version");
    return results.sort((a, b) => Date.parse(b.created) - Date.parse(a.created)).slice(0, limit);
}

async function main() {
    const { values } = parseArgs({ options: {
        version: { type: "string" },
        limit: { type: "string", default: "20" },
        text: { type: "boolean" },
    } });
    const limit = Number(values.limit);
    if (!Number.isSafeInteger(limit) || limit < 1 || (values.version !== undefined && !values.version)) {
        throw new Error("usage");
    }
    const file = new URL("./google-services.json", import.meta.url);
    const { project_info, client } = JSON.parse((await readFile(file, "utf8")).replace(/^\uFEFF/, ""));
    const id = client.find(c => c.client_info.android_client_info.package_name === "io.github.miinhho.study")
        ?.client_info.mobilesdk_app_id;
    const number = project_info.project_number;
    if (!/^\d+$/.test(number) || !id?.startsWith(`1:${number}:android:`) || !/^1:\d+:android:\w+$/.test(id)) {
        throw new Error("config");
    }
    const get = await connect(project_info.project_id);
    const reports = await feedback(get, `projects/${number}/apps/${id}`, { ...values, limit });
    console.log(JSON.stringify(reports, null, 2));
}

if (import.meta.main) {
    main().catch(error => {
        // API errors can include private response bodies, user names and URLs.
        if (String(error.code).startsWith("ERR_PARSE_ARGS") || error.message === "usage") {
            console.error("node feedback.mjs [--version 0.1.2] [--limit 20] [--text]");
        } else if (error.message === "unknown version") {
            console.error("해당 버전의 배포 기록을 찾을 수 없습니다.");
        } else if (error.code === "ENOENT" || error.message === "config" || error instanceof SyntaxError) {
            console.error("firebase/google-services.json에서 Android 앱 설정을 확인하세요.");
        } else {
            console.error("피드백 조회 실패. Firebase CLI 로그인과 App Distribution 조회 권한, 네트워크를 확인하세요.");
        }
        process.exitCode = 1;
    });
}
