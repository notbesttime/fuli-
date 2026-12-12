import type { AdminModelCost, AdminPricingSetting, AdminPublicModelChannelInfo } from "@/services/api/admin";

export type MarketBillingMode = "image" | "second" | "request" | "token";
type MarketResolutionPrice = { resolution: string; billingMode: MarketBillingMode; basePrice: number; price: number | null };
export type MarketPriceTier = {
    key: string;
    description?: string;
    maxInputTokens?: number;
    inputPrice: number;
    outputPrice: number;
    cachePrice: number;
    cacheWritePrice: number;
};

export type MarketGroupPrice = {
    id: string;
    name: string;
    desc: string;
    ratio: number;
    fixedCredits?: number;
    unlockSpend?: number;
    sharedQuota?: number;
    sharedUsed?: number;
    models?: string[];
    available: boolean;
    channels: { id: string; name: string; remark: string }[];
    price: number | null;
    resolutions: MarketResolutionPrice[];
};

export type MarketPriceSet = { input: number; output: number; cache: number; cacheWrite: number };
export type MarketPriceWindow = { start: string; end: string };
export type MarketTimePricing = {
    enabled: boolean;
    timezone?: string;
    weekdays?: number[];
    peakWindows?: MarketPriceWindow[];
    peak?: Partial<MarketPriceSet>;
    offPeak?: Partial<MarketPriceSet>;
};

export type MarketModel = {
    model: string;
    vendor: string;
    tags: string[];
    billingMode: MarketBillingMode;
    basePrice: number;
    prices: MarketGroupPrice[];
    resolutions: Omit<MarketResolutionPrice, "price">[];
    kind: "image" | "video" | "text";
    desc?: string;
    // token 计费才有：输入/输出/缓存单价（元/百万 tokens）。
    inputPrice?: number;
    outputPrice?: number;
    cachePrice?: number;
    cacheWritePrice?: number;
    officialInputPrice?: number;
    officialOutputPrice?: number;
    officialCachePrice?: number;
    officialCacheWritePrice?: number;
    tiers?: MarketPriceTier[];
    // 峰谷定价（只展示，实际计费由后端按当前时段取价后再乘分组倍率）。
    timePricing?: MarketTimePricing;
    releaseDate?: string;
    order?: number;
};

export type MarketListing = { model: MarketModel; group: MarketGroupPrice };
export type MarketFilters = {
    platform: string | "all";
    groupId: string | "all";
    ratio: number | "all";
    billingMode: MarketBillingMode | "all";
    endpoint?: MarketModel["kind"] | "all";
    keyword: string;
};
export type MarketFacet = "platform" | "groupId" | "ratio" | "billingMode" | "endpoint";
export const marketEndpointLabels: Record<MarketModel["kind"], string> = {
    image: "生图",
    video: "视频",
    text: "文本",
};

export const marketBillingModeLabels: Record<MarketBillingMode, string> = {
    image: "按张",
    second: "按秒",
    request: "按次",
    token: "按量计费",
};

export function marketBillingUnit(mode: MarketBillingMode) {
    if (mode === "second") return "元/秒";
    if (mode === "request") return "元/次";
    if (mode === "token") return "元/百万 tokens";
    return "元/张";
}

const priceFormatter = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 4, useGrouping: false });

export function formatMarketPrice(value: number) {
    return priceFormatter.format(value);
}

function round4(value: number) {
    return Math.round(value * 10000) / 10000;
}

function modelKind(model: string): MarketModel["kind"] {
    const name = model.toLowerCase();
    if (name.includes("seedance") || name.includes("video") || name.includes("-h3")) return "video";
    if (name.includes("seedream") || name.includes("gpt-image") || name.includes("image")) return "image";
    if (name.startsWith("workflow:") || name.includes("sdxl") || name.includes("flux")) return "image";
    return "text";
}

