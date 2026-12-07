import Redis from "ioredis";
import type { AccountView, RoleBinding } from "@/lib/api/types";
import { getServerEnv } from "@/lib/config/env";

export interface BffSessionData {
  sid: string;
  accessToken: string;
  refreshToken: string;
  accessExpiresAt: number;
  refreshExpiresAt: number;
  account: AccountView;
  roles: RoleBinding[];
  activeClubId?: string;
}

export interface SessionStore {
  get(sid: string): Promise<BffSessionData | null>;
  set(session: BffSessionData): Promise<void>;
  delete(sid: string): Promise<void>;
  deleteAllForAccount(accountId: string): Promise<void>;
  acquireRefreshLock(sid: string, token: string, ttlMs: number): Promise<boolean>;
  releaseRefreshLock(sid: string, token: string): Promise<void>;
}

const RELEASE_LOCK_LUA = `
if redis.call("get", KEYS[1]) == ARGV[1] then
  return redis.call("del", KEYS[1])
else
  return 0
end
`;

export class RedisSessionStore implements SessionStore {
  private readonly redis: Redis;

  constructor(redisUrl: string) {
    this.redis = new Redis(redisUrl, {
      maxRetriesPerRequest: 2,
      enableReadyCheck: true,
    });
  }

  private sessionKey(sid: string): string {
    return `sess:${sid}`;
  }

  private userSessionsKey(accountId: string): string {
    return `user_sessions:${accountId}`;
  }

  private lockKey(sid: string): string {
    return `lock:refresh:${sid}`;
  }

  async get(sid: string): Promise<BffSessionData | null> {
    const raw = await this.redis.get(this.sessionKey(sid));
    if (!raw) return null;
    try {
      const parsed = JSON.parse(raw) as BffSessionData;
      if (parsed.refreshExpiresAt <= Date.now()) {
        await this.delete(sid);
        return null;
      }
      return parsed;
    } catch {
      return null;
    }
  }

  async set(session: BffSessionData): Promise<void> {
    const ttlSeconds = Math.max(60, Math.ceil((session.refreshExpiresAt - Date.now()) / 1000));
    const pipeline = this.redis.multi();
    pipeline.set(this.sessionKey(session.sid), JSON.stringify(session), "EX", ttlSeconds);
    pipeline.sadd(this.userSessionsKey(session.account.id), session.sid);
    pipeline.expire(this.userSessionsKey(session.account.id), ttlSeconds);
    await pipeline.exec();
  }

  async delete(sid: string): Promise<void> {
    const existing = await this.redis.get(this.sessionKey(sid));
    if (existing) {
      try {
        const parsed = JSON.parse(existing) as BffSessionData;
        await this.redis.srem(this.userSessionsKey(parsed.account.id), sid);
      } catch {
        // Ignore malformed payload on cleanup.
      }
    }
    await this.redis.del(this.sessionKey(sid));
  }

  async deleteAllForAccount(accountId: string): Promise<void> {
    const userKey = this.userSessionsKey(accountId);
    const sids = await this.redis.smembers(userKey);
    const pipeline = this.redis.multi();
    for (const sid of sids) {
      pipeline.del(this.sessionKey(sid));
    }
    pipeline.del(userKey);
    await pipeline.exec();
  }

  async acquireRefreshLock(sid: string, token: string, ttlMs: number): Promise<boolean> {
    const res = await this.redis.set(this.lockKey(sid), token, "PX", ttlMs, "NX");
    return res === "OK";
  }

  async releaseRefreshLock(sid: string, token: string): Promise<void> {
    await this.redis.eval(RELEASE_LOCK_LUA, 1, this.lockKey(sid), token);
  }
}

export class InMemorySessionStore implements SessionStore {
  private readonly sessions = new Map<string, BffSessionData>();
  private readonly locks = new Map<string, { token: string; expiresAt: number }>();

  async get(sid: string): Promise<BffSessionData | null> {
    const item = this.sessions.get(sid);
    if (!item) return null;
    if (item.refreshExpiresAt <= Date.now()) {
      this.sessions.delete(sid);
      return null;
    }
    return item;
  }

  async set(session: BffSessionData): Promise<void> {
    this.sessions.set(session.sid, session);
  }

  async delete(sid: string): Promise<void> {
    this.sessions.delete(sid);
  }

  async deleteAllForAccount(accountId: string): Promise<void> {
    for (const [sid, data] of this.sessions.entries()) {
      if (data.account.id === accountId) {
        this.sessions.delete(sid);
      }
    }
  }

  async acquireRefreshLock(sid: string, token: string, ttlMs: number): Promise<boolean> {
    const now = Date.now();
    const current = this.locks.get(sid);
    if (current && current.expiresAt > now) {
      return false;
    }
    this.locks.set(sid, { token, expiresAt: now + ttlMs });
    return true;
  }

  async releaseRefreshLock(sid: string, token: string): Promise<void> {
    const current = this.locks.get(sid);
    if (current && current.token === token) {
      this.locks.delete(sid);
    }
  }
}

const globalForStore = globalThis as unknown as {
  __cloudforgeRedisStore?: RedisSessionStore;
  __cloudforgeMemoryStore?: InMemorySessionStore;
  __cloudforgeRedisUrl?: string;
};

/** Returns a singleton SessionStore backed by Redis when REDIS_URL is configured, else in-memory fallback. */
export function getSessionStore(): SessionStore {
  const { redisUrl } = getServerEnv();
  if (redisUrl) {
    if (!globalForStore.__cloudforgeRedisStore || globalForStore.__cloudforgeRedisUrl !== redisUrl) {
      globalForStore.__cloudforgeRedisStore = new RedisSessionStore(redisUrl);
      globalForStore.__cloudforgeRedisUrl = redisUrl;
    }
    return globalForStore.__cloudforgeRedisStore;
  }

  if (!globalForStore.__cloudforgeMemoryStore) {
    globalForStore.__cloudforgeMemoryStore = new InMemorySessionStore();
  }
  return globalForStore.__cloudforgeMemoryStore;
}
