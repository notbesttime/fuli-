"use client";

import { Select } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

type CanvasModelSelectProps = {
    value: string;
    options: string[];
    onChange: (value: string) => void;
    title?: string;
    placeholder?: string;
    emptyText?: string;
};

// 画布助手内的模型选择：只列出模型广场已开放的同类模型，直接切换当前会话使用的模型。
export function CanvasModelSelect({ value, options, onChange, title = "模型", placeholder = "选择模型", emptyText = "暂无可用模型，请先在后台「模型与价格」开放" }: CanvasModelSelectProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    if (!options.length) {
        return (
            <div className="space-y-1.5">
                <div className="text-xs font-medium" style={{ color: theme.node.muted }}>{title}</div>
                <div className="text-xs leading-4" style={{ color: theme.node.muted }}>{emptyText}</div>
            </div>
        );
    }
    return (
        <div className="space-y-1.5">
            <div className="text-xs font-medium" style={{ color: theme.node.muted }}>{title}</div>
            <Select
                size="small"
                showSearch
                value={value && options.includes(value) ? value : undefined}
                placeholder={placeholder}
                options={options.map((model) => ({ label: model, value: model }))}
                onChange={onChange}
                getPopupContainer={() => document.body}
                styles={{ popup: { root: { zIndex: 1400 } } }}
                style={{ width: "100%" }}
                className="canvas-model-select"
            />
        </div>
    );
}