// 与后端一致，人民币单价优先；仅配算力点时按 creditRate 换算，保留四位小数。
function entryPrice(entry: AdminModelCost | undefined, creditRate = 1) {
    if (!entry) return 0;
    // token 计费按输入单价展示，单位元/百万 tokens。
    if (entry.billingMode === "token") return round4(Number(entry.officialInputPrice) || Number(entry.inputPrice) || 0);
    const price = Number(entry.price) || 0;
    if (price > 0) return round4(price);
    const credits = Number(entry.credits) || 0;
    if (credits > 0) return round4(credits * creditRate);
    return 0;
}

function kindBillingMode(kind: MarketModel["kind"]): MarketBillingMode {
    if (kind === "video") return "second";
    if (kind === "text") return "request";
    return "image";
}

// 只依据公开渠道的模型、工作流、启用状态和分组判断可用性，不读取凭据。
export function buildMarketModels(costs: AdminModelCost[] | undefined, pricing: AdminPricingSetting | undefined, availableModels: string[], channels: AdminPublicModelChannelInfo[] = []): MarketModel[] {
    const groups = pricing?.groups?.length ? pricing.groups : [{ id: "default", name: "默认分组", ratio: 1, desc: "" }];
    const items = costs || [];
    const creditRate = Number(pricing?.creditRate) > 0 ? Number(pricing.creditRate) : 1;
    const modelNames = Array.from(new Set([...items.map((item) => item.model), ...availableModels].filter(Boolean)));
    return modelNames
        .map((model) => {
            const entries = items.filter((item) => item.model === model);
            const base = entries.find((item) => !item.resolution);
            const kind = modelKind(model);
            const billingMode = base?.billingMode || kindBillingMode(kind);
            const basePrice = entryPrice(base, creditRate);
            const resolutions: MarketModel["resolutions"] = entries.filter((item) => item.resolution).map((item) => ({ resolution: item.resolution || "", billingMode: item.billingMode || billingMode, basePrice: entryPrice(item, creditRate) }));
            const modelChannels = channels.filter((channel) => {
                if (!channel.enabled) return false;
                if (model.startsWith("workflow:")) {
                    return channel.workflows?.some((workflow) => workflow.enabled && model === "workflow:system:" + channel.id + ":" + workflow.kind + ":" + workflow.workflowId);
                }
                return channel.models.includes(model);
            });
            return {
                model,
                vendor: base?.vendor || entries[0]?.vendor || "",
                tags: [...new Set([...(base?.tags || entries[0]?.tags || []), ...modelConstraintTags(model)])],
                billingMode,
                basePrice,
                kind,
                desc: base?.desc || entries[0]?.desc || "",
                inputPrice: Number(base?.inputPrice) || 0,
                outputPrice: Number(base?.outputPrice) || 0,
                cachePrice: Number(base?.cachePrice) || 0,
                cacheWritePrice: Number(base?.cacheWritePrice) || 0,
                officialInputPrice: Number(base?.officialInputPrice) || 0,
                officialOutputPrice: Number(base?.officialOutputPrice) || 0,
                officialCachePrice: Number(base?.officialCachePrice) || 0,
                officialCacheWritePrice: Number(base?.officialCacheWritePrice) || 0,
                tiers: (base?.tiers || []).map((tier) => ({
                    key: tier.key,
                    description: tier.description || "",
                    maxInputTokens: Number(tier.maxInputTokens) || 0,
                    inputPrice: Number(tier.inputPrice) || 0,
                    outputPrice: Number(tier.outputPrice) || 0,
                    cachePrice: Number(tier.cachePrice) || 0,
                    cacheWritePrice: Number(tier.cacheWritePrice) || 0,
                })),
                timePricing: base?.timePricing?.enabled
                    ? {
                          enabled: true,
                          timezone: base.timePricing.timezone || "",
                          weekdays: base.timePricing.weekdays || [],
                          peakWindows: (base.timePricing.peakWindows || []).map((window) => ({ start: window.start, end: window.end })),
                          peak: { ...(base.timePricing.peak || {}) },
                          offPeak: { ...(base.timePricing.offPeak || {}) },
                      }
                    : undefined,
                releaseDate: base?.releaseDate || "",
                order: Number(base?.order) || 0,
                resolutions,
                prices: groups.map((group) => {
                    const bound = modelChannels.filter((channel) => (channel.groups?.length ? channel.groups : ["default"]).includes(group.id));
                    const available = bound.length > 0;
                    const fixed = Number(group.fixedCredits) > 0 ? Number(group.fixedCredits) : 0;
                    const useFixed = fixed > 0 && billingMode === "image";
                    return {
                        id: group.id,
                        name: group.name,
                        desc: group.desc || "",
                        ratio: group.ratio,
                        fixedCredits: fixed,
                        unlockSpend: group.unlockSpend,
                        sharedQuota: group.sharedQuota,
                        sharedUsed: group.sharedUsed,
                        models: group.models,
                        available,
                        channels: bound.map((channel) => ({ id: channel.id, name: channel.name, remark: channel.remark || "" })),
                        price: available ? round4(useFixed ? fixed : basePrice * group.ratio) : null,
                        resolutions: resolutions.map((entry) => ({ ...entry, price: available ? round4(useFixed ? fixed : entry.basePrice * group.ratio) : null })),
                    };
                }),
            };
        })
        .sort((a, b) => {
            const orderA = a.order && a.order > 0 ? a.order : Number.MAX_SAFE_INTEGER;
            const orderB = b.order && b.order > 0 ? b.order : Number.MAX_SAFE_INTEGER;
            if (orderA !== orderB) return orderA - orderB;
            const dateA = a.releaseDate || "";
            const dateB = b.releaseDate || "";
            if (dateA !== dateB) return dateB.localeCompare(dateA);
            return a.model.localeCompare(b.model);
        });
}

