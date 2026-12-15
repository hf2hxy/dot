"use client";

import { motion } from "motion/react";
import { useId, useMemo } from "react";
import { curve, pen, strokeSvgPath, type PenId, type Pt } from "@/lib/ink";

// Ink that writes itself in: the stroke's real outline (perfect-freehand),
// revealed along its centreline like a nib moving across the page.
export function AnimatedInk({
  ctrl, points, penId = "ballpoint", color = "#1c1c22", delay = 0, duration = 0.9, scale = 1, play = true, steps = 16, rainbow = false,
}: {
  ctrl?: [number, number][];
  points?: Pt[];
  penId?: PenId;
  color?: string;
  delay?: number;
  duration?: number;
  scale?: number;
  play?: boolean;
  steps?: number;
  rainbow?: boolean;
}) {
  const id = useId().replace(/:/g, "");
  const pts = useMemo(() => points ?? curve(ctrl!, steps, 0.6, ctrl!.length * 7), [ctrl, points, steps]);
  const outline = useMemo(() => strokeSvgPath(pts, penId, scale), [pts, penId, scale]);
  const centre = useMemo(() => "M " + pts.map((p) => `${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join(" L "), [pts]);
  const width = pen(penId).size * scale * 2.6 + 6;
  const [minX, maxX] = useMemo(() => {
    const xs = pts.map((p) => p[0]);
    return [Math.min(...xs), Math.max(...xs)];
  }, [pts]);

  return (
    <g>
      <defs>
        <mask id={`m${id}`} maskUnits="userSpaceOnUse">
          <motion.path
            d={centre}
            fill="none"
            stroke="#fff"
            strokeWidth={width}
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ pathLength: 0 }}
            animate={{ pathLength: play ? 1 : 0 }}
            transition={{ duration, delay, ease: [0.45, 0.05, 0.35, 1] }}
          />
        </mask>
        {rainbow && (
          <linearGradient id={`g${id}`} gradientUnits="userSpaceOnUse" x1={minX} x2={maxX} y1="0" y2="0">
            {["#ff3b3b", "#ff9f1a", "#ffe11a", "#35d45b", "#22b8ff", "#6b5bff", "#e040fb"].map((c, i, a) => (
              <stop key={c} offset={i / (a.length - 1)} stopColor={c} />
            ))}
          </linearGradient>
        )}
      </defs>
      <path d={outline} fill={rainbow ? `url(#g${id})` : color} mask={`url(#m${id})`} />
    </g>
  );
}

// Handwritten text that appears left to right, as if being written.
export function WrittenText({
  x, y, text, size = 34, color = "#1c1c22", delay = 0, duration = 1.1, play = true, font = "var(--font-caveat)", weight = 600,
}: {
  x: number; y: number; text: string; size?: number; color?: string; delay?: number; duration?: number; play?: boolean; font?: string; weight?: number;
}) {
  const id = useId().replace(/:/g, "");
  const w = text.length * size * 0.52 + 20;
  return (
    <g>
      <defs>
        <clipPath id={`c${id}`}>
          <motion.rect
            x={x - 4}
            y={y - size}
            height={size * 1.5}
            initial={{ width: 0 }}
            animate={{ width: play ? w : 0 }}
            transition={{ duration, delay, ease: "linear" }}
          />
        </clipPath>
      </defs>
      <text x={x} y={y} fontSize={size} fill={color} fontFamily={font} fontWeight={weight} clipPath={`url(#c${id})`}>
        {text}
      </text>
    </g>
  );
}
