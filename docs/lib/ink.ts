import { getStroke } from "perfect-freehand";

// The web replica of dot!'s pens. Each pen turns sampled points
// [x, y, pressure] into ink on a 2D canvas, the way the app does: a
// pressure-shaped outline for most pens, a fixed-angle nib for
// calligraphy, hue along the length for rainbow, sparkles for glitter.

export type Pt = [number, number, number];

export type PenId =
  | "ballpoint"
  | "fountain"
  | "fineliner"
  | "calligraphy"
  | "brush"
  | "marker"
  | "signature"
  | "rainbow"
  | "glitter"
  | "highlighter";

export interface Pen {
  id: PenId;
  name: string;
  size: number;
  thinning: number;
  taper: number;
  smoothing: number;
  streamline: number;
}

export const PENS: Pen[] = [
  { id: "ballpoint", name: "Ballpoint", size: 3.2, thinning: 0.25, taper: 0, smoothing: 0.6, streamline: 0.45 },
  { id: "fountain", name: "Fountain", size: 4.6, thinning: 0.62, taper: 18, smoothing: 0.62, streamline: 0.5 },
  { id: "fineliner", name: "Fineliner", size: 2.2, thinning: 0, taper: 0, smoothing: 0.5, streamline: 0.45 },
  { id: "calligraphy", name: "Calligraphy", size: 7, thinning: 0, taper: 0, smoothing: 0.5, streamline: 0.5 },
  { id: "brush", name: "Brush", size: 9, thinning: 0.75, taper: 30, smoothing: 0.7, streamline: 0.55 },
  { id: "marker", name: "Marker", size: 8, thinning: 0, taper: 0, smoothing: 0.5, streamline: 0.5 },
  { id: "signature", name: "Signature", size: 4.2, thinning: 0.85, taper: 24, smoothing: 0.7, streamline: 0.55 },
  { id: "rainbow", name: "Rainbow", size: 5.2, thinning: 0.45, taper: 10, smoothing: 0.6, streamline: 0.5 },
  { id: "glitter", name: "Glitter", size: 5.2, thinning: 0.35, taper: 6, smoothing: 0.6, streamline: 0.5 },
  { id: "highlighter", name: "Highlighter", size: 18, thinning: 0, taper: 0, smoothing: 0.5, streamline: 0.5 },
];

export const pen = (id: PenId) => PENS.find((p) => p.id === id)!;

export interface Stroke {
  pen: PenId;
  color: string;
  points: Pt[];
  scale?: number; // multiplies the pen size
  seed?: number; // glitter sparkles stay put between redraws
}

function outlinePath(points: Pt[], p: Pen, scale: number, last: boolean): Path2D {
  const outline = getStroke(points, {
    size: p.size * scale,
    thinning: p.thinning,
    smoothing: p.smoothing,
    streamline: p.streamline,
    simulatePressure: points.every((q) => q[2] === 0.5),
    start: { taper: p.taper * scale, cap: true },
    end: { taper: p.taper * scale, cap: true },
    last,
  });
  const path = new Path2D();
  if (!outline.length) return path;
  path.moveTo(outline[0][0], outline[0][1]);
  for (let i = 1; i < outline.length - 1; i++) {
    const [x0, y0] = outline[i];
    const [x1, y1] = outline[i + 1];
    path.quadraticCurveTo(x0, y0, (x0 + x1) / 2, (y0 + y1) / 2);
  }
  path.closePath();
  return path;
}

// A small, repeatable random stream (glitter must not twinkle on redraw).
function rng(seed: number) {
  let s = seed >>> 0 || 1;
  return () => {
    s ^= s << 13;
    s ^= s >>> 17;
    s ^= s << 5;
    return ((s >>> 0) % 10000) / 10000;
  };
}

