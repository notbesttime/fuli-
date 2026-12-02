"use client";

import { useMemo, useState, type ReactNode } from "react";
import { ArrowUp, Brain, FolderOpen, ImageIcon, Menu, Settings2, Square, Upload, Video } from "lucide-react";
import { Button, Dropdown, Popover, Progress, Tooltip } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { canvasAgentInputBudget } from "../agent/canvas-agent-memory";
import { reasoningLevelLabel, reasoningLevelOptions, reasoningSupportForModel, resolveReasoningLevel, type ReasoningLevel } from "@/lib/model-reasoning";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasNodeType, type CanvasAgentConfig, type CanvasAgentContextUsage, type CanvasAgentSkillSelection, type CanvasAssistantReference } from "../types";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";
import { CanvasAgentSkillPopover } from "./canvas-agent-skill-popover";
import { CanvasImageSettingsPopover } from "./canvas-image-settings-popover";
import { CanvasPromptChipInput } from "./canvas-prompt-chip-input";
import { CanvasVideoSettingsPopover } from "./canvas-video-settings-popover";

// 模型广场没有返回文本模型时的内置兜底（均在本站白名单内）。
const builtinTextModels = ["deepseek-ai/DeepSeek-V3.2", "deepseek-ai/DeepSeek-R1", "Qwen/Qwen3.5-35B-A3B", "zai-org/GLM-4.5-Air"];

export type CanvasAssistantComposerProps = {
    prompt: string;
    isRunning: boolean;
    codexControls?: ReactNode;
    contextUsage?: CanvasAgentContextUsage;
    references: CanvasAssistantReference[];
    availableReferences?: CanvasResourceReference[];
    pendingReferences?: CanvasResourceReference[];
    selectedSkills?: CanvasAgentSkillSelection[];
    agentConfig: CanvasAgentConfig;
    onAgentConfigChange: (patch: Partial<CanvasAgentConfig>) => void;
    onPromptChange: (prompt: string) => void;
    onReferenceIdsChange: (ids: string[]) => void;
    onSkillSelect?: (skill: CanvasAgentSkillSelection) => void;
    onSkillRemove?: (id: string, source: CanvasAgentSkillSelection["source"]) => void;
    onSubmit: (prompt?: string, referenceIds?: string[]) => void | Promise<void>;
    onStop?: () => void;
    onOpenUpload: () => void;
    onOpenAssets: () => void;
    onPasteImage: (file: File) => void;
};

