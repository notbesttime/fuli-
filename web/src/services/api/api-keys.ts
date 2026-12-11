import { apiDelete, apiGet, apiPost, apiPut } from "@/services/api/request";

export type ApiKeySummary = {
    id: string;
    name: string;
    prefix: string;
    group: string;
    groups?: string[];
    provider?: string;
    smartRoute?: boolean;
    packageKey?: boolean;
    active: boolean;
    expiresAt?: string;
    quotaLimit?: number;
    quotaUsed?: number;
    allowedModels?: string[];
    allowedIPs?: string[];
    createdAt: string;
    lastUsedAt?: string;
};

export type ApiKeyListResponse = { items: ApiKeySummary[] };

export type CreatedApiKey = {
    id: string;
    name: string;
    secret: string;
    group: string;
    groups?: string[];
    provider?: string;
    smartRoute?: boolean;
    expiresAt?: string;
    quotaLimit?: number;
    packageKey?: boolean;
    allowedModels?: string[];
    allowedIPs?: string[];
    createdAt: string;
    items?: CreatedApiKey[];
};

export type CreateApiKeyInput = {
    name: string;
    group?: string;
    groups?: string[];
    provider?: string;
    smartRoute?: boolean;
    expiresAt?: string;
    quantity?: number;
    quotaLimit?: number;
    packageKey?: boolean;
    allowedModels?: string[];
    allowedIPs?: string[];
};

export async function fetchApiKeys(token: string) {
    return apiGet<ApiKeyListResponse>("/api/v1/api-keys", undefined, token);
}

export async function createApiKey(token: string, payload: CreateApiKeyInput) {
    return apiPost<CreatedApiKey>("/api/v1/api-keys", payload, token);
}

export type UpdateApiKeyInput = {
    name?: string;
    group?: string;
    groups?: string[];
    allowedModels?: string[];
    allowedIPs?: string[];
};

export async function updateApiKey(token: string, id: string, payload: UpdateApiKeyInput) {
    return apiPut<{ updated: boolean }>(`/api/v1/api-keys/${encodeURIComponent(id)}`, payload, token);
}

export async function bulkDeleteApiKeys(token: string, ids: string[]) {
    return apiPost<{ deleted: number; skipped: string[] }>("/api/v1/api-keys/bulk-delete", { ids }, token);
}

export async function revokeApiKey(token: string, id: string) {
    return apiDelete<void>("/api/v1/api-keys/" + encodeURIComponent(id), token);
}