export function drawStroke(ctx: CanvasRenderingContext2D, s: Stroke, last = true) {
  const p = pen(s.pen);
  const scale = s.scale ?? 1;
  const pts = s.points;
  if (!pts.length) return;
  ctx.save();
  switch (s.pen) {
    case "calligraphy": {
      // A flat nib held at 40°: thick across, hairline along.
      const a = (-40 * Math.PI) / 180;
      const dx = (Math.cos(a) * p.size * scale) / 2;
      const dy = (Math.sin(a) * p.size * scale) / 2;
      ctx.fillStyle = s.color;
      ctx.strokeStyle = s.color;
      ctx.lineWidth = 0.8;
      for (let i = 1; i < pts.length; i++) {
        const [x0, y0] = pts[i - 1];
        const [x1, y1] = pts[i];
        ctx.beginPath();
        ctx.moveTo(x0 - dx, y0 - dy);
        ctx.lineTo(x0 + dx, y0 + dy);
        ctx.lineTo(x1 + dx, y1 + dy);
        ctx.lineTo(x1 - dx, y1 - dy);
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
      }
      break;
    }
    case "rainbow": {
      // Hue follows the length written, like the app's rainbow ink.
      const path = outlinePath(pts, p, scale, last);
      let len = 0;
      const stops: [number, number, number][] = [[pts[0][0], pts[0][1], 0]];
      for (let i = 1; i < pts.length; i++) {
        len += Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]);
        stops.push([pts[i][0], pts[i][1], len]);
      }
      ctx.clip(path);
      ctx.lineCap = "round";
      ctx.lineJoin = "round";
      ctx.lineWidth = p.size * scale * 2.4;
      for (let i = 1; i < stops.length; i++) {
        ctx.strokeStyle = `hsl(${(stops[i][2] * 0.9) % 360} 92% 52%)`;
        ctx.beginPath();
        ctx.moveTo(stops[i - 1][0], stops[i - 1][1]);
        ctx.lineTo(stops[i][0], stops[i][1]);
        ctx.stroke();
      }
      break;
    }
    case "glitter": {
      const path = outlinePath(pts, p, scale, last);
      ctx.fillStyle = s.color;
      ctx.globalAlpha = 0.85;
      ctx.fill(path);
      ctx.globalAlpha = 1;
      const r = rng(s.seed ?? 7);
      for (let i = 0; i < pts.length; i += 1) {
        if (r() > 0.55) continue;
        const [x, y] = pts[i];
        const ox = (r() - 0.5) * p.size * scale * 2.2;
        const oy = (r() - 0.5) * p.size * scale * 2.2;
        const sz = 0.6 + r() * 1.6;
        ctx.fillStyle = r() > 0.5 ? "#fff7d1" : "#ffd84d";
        ctx.beginPath();
        ctx.arc(x + ox, y + oy, sz, 0, Math.PI * 2);
        ctx.fill();
        if (sz > 1.8) {
          // a little four-point twinkle
          ctx.strokeStyle = "rgba(255,255,255,.9)";
          ctx.lineWidth = 0.6;
          ctx.beginPath();
          ctx.moveTo(x + ox - sz * 2, y + oy);
          ctx.lineTo(x + ox + sz * 2, y + oy);
          ctx.moveTo(x + ox, y + oy - sz * 2);
          ctx.lineTo(x + ox, y + oy + sz * 2);
          ctx.stroke();
        }
      }
      break;
    }
    case "highlighter": {
      // Flat ends, translucent, multiplied so print stays dark under it.
      ctx.globalCompositeOperation = "multiply";
      ctx.globalAlpha = 0.42;
      ctx.strokeStyle = s.color;
      ctx.lineCap = "butt";
      ctx.lineJoin = "round";
      ctx.lineWidth = p.size * scale;
      ctx.beginPath();
      ctx.moveTo(pts[0][0], pts[0][1]);
      for (let i = 1; i < pts.length; i++) ctx.lineTo(pts[i][0], pts[i][1]);
      ctx.stroke();
      break;
    }
    case "marker": {
      ctx.globalAlpha = 0.92;
      ctx.fillStyle = s.color;
      ctx.fill(outlinePath(pts, p, scale, last));
      break;
    }
    default: {
      ctx.fillStyle = s.color;
      ctx.fill(outlinePath(pts, p, scale, last));
    }
  }
  ctx.restore();
}

// An SVG path for a stroke (for the pre-drawn ink that animates in).
export function strokeSvgPath(points: Pt[], penId: PenId, scale = 1): string {
  const p = pen(penId);
  const outline = getStroke(points, {
    size: p.size * scale,
    thinning: p.thinning,
    smoothing: p.smoothing,
    streamline: p.streamline,
    simulatePressure: false,
    start: { taper: p.taper * scale, cap: true },
    end: { taper: p.taper * scale, cap: true },
  });
  if (!outline.length) return "";
  const d = outline.reduce(
    (acc, [x0, y0], i, arr) => {
      const [x1, y1] = arr[(i + 1) % arr.length];
      acc.push(x0.toFixed(1), y0.toFixed(1), ((x0 + x1) / 2).toFixed(1), ((y0 + y1) / 2).toFixed(1));
      return acc;
    },
    ["M", outline[0][0].toFixed(1), outline[0][1].toFixed(1), "Q"],
  );
  d.push("Z");
  return d.join(" ");
}

// Sample a smooth curve (Catmull-Rom through control points) into ink
// points, with pressure that swells in the middle like a real stroke.
export function curve(ctrl: [number, number][], steps = 18, wobble = 0, seed = 1): Pt[] {
  const r = rng(seed);
  const out: Pt[] = [];
  const P = [ctrl[0], ...ctrl, ctrl[ctrl.length - 1]];
  const total = (P.length - 3) * steps;
  let k = 0;
  for (let i = 1; i < P.length - 2; i++) {
    for (let t = 0; t < steps; t++, k++) {
      const u = t / steps;
      const u2 = u * u;
      const u3 = u2 * u;
      const f = (a: number, b: number, c: number, d: number) =>
        0.5 * (2 * b + (-a + c) * u + (2 * a - 5 * b + 4 * c - d) * u2 + (-a + 3 * b - 3 * c + d) * u3);
      const x = f(P[i - 1][0], P[i][0], P[i + 1][0], P[i + 2][0]) + (r() - 0.5) * wobble;
      const y = f(P[i - 1][1], P[i][1], P[i + 1][1], P[i + 2][1]) + (r() - 0.5) * wobble;
      const pr = 0.35 + 0.55 * Math.sin((Math.PI * k) / Math.max(1, total));
      out.push([x, y, pr]);
    }
  }
  const e = ctrl[ctrl.length - 1];
  out.push([e[0], e[1], 0.3]);
  return out;
}

export const INK = {
  black: "#1c1c22",
  blue: "#2563eb",
  red: "#e11d48",
  green: "#16a34a",
  violet: "#7c3aed",
  orange: "#ea580c",
  gold: "#d4a017",
  yellow: "#facc15",
  pink: "#ec4899",
  teal: "#0d9488",
};
