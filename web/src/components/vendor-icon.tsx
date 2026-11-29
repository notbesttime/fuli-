// 模型厂商图标：按厂商给出配色与标识，用于卡片与表格。
import type { CSSProperties } from "react";

type VendorMeta = { label: string; color: string; glyph: string };

const vendorMetas: Array<{ match: string[]; meta: VendorMeta }> = [
    { match: ["deepseek", "深度求索"], meta: { label: "DeepSeek", color: "#4D6BFE", glyph: "🐳" } },
    { match: ["qwen", "通义", "tongyi"], meta: { label: "Qwen", color: "#7B61FF", glyph: "Q" } },
    { match: ["glm", "zhipu", "智谱"], meta: { label: "GLM", color: "#155EEF", glyph: "GLM" } },
    { match: ["claude", "anthropic"], meta: { label: "Claude", color: "#D97757", glyph: "✳" } },
    { match: ["gpt", "openai"], meta: { label: "GPT", color: "#10A37F", glyph: "GPT" } },
    { match: ["siliconflow", "硅基流动"], meta: { label: "硅基流动", color: "#2D7DD2", glyph: "S" } },
    { match: ["minimax"], meta: { label: "MiniMax", color: "#FF6B35", glyph: "M" } },
    { match: ["ling", "inclusionai", "蚂蚁"], meta: { label: "Ling", color: "#0EA5E9", glyph: "L" } },
    { match: ["seed", "bytedance", "字节"], meta: { label: "Seed", color: "#22C55E", glyph: "S" } },
    { match: ["awa"], meta: { label: "AWA", color: "#10B981", glyph: "A" } },
];

export function vendorMeta(vendor: string): VendorMeta {
    const value = (vendor || "").toLowerCase();
    const hit = vendorMetas.find((item) => item.match.some((key) => value.includes(key)));
    if (hit) return hit.meta;
    const label = (vendor || "其他").trim();
    return { label, color: "#64748B", glyph: label.slice(0, 1).toUpperCase() || "?" };
}

const baseStyle: CSSProperties = {
    width: 16,
    height: 16,
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    borderRadius: 9999,
    marginRight: 4,
    fontSize: 9,
    fontWeight: 700,
    lineHeight: 1,
    color: "#fff",
    flexShrink: 0,
};

export function VendorIcon({ vendor, size = 16 }: { vendor: string; size?: number }) {
    const meta = vendorMeta(vendor);
    return (
        <span aria-hidden style={{ ...baseStyle, width: size, height: size, background: meta.color, fontSize: Math.max(8, size * 0.55) }}>
            {meta.glyph}
        </span>
    );
}
