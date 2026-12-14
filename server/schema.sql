
CREATE TABLE IF NOT EXISTS images (
    id          TEXT PRIMARY KEY,
    key         TEXT UNIQUE NOT NULL,   -- 相对路径 uploads/YYYYMMDD/<ts>-<rand>.<ext>
    owner_id    TEXT,                   -- 上传者 users.id
    tag         TEXT,                   -- 单选标签
    orig_name   TEXT,                   -- 上传时的原始文件名
    mime        TEXT NOT NULL,
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    size        INTEGER NOT NULL,
    c_key       TEXT,                   -- 压缩版相对路径，可为空（生成失败/动图）
    c_mime      TEXT,
    c_width     INTEGER,
    c_height    INTEGER,
    c_size      INTEGER,
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_images_created ON images(created_at DESC);

CREATE TABLE IF NOT EXISTS users (
    id              TEXT PRIMARY KEY,
    username        TEXT UNIQUE NOT NULL,
    pwd             TEXT NOT NULL,          -- pbkdf2_sha256$iter$salt$hash
    role            TEXT NOT NULL DEFAULT 'user',   -- admin | user
    quota_mb        INTEGER NOT NULL DEFAULT 0,     -- 0 = 不限
    max_upload_mb   INTEGER NOT NULL DEFAULT 0,     -- 0 = 用全局
    daily_limit     INTEGER NOT NULL DEFAULT 0,     -- 24 小时内上传张数上限，0 = 不限
    weekly_limit    INTEGER NOT NULL DEFAULT 0,     -- 7 天内
    monthly_limit   INTEGER NOT NULL DEFAULT 0,     -- 30 天内
    comp_format     TEXT,                   -- NULL = 用全局
    comp_quality    INTEGER,
    comp_max_width  INTEGER,
    enabled         INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    token       TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    remember    INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS settings (
    k TEXT PRIMARY KEY,
    v TEXT NOT NULL
);

-- 访问统计（保留 3 天，滚动清理）
CREATE TABLE IF NOT EXISTS visits (
    id     INTEGER PRIMARY KEY AUTOINCREMENT,
    ts     TEXT NOT NULL,           -- 记录时刻（本地时区 ISO）
    day    TEXT NOT NULL,           -- 本地日期 YYYY-MM-DD
    ip     TEXT NOT NULL,
    path   TEXT NOT NULL,
    status INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_visits_day ON visits(day);
CREATE INDEX IF NOT EXISTS idx_visits_ip ON visits(ip);

-- 封禁名单（持久化，重启不清零）
CREATE TABLE IF NOT EXISTS bans (
    ip         TEXT PRIMARY KEY,
    until_ts   INTEGER NOT NULL,     -- 解封时间（unix 秒）
    reason     TEXT NOT NULL,
    hits       INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bans_until ON bans(until_ts);

-- IP 白名单（单 IP 或 CIDR，命中则永不封禁、不参与限流）
CREATE TABLE IF NOT EXISTS ip_whitelist (
    pattern    TEXT PRIMARY KEY,
    note       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

-- 永久黑名单（单 IP 或 CIDR，命中直接拒绝，不参与限流判定）
CREATE TABLE IF NOT EXISTS ip_blacklist (
    pattern    TEXT PRIMARY KEY,
    note       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

-- IP 归属地缓存（只查一次，7 天刷新）
CREATE TABLE IF NOT EXISTS ip_geo (
    ip         TEXT PRIMARY KEY,
    location   TEXT NOT NULL,
    checked_at TEXT NOT NULL
);

-- Durable work queues. Payloads stay on disk, never in SQLite or Go memory.
CREATE TABLE IF NOT EXISTS repair_job (
    id INTEGER PRIMARY KEY CHECK(id=1), status TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'repair',
    batch_size INTEGER NOT NULL, started_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS repair_items (
    image_id TEXT PRIMARY KEY, status TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0, next_attempt INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_repair_pending ON repair_items(status,next_attempt);
CREATE TABLE IF NOT EXISTS upload_sessions (
    id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, client_id TEXT NOT NULL,
    filename TEXT NOT NULL, tag TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL,
    received INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'receiving',
    image_id TEXT NOT NULL, key TEXT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL, updated_at TEXT NOT NULL, expires INTEGER NOT NULL,
    UNIQUE(owner_id,client_id)
);
CREATE INDEX IF NOT EXISTS idx_upload_work ON upload_sessions(status,next_attempt);

-- 每日一图：全站当天的图片（单行），以及本轮已展示过的图片。
-- 本地零点自动换图，访问时补切；本轮全部展示完才清空 daily_seen 重新洗牌。
CREATE TABLE IF NOT EXISTS daily_state (
    id         INTEGER PRIMARY KEY CHECK(id=1),
    day        TEXT NOT NULL,              -- 本地日期 YYYY-MM-DD（TZ）
    image_id   TEXT NOT NULL,              -- 当天图片 images.id
    round      INTEGER NOT NULL DEFAULT 1, -- 第几轮
    skips      INTEGER NOT NULL DEFAULT 0, -- 当天管理员手动换图次数
    updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS daily_seen (
    image_id TEXT PRIMARY KEY,             -- 本轮已展示（含手动跳过）的图片
    shown_at TEXT NOT NULL
);