// 模型能力/限制标签：图生图需参考图、是否支持 4K、分辨率上限。
const CONSTRAINT_TAGS = new Set(["需参考图", "支持 4K", "4K 需 -4k 版", "仅基础尺寸"]);

function modelConstraintTags(model: string) {
    const value = model.trim().toLowerCase();
    const tags: string[] = [];
    if (value.includes("image-edit") || value.endsWith("-edit") || value.includes("-edit-")) tags.push("需参考图");
    if (value.includes("-4k")) tags.push("支持 4K");
    else if (value.includes("qwen-image")) tags.push("仅基础尺寸");
    else if (value.includes("gpt-image") || value.includes("seedream") || value.includes("image")) tags.push("4K 需 -4k 版");
    return tags;
}

export function marketConstraintTags(model: MarketModel) {
    return model.tags.filter((tag) => CONSTRAINT_TAGS.has(tag));
}

export function marketPlatform(model: MarketModel) {
    return model.vendor.trim() || "未标注厂商";
}

export function buildMarketListings(models: MarketModel[]): MarketListing[] {
    return models
        .flatMap((model) => model.prices.map((group) => ({ model, group })))
        .sort((a, b) => a.group.ratio - b.group.ratio || a.group.name.localeCompare(b.group.name) || a.model.model.localeCompare(b.model.model));
}

export function filterMarketListings(listings: MarketListing[], filters: MarketFilters): MarketListing[] {
    const keyword = filters.keyword.trim().toLocaleLowerCase();
    return listings.filter(({ model, group }) => {
        if (filters.platform !== "all" && marketPlatform(model) !== filters.platform) return false;
        if (filters.groupId !== "all" && group.id !== filters.groupId) return false;
        if (filters.ratio !== "all" && group.ratio !== filters.ratio) return false;
        if (filters.billingMode !== "all" && model.billingMode !== filters.billingMode) return false;
        if (filters.endpoint && filters.endpoint !== "all" && model.kind !== filters.endpoint) return false;
        if (keyword && ![model.model, model.vendor, ...model.tags].some((value) => value.toLocaleLowerCase().includes(keyword))) return false;
        return true;
    });
}

export function marketFacetEnabled(listings: MarketListing[], filters: MarketFilters, facet: MarketFacet, value: string | number) {
    return filterMarketListings(listings, { ...filters, [facet]: value } as MarketFilters).length > 0;
}
