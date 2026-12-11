import { apiGet, apiPost } from "@/services/api/request";

export type PackagePlan = {
    key: string;
    name: string;
    price: number;
    validDays: number;
    periodDays: number;
    creditsPerPeriod: number;
    periodCount: number;
};

export type UserPackage = {
    id: string;
    planKey: string;
    planName: string;
    group: string;
    startedAt: string;
    expiresAt: string;
    expired: boolean;
    periodStart: string;
    periodEnd: string;
    periodCredits: number;
    periodUsed: number;
    periodLeft: number;
    totalCredits: number;
    totalUsed: number;
};

export type PackageList = {
    plans: PackagePlan[];
    items: UserPackage[];
    weekUsed: number;
    monthUsed: number;
    activeCount: number;
};

export async function fetchPackages(token: string) {
    return apiGet<PackageList>("/api/v1/packages", undefined, token);
}

export async function purchasePackage(token: string, planKey: string) {
    return apiPost<{ package: UserPackage }>("/api/v1/packages/purchase", { planKey }, token);
}
