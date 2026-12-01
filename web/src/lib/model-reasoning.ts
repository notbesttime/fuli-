// 思考强度：不同厂商参数不同，按模型能力注入对应字段。
export type ReasoningLevel = "off" | "low" | "medium" | "high";

export const reasoningLevelOptions: Array<{ value: ReasoningLevel; label: string }> = [
    { value: "off", label: "关闭" },
    { value: "low", label: "低" },
    { value: "medium", label: "中" },
    { value: "high", label: "高" },
];

// graded=可分档（enable_thinking + thinking_budget），toggle=仅开关（thinking.type），fixed=模型固定开启，none=不支持。
export function reasoningSupportForModel(model: string): "graded" | "toggle" | "effort" | "fixed" | "none" {
    const value = (model || "").trim().toLowerCase();
    if (!value) return "none";
    if (/deepseek-r1|qwen3-vl.*thinking|qwen3-omni.*thinking/.test(value)) return "fixed";
    if (/qwen3\.5|qwen3-|qwen3\//.test(value)) return "graded";
    if (/deepseek-v3\.2|glm-4\.5|zai-org\/glm/.test(value)) return "toggle";
    // OpenAI 风格推理模型（gpt-5 / gpt-6 / o 系列）：用 reasoning_effort 控制思考强度。
    if (/gpt-[56]|(?:^|[\/\-])o[1-9](?:[\/\-]|$)/.test(value)) return "effort";
    return "none";
}

// 思考强度默认值：effort 类模型默认开启中等思考，用户可手动关闭。
export function resolveReasoningLevel(model: string, config: { textReasoningLevel?: ReasoningLevel; textReasoningEnabled?: boolean }): ReasoningLevel {
    if (config.textReasoningLevel) return config.textReasoningLevel;
    if (config.textReasoningEnabled) return "medium";
    return reasoningSupportForModel(model) === "effort" ? "medium" : "off";
}

const THINKING_BUDGET: Record<string, number> = { low: 512, medium: 2048, high: 8192 };

// 把思考强度翻译成上游参数；返回是否实际注入了参数。
export function applyReasoningParams(body: Record<string, unknown>, model: string, level: ReasoningLevel): boolean {
    const support = reasoningSupportForModel(model);
    if (support === "none" || support === "fixed" || level === undefined) return false;
    const value = (model || "").trim().toLowerCase();
    if (support === "effort") {
        if (level !== "off") body.reasoning_effort = level;
        return true;
    }
    if (support === "graded") {
        body.enable_thinking = level !== "off";
        if (level !== "off") body.thinking_budget = THINKING_BUDGET[level] || THINKING_BUDGET.medium;
        return true;
    }
    body.thinking = { type: level === "off" ? "disabled" : "enabled" };
    return true;
}

export function reasoningLevelLabel(level: ReasoningLevel) {
    return reasoningLevelOptions.find((item) => item.value === level)?.label || "关闭";
}