export function CanvasAssistantComposer({
    prompt,
    isRunning,
    codexControls,
    contextUsage,
    references,
    availableReferences,
    pendingReferences,
    selectedSkills,
    agentConfig,
    onAgentConfigChange,
    onPromptChange,
    onReferenceIdsChange,
    onSkillSelect,
    onSkillRemove,
    onSubmit,
    onStop,
    onOpenUpload,
    onOpenAssets,
    onPasteImage,
}: CanvasAssistantComposerProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const effectiveConfig = useEffectiveConfig();
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const reasoningModel = agentConfig.textModel || effectiveConfig.textModel || effectiveConfig.model;
    const reasoningLevel = resolveReasoningLevel(reasoningModel, agentConfig) as ReasoningLevel;
    const reasoningSupport = reasoningSupportForModel(reasoningModel);
    const reasoningAdjustable = reasoningSupport === "graded" || reasoningSupport === "toggle" || reasoningSupport === "effort";
    const reasoningTitle = reasoningSupport === "fixed" ? "该模型固定开启思考，无法调节" : reasoningSupport === "none" ? "该模型不支持思考强度" : `思考强度：${reasoningLevelLabel(reasoningLevel)}`;
    const codexMode = agentConfig.mode === "codex";
    const [contextOpen, setContextOpen] = useState(false);
    const contextWindow = codexMode ? contextUsage?.contextWindow : canvasAgentInputBudget(effectiveConfig.textModel || effectiveConfig.model);
    const contextLimit = typeof contextWindow === "number" && Number.isFinite(contextWindow) && contextWindow > 0 ? contextWindow : undefined;
    const contextPercent = contextUsage && contextLimit ? Math.round(contextUsage.tokens / contextLimit * 100) : undefined;
    const contextLabel = contextPercent === undefined ? "—" : contextPercent + "%";
    const [usedTokens, totalTokens, remainingTokens] = [
        contextUsage?.tokens, contextLimit,
        contextUsage && contextLimit ? Math.max(0, contextLimit - contextUsage.tokens) : undefined,
    ].map((value) => value == null ? "—" : value.toLocaleString("en-US", { notation: "compact", maximumFractionDigits: 1 }));
    const textOptions = useMemo(() => {
        const configured = effectiveConfig.textModels?.length ? effectiveConfig.textModels : effectiveConfig.models || [];
        return configured.length ? configured : builtinTextModels;
    }, [effectiveConfig.models, effectiveConfig.textModels]);
    const imageOptions = effectiveConfig.imageModels || [];
    const videoOptions = effectiveConfig.videoModels || [];
    const currentTextModel = agentConfig.textModel || effectiveConfig.textModel || effectiveConfig.model;
    const currentImageModel = agentConfig.imageModel || effectiveConfig.imageModel || "";
    const currentVideoModel = agentConfig.videoModel || effectiveConfig.videoModel || "";
    const imageConfig = useMemo(
        () => ({ ...effectiveConfig, model: currentImageModel || effectiveConfig.model, imageModel: currentImageModel, quality: agentConfig.imageQuality, size: agentConfig.imageSize }),
        [agentConfig.imageQuality, agentConfig.imageSize, currentImageModel, effectiveConfig],
    );
    const videoConfig = useMemo(
        () => ({ ...effectiveConfig, model: currentVideoModel || effectiveConfig.model, videoModel: currentVideoModel, activeChannelId: effectiveConfig.videoChannelId || effectiveConfig.activeChannelId, vquality: agentConfig.videoQuality, size: agentConfig.videoSize }),
        [agentConfig.videoQuality, agentConfig.videoSize, currentVideoModel, effectiveConfig],
    );
    const promptReferences = useMemo(() => {
        const seen = new Set<string>();
        return [...(availableReferences || []), ...references.map(assistantToPromptReference)].filter((reference) => {
            if (seen.has(reference.nodeId)) return false;
            seen.add(reference.nodeId);
            return true;
        });
    }, [availableReferences, references]);
    const submit = (nextPrompt = prompt, referenceIds = references.map((reference) => reference.id)) => onSubmit(nextPrompt, referenceIds);

    return (
        <div className="px-2 pb-2" onWheelCapture={(event) => event.stopPropagation()}>
            <div className="rounded-2xl border px-3 pb-3 pt-3" style={{ background: theme.toolbar.panel, borderColor: theme.node.stroke }}>
                <CanvasPromptChipInput
                    value={prompt}
                    references={promptReferences}
                    pendingReferences={pendingReferences}
                    skills={selectedSkills}
                    onSkillRemove={onSkillRemove}
                    onChange={onPromptChange}
                    onReferenceIdsChange={onReferenceIdsChange}
                    onPasteImage={onPasteImage}
                    onSubmit={submit}
                    className="thin-scrollbar min-h-20 max-h-[220px] w-full px-1 py-0 text-sm leading-5"
                    style={{ color: theme.node.text }}
                    placeholder="描述创作目标，或让我继续操作画布"
                    placeholderClassName="!left-1 !top-0"
                />
                <div className="@container mt-2 flex items-center justify-between gap-2">
                    <div className="flex min-w-0 flex-1 items-center gap-1">
                        <Dropdown
                            trigger={["click"]}
                            menu={{
                                items: [
                                    { key: "upload", icon: <Upload className="size-4" />, label: "上传文件" },
                                    { key: "assets", icon: <FolderOpen className="size-4" />, label: "我的素材" },
                                ],
                                onClick: ({ key }) => (key === "upload" ? onOpenUpload() : onOpenAssets()),
                            }}
                        >
                            <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8" style={{ color: theme.node.text }} icon={<Menu className="size-4" />} aria-label="添加素材" />
                        </Dropdown>
                        {onSkillSelect && onSkillRemove ? <CanvasAgentSkillPopover selectedSkills={selectedSkills} onSelect={onSkillSelect} onDeleteSelected={onSkillRemove} /> : null}
                        {codexControls}
                        <div className="hidden min-w-0 items-center gap-1 @min-[440px]:flex">
                            <CanvasImageSettingsPopover
                                config={imageConfig}
                                placement="topLeft"
                                showCount={false}
                                buttonIcon={<ImageIcon className="size-3.5" />}
                                buttonClassName="!h-8 !max-w-[116px] !justify-start !rounded-full !px-2.5"
                                modelOptions={imageOptions}
                                currentModel={currentImageModel}
                                onModelChange={(model) => onAgentConfigChange({ imageModel: model })}
                                onConfigChange={(key, value) => {
                                    if (key === "quality") onAgentConfigChange({ imageQuality: value });
                                    else if (key === "size") onAgentConfigChange({ imageSize: value });
                                }}
                            />
                            <CanvasVideoSettingsPopover
                                config={videoConfig}
                                placement="topLeft"
                                visualOnly
                                buttonIcon={<Video className="size-3.5" />}
                                buttonClassName="!h-8 !max-w-[124px] !justify-start !rounded-full !px-2.5"
                                modelOptions={videoOptions}
                                currentModel={currentVideoModel}
                                onModelChange={(model) => onAgentConfigChange({ videoModel: model })}
                                onConfigChange={(key, value) => {
                                    if (key === "vquality") onAgentConfigChange({ videoQuality: value });
                                    else if (key === "size") onAgentConfigChange({ videoSize: value });
                                }}
                            />
                        </div>
                        <Popover
                            trigger={["click"]}
                            placement="topLeft"
                            content={
                                <div className="flex w-56 flex-col gap-2 p-1">
                                    <CanvasImageSettingsPopover
                                        config={imageConfig}
                                        placement="topLeft"
                                        showCount={false}
                                        buttonIcon={<ImageIcon className="size-3.5" />}
                                        buttonClassName="!h-8 !w-full !justify-start !rounded-full !px-2.5"
                                        modelOptions={imageOptions}
                                        currentModel={currentImageModel}
                                        onModelChange={(model) => onAgentConfigChange({ imageModel: model })}
                                        onConfigChange={(key, value) => {
                                            if (key === "quality") onAgentConfigChange({ imageQuality: value });
                                            else if (key === "size") onAgentConfigChange({ imageSize: value });
                                        }}
                                    />
                                    <CanvasVideoSettingsPopover
                                        config={videoConfig}
                                        placement="topLeft"
                                        visualOnly
                                        buttonIcon={<Video className="size-3.5" />}
                                        buttonClassName="!h-8 !w-full !justify-start !rounded-full !px-2.5"
                                        modelOptions={videoOptions}
                                        currentModel={currentVideoModel}
                                        onModelChange={(model) => onAgentConfigChange({ videoModel: model })}
                                        onConfigChange={(key, value) => {
                                            if (key === "vquality") onAgentConfigChange({ videoQuality: value });
                                            else if (key === "size") onAgentConfigChange({ videoSize: value });
                                        }}
                                    />
                                </div>
                            }
                        >
                            <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8 @min-[440px]:hidden" style={{ color: theme.node.text }} icon={<Settings2 className="size-4" />} aria-label="图片和视频参数" title="图片 / 视频参数" />
                        </Popover>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                        {!codexControls && textOptions.length ? (
                            <Dropdown
                                trigger={["click"]}
                                placement="topRight"
                                menu={{
                                    selectable: true,
                                    selectedKeys: [currentTextModel],
                                    items: [
                                        ...textOptions.map((model) => ({ key: model, label: model })),
                                        { type: "divider" as const },
                                        { key: "__add_model__", label: "＋ 添加模型 / 接入自己的 API" },
                                    ],
                                    onClick: ({ key }) => {
                                        if (key === "__add_model__") {
                                            openConfigDialog(true);
                                            return;
                                        }
                                        onAgentConfigChange({ textModel: key });
                                    },
                                }}
                            >
                                <Button type="text" size="small" className="!h-8 !max-w-[120px] !min-w-0 !px-2 text-xs" style={{ color: theme.node.text }} title={`文本模型：${currentTextModel || "未选择"}（可在此导入模型广场模型或接入自己的 API）`}>
                                    <span className="truncate">{shortModelName(currentTextModel)}</span>
                                </Button>
                            </Dropdown>
                        ) : null}
                        {!codexControls ? (
                        <Dropdown
                            trigger={["click"]}
                            placement="topRight"
                            disabled={!reasoningAdjustable}
                            menu={{
                                selectable: true,
                                selectedKeys: [reasoningLevel],
                                items: reasoningLevelOptions.map((item) => ({ key: item.value, label: item.label })),
                                onClick: ({ key }) => onAgentConfigChange({ textReasoningLevel: key as ReasoningLevel, textReasoningEnabled: key !== "off" }),
                            }}
                        >
                            <Button
                                type="text"
                                shape="circle"
                                className="!h-8 !w-8 !min-w-8"
                                disabled={!reasoningAdjustable}
                                style={{ color: theme.node.text, background: reasoningLevel !== "off" ? theme.toolbar.activeBg : undefined }}
                                icon={<Brain className="size-4" />}
                                title={reasoningTitle}
                                aria-label={reasoningTitle}
                            />
                        </Dropdown>
                        ) : null}
                        <Popover
                            trigger="click"
                            placement="topRight"
                            arrow={false}
                            open={contextOpen}
                            onOpenChange={setContextOpen}
                            styles={{ container: { padding: 0, background: theme.toolbar.panel, border: "1px solid " + theme.node.stroke, borderRadius: 16 } }}
                            content={
                                <div data-canvas-no-zoom tabIndex={-1} className="w-[348px] p-4 text-xs leading-5 outline-none" style={{ color: theme.node.muted }}>
                                    <div className="opacity-65">当前会话 · 上下文{codexMode ? "窗口" : "预算"}占用</div>
                                    <div className="mt-0.5 text-sm font-semibold" style={{ color: theme.node.text }}>上下文已用 {contextLabel}</div>
                                    <div className="mb-3 mt-4 flex items-baseline justify-between">
                                        <span><strong className="text-2xl tracking-tight" style={{ color: theme.node.text }}>{usedTokens}</strong> / {totalTokens} Token</span>
                                        <span>剩余 {remainingTokens}</span>
                                    </div>
                                    <div className="flex justify-between">
                                        <span>上下文{codexMode ? "窗口" : "预算"}占用</span>
                                        <strong style={{ color: theme.node.text }}>{contextLabel}</strong>
                                    </div>
                                    <div className="relative my-1 h-3">
                                        <Progress className="!block !leading-none" percent={contextPercent ?? 0} showInfo={false} size={["100%", 12]} strokeColor={theme.node.text} railColor={theme.node.faint} />
                                    </div>
                                    <div className="mt-2 text-[11px] leading-4 opacity-65">当前 {usedTokens} / {totalTokens}（{codexMode ? "Codex 上报" : "会话估算"}）</div>
                                    <div className="mt-3 flex items-center justify-between leading-4">
                                        <span className="flex items-center gap-2"><span className="size-2 rounded-full" style={{ background: theme.node.faint }} />未使用</span>
                                        <span>{remainingTokens}</span>
                                    </div>
                                    <div className="mt-3 flex justify-between border-t pt-2 text-[11px] leading-4 opacity-65" style={{ borderColor: theme.node.stroke }}>
                                        <span>{codexMode ? "Codex 上报" : "Agent 会话估算"} · 不是计费 Token</span>
                                    </div>
                                </div>
                            }
                        >
                            <Tooltip placement="top" open={contextOpen ? false : undefined} title={contextPercent === undefined ? "上下文尚未计算" : "上下文剩余 " + Math.max(0, 100 - contextPercent) + "%"} color={theme.canvas.background} styles={{ container: { color: theme.node.text, border: "1px solid " + theme.node.stroke, borderRadius: 6, fontSize: 12, padding: "4px 8px" } }}>
                                <Button data-canvas-no-zoom type="text" className="!h-8 !gap-1.5 !rounded-full !px-2 !text-xs" style={{ color: theme.node.muted, background: theme.toolbar.itemHover }} aria-label="上下文用量" aria-expanded={contextOpen}>
                                    <Progress type="circle" percent={contextPercent ?? 0} size={18} strokeWidth={14} showInfo={false} strokeColor={theme.node.text} railColor={theme.node.stroke} />
                                    <span className={codexMode ? "@max-[340px]:sr-only" : "@max-[294px]:sr-only"}>{contextLabel}</span>
                                </Button>
                            </Tooltip>
                        </Popover>
                        <Button
                            type="primary"
                            shape="circle"
                            className="!size-10 !min-w-10"
                            disabled={!isRunning && !prompt.trim()}
                            onClick={() => (isRunning ? onStop?.() : void submit())}
                            aria-label={isRunning ? "停止" : "发送"}
                            icon={isRunning ? <Square className="size-4 fill-current" /> : <ArrowUp className="size-4" />}
                        />
                    </div>
                </div>
            </div>
        </div>
    );
}

function shortModelName(model: string) {
    const name = (model || "").split("/").pop() || model || "选择模型";
    return name.length > 22 ? `${name.slice(0, 21)}…` : name;
}

export function assistantToPromptReference(reference: CanvasAssistantReference): CanvasResourceReference {
    const kind = reference.type === CanvasNodeType.Video ? "video" : reference.type === CanvasNodeType.Audio ? "audio" : reference.type === CanvasNodeType.Text ? "text" : "image";
    return { id: reference.id, nodeId: reference.id, kind, label: reference.label || reference.title, title: reference.title, previewUrl: reference.dataUrl || reference.url, text: reference.text, active: true };
}
