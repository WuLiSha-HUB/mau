#!/usr/bin/env node
/**
 * backfill-sessions —— 从 events.jsonl 重建场次记录（一次性工具 · 幂等）
 *
 * 为什么需要：sessions.jsonl 随 v1.3.0（2026-12-04）才上线，之前的真实场次只留在
 * events.jsonl 的 live / offline 跃迁里。周汇总统计吃 sessions.jsonl，缺历史就算不出来。
 *
 * 用法：
 *   node tools/backfill-sessions.mjs               干跑——只报将追加多少条
 *   node tools/backfill-sessions.mjs --apply       真写（追加到 sessions.jsonl）
 *   node tools/backfill-sessions.mjs --all-rooms   连已从配置移除的房间（调试场次）一并回填
 *
 * 口径（与 server.ts 的 SessionRecord 保持一致，另加 source 标记）：
 *   - startedAt = live 跃迁的检测时刻（真实 live_time 未落 events，误差 ≤ poll.intervalSec）
 *   - endedAt   = offline 跃迁的检测时刻
 *   - durationSec = 两者之差
 *   - sessionKey = 起点的 CST 日期串 "YYYY-MM-DD HH:mm:ss"（派生值，非 B 站原串）
 *   - source    = "backfill"——与实时写入的记录可区分
 *
 * 幂等：按 startedAt（小时精度内同一时刻）去重，重跑不会重复追加。
 * 默认只回填 config.json 里仍在监控的房间——调试场次（如 3371237）会污染周统计。
 */

import fs from 'node:fs/promises';
import path from 'node:path';

const HERE = path.dirname(new URL(import.meta.url).pathname);
const DATA_DIR = path.join(HERE, '..', 'data');
const EVENTS_FILE = path.join(DATA_DIR, 'events.jsonl');
const SESSIONS_FILE = path.join(DATA_DIR, 'sessions.jsonl');
const CONFIG_FILE = path.join(DATA_DIR, 'config.json');

const APPLY = process.argv.includes('--apply');
const ALL_ROOMS = process.argv.includes('--all-rooms');

/** 日志轮转保留 3 份：.3 最旧 → .1 次新 → 主文件最新。 */
const EVENT_SOURCES = [EVENTS_FILE + '.3', EVENTS_FILE + '.2', EVENTS_FILE + '.1', EVENTS_FILE];

const LIVE_TYPES = new Set(['live', 'live-skip']);
const OFFLINE_TYPES = new Set(['offline', 'offline-skip']);

function pad2(n) {
    return n < 10 ? '0' + String(n) : String(n);
}

/** CST（UTC+8）日期串——sessionKey 派生形态。 */
function cstKey(ms) {
    const d = new Date(ms + 8 * 3600 * 1000);
    return String(d.getUTCFullYear()) + '-' + pad2(d.getUTCMonth() + 1) + '-' + pad2(d.getUTCDate())
        + ' ' + pad2(d.getUTCHours()) + ':' + pad2(d.getUTCMinutes()) + ':' + pad2(d.getUTCSeconds());
}

async function readLines(file) {
    try {
        const text = await fs.readFile(file, 'utf8');
        return text.split('\n').filter(function (l) { return l.trim() !== ''; });
    } catch {
        return [];
    }
}

async function loadAllowedRooms() {
    try {
        const cfg = JSON.parse(await fs.readFile(CONFIG_FILE, 'utf8'));
        const rooms = Array.isArray(cfg.rooms) ? cfg.rooms : [];
        return new Set(rooms.map(function (r) { return String(r.roomId); }));
    } catch {
        return new Set();
    }
}

async function loadExistingStarts() {
    const seen = new Set();
    const lines = await readLines(SESSIONS_FILE);
    for (const line of lines) {
        try {
            const rec = JSON.parse(line);
            if (rec && typeof rec.startedAt === 'string') {
                // 去重键 = 房间 + 开播日（CST）——实时记录与回填记录的起点差几秒（检测时刻不同），
                // 秒级比较会让同一天同一场重复入表；同房间同一天按同一场处理。
                seen.add(String(rec.roomId) + '|' + cstKey(Date.parse(rec.startedAt)).slice(0, 10));
            }
        } catch {
            // 坏行不阻断回填——服务自己读到会出声，这里只跳过
        }
    }
    return seen;
}

