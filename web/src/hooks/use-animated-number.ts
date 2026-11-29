"use client";

import { useEffect, useRef, useState } from "react";

// 数字滚动动画：首次从 0 滚到目标值；目标值变化时从当前显示值滚到新值。
export function useAnimatedNumber(target: number, duration = 700) {
    const [value, setValue] = useState(0);
    const displayed = useRef(0);

    useEffect(() => {
        const from = displayed.current;
        const to = Number.isFinite(target) ? target : 0;
        if (from === to) return;
        let frame = 0;
        const start = performance.now();
        const tick = (now: number) => {
            const progress = Math.min(1, (now - start) / duration);
            const eased = 1 - Math.pow(1 - progress, 3);
            const next = from + (to - from) * eased;
            displayed.current = next;
            setValue(next);
            if (progress < 1) frame = requestAnimationFrame(tick);
            else displayed.current = to;
        };
        frame = requestAnimationFrame(tick);
        return () => cancelAnimationFrame(frame);
    }, [target, duration]);

    return value;
}
