// 厂商图标：使用本地化的真实品牌 logo（来自 simple-icons / 各厂商官网 favicon）。
const logoMap: Array<{ match: string[]; src: string; name: string }> = [
    { match: ["deepseek", "深度求索"], src: "/vendors/deepseek.svg", name: "DeepSeek" },
    { match: ["qwen", "通义", "tongyi", "阿里巴巴", "alibaba"], src: "/vendors/qwen.svg", name: "Qwen" },
    { match: ["glm", "zhipu", "智谱", "bigmodel"], src: "/vendors/zhipu.png", name: "GLM" },
    { match: ["claude", "anthropic"], src: "/vendors/anthropic.svg", name: "Claude" },
    { match: ["gpt", "openai", "GPT生图"], src: "/vendors/openai.png", name: "GPT" },
    { match: ["siliconflow", "硅基流动"], src: "/vendors/siliconflow.png", name: "硅基流动" },
    { match: ["minimax"], src: "/vendors/minimax.svg", name: "MiniMax" },
    { match: ["seed", "bytedance", "字节"], src: "/vendors/bytedance.svg", name: "Seed" },
    { match: ["xai", "grok"], src: "/vendors/xai.png", name: "xAI" },
    { match: ["inclusionai", "inclusion", "ling"], src: "/vendors/inclusionai-icon.png", name: "inclusionAI" },
];

export function vendorMeta(vendor: string) {
    const value = (vendor || "").toLowerCase();
    const hit = logoMap.find((item) => item.match.some((key) => value.includes(key.toLowerCase())));
    if (hit) return { name: hit.name, src: hit.src as string | undefined, glyph: hit.name.slice(0, 1), color: "#64748B" };
    const label = (vendor || "其他").trim() || "其他";
    return { name: label, src: undefined as string | undefined, glyph: label.slice(0, 1).toUpperCase(), color: "#64748B" };
}

export function VendorIcon({ vendor, size = 16 }: { vendor: string; size?: number }) {
    const meta = vendorMeta(vendor);
    if (meta.src) {
        const raster = meta.src.endsWith(".png");
        return (
            <span
                style={{
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                    width: size,
                    height: size,
                    marginRight: 4,
                    flexShrink: 0,
                    borderRadius: 4,
                    // 位图 logo 加深/浅色都可能看不清，给白色圆角底
                    background: raster ? "#ffffff" : "transparent",
                    padding: raster ? 1 : 0,
                    boxSizing: "border-box",
                }}
            >
                <img src={meta.src} alt={meta.name} style={{ width: "100%", height: "100%", objectFit: "contain", display: "block" }} />
            </span>
        );
    }
    return (
        <span
            aria-hidden
            style={{ width: size, height: size, display: "inline-flex", alignItems: "center", justifyContent: "center", borderRadius: 9999, marginRight: 4, background: meta.color, color: "#fff", fontSize: Math.max(8, size * 0.55), fontWeight: 700, lineHeight: 1, flexShrink: 0 }}
        >
            {meta.glyph}
        </span>
    );
}