async function main() {
    const allowed = ALL_ROOMS ? null : await loadAllowedRooms();
    const existing = await loadExistingStarts();

    // 1. 按时间顺序拼事件流（归档在前、主文件在后）
    const events = [];
    let badLines = 0;
    for (const file of EVENT_SOURCES) {
        const lines = await readLines(file);
        for (const line of lines) {
            let rec;
            try {
                rec = JSON.parse(line);
            } catch {
                badLines = badLines + 1;
                continue;
            }
            if (!rec || typeof rec.ts !== 'string') {
                badLines = badLines + 1;
                continue;
            }
            const ms = Date.parse(rec.ts);
            if (!Number.isFinite(ms)) {
                badLines = badLines + 1;
                continue;
            }
            events.push({ ts: ms, type: rec.type, roomId: String(rec.roomId || '') });
        }
    }
    events.sort(function (a, b) { return a.ts - b.ts; });

    // 2. 逐房间配对 live → offline
    const pending = new Map();
    const built = [];
    let orphanOffline = 0;
    let skippedRooms = 0;

    for (const ev of events) {
        if (LIVE_TYPES.has(ev.type)) {
            pending.set(ev.roomId, ev.ts);
            continue;
        }
        if (!OFFLINE_TYPES.has(ev.type)) {
            continue;
        }
        const startMs = pending.get(ev.roomId);
        if (startMs === undefined) {
            orphanOffline = orphanOffline + 1;
            continue;
        }
        pending.delete(ev.roomId);
        if (ev.ts <= startMs) {
            continue;
        }
        if (allowed !== null && !allowed.has(ev.roomId)) {
            skippedRooms = skippedRooms + 1;
            continue;
        }
        if (existing.has(ev.roomId + '|' + cstKey(startMs).slice(0, 10))) {
            continue;
        }
        built.push({
            type: 'session-end',
            roomId: ev.roomId,
            url: 'https://live.bilibili.com/' + ev.roomId,
            startedAt: new Date(startMs).toISOString(),
            endedAt: new Date(ev.ts).toISOString(),
            durationSec: Math.round((ev.ts - startMs) / 1000),
            sessionKey: cstKey(startMs),
            source: 'backfill'
        });
    }

    built.sort(function (a, b) { return Date.parse(a.startedAt) - Date.parse(b.startedAt); });

    console.log('事件行 ' + String(events.length) + ' 条（坏行 ' + String(badLines) + '）'
        + ' · 未配对下播 ' + String(orphanOffline)
        + ' · 跳过（非当前监控房间）' + String(skippedRooms));
    console.log('将回填 ' + String(built.length) + ' 场：');
    for (const rec of built) {
        console.log('  ' + rec.sessionKey + ' CST → ' + String(Math.round(rec.durationSec / 60)) + ' 分钟（room ' + rec.roomId + '）');
    }
    const stillOpen = Array.from(pending.keys());
    if (stillOpen.length > 0) {
        console.log('仍在进行中（未回填）：' + stillOpen.join(', '));
    }

    if (!APPLY) {
        console.log('\n[干跑] 加 --apply 才写入 sessions.jsonl');
        return;
    }
    if (built.length === 0) {
        return;
    }
    const payload = built.map(function (r) { return JSON.stringify(r) + '\n'; }).join('');
    await fs.appendFile(SESSIONS_FILE, payload, 'utf8');
    console.log('\n已追加 ' + String(built.length) + ' 条到 ' + SESSIONS_FILE);
}

main().catch(function (err) {
    console.error('回填失败：' + (err && err.message ? err.message : String(err)));
    process.exitCode = 1;
});
