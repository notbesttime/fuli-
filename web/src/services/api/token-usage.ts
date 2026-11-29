import { apiGet, compactApiParams } from "@/services/api/request";

export type TokenUsageRange = "today" | "24h" | "7d" | "30d" | "custom";

export type TokenUsage = {
    calls: number;
    inputTokens: number;
    outputTokens: number;
    cacheTokens: number;
    totalTokens: number;
    avgRpm: number;
    avgTpm: number;
};

export async function fetchTokenUsage(token: string, range: TokenUsageRange, start?: string, end?: string) {
    return apiGet<TokenUsage>("/api/v1/dashboard/token-usage", compactApiParams({ range, start: range === "custom" ? start : "", end: range === "custom" ? end : "" }), token);
}
