"use client";

import { AnimatePresence, motion, useInView, useMotionValue, useTransform } from "motion/react";
import { useEffect, useMemo, useRef, useState } from "react";
import { FileText, FolderOpen, Search, WifiOff } from "lucide-react";
import { curve, drawStroke, INK, PENS, type PenId } from "@/lib/ink";
import { AnimatedInk, WrittenText } from "./AnimatedInk";
import { Reveal, useGlow } from "./ui";

function Card({ children, span = 1, style }: { children: React.ReactNode; span?: number; style?: React.CSSProperties }) {
  const ref = useGlow<HTMLDivElement>();
  return (
    <motion.div
      ref={ref}
      className="card glow feature"
      initial={{ opacity: 0, y: 36 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: "-60px" }}
      transition={{ duration: 0.8, ease: [0.22, 1, 0.36, 1] }}
      style={{ gridColumn: `span ${span}`, padding: 26, ...style }}
    >
      {children}
    </motion.div>
  );
}
function CardHead({ kicker, title, body }: { kicker: string; title: string; body: string }) {
  return (
    <div style={{ position: "relative", zIndex: 1 }}>
      <div style={{ fontSize: 12, fontWeight: 700, letterSpacing: ".08em", color: "var(--violet-2)", textTransform: "uppercase" }}>{kicker}</div>
      <h3 style={{ fontSize: 24, letterSpacing: "-0.02em", margin: "8px 0 8px", lineHeight: 1.15 }}>{title}</h3>
      <p style={{ color: "var(--muted)", margin: 0, fontSize: 15 }}>{body}</p>
    </div>
  );
}

// ---- nine pens, drawn by the same ink engine as the editor ----
const PEN_COLORS: Record<PenId, string> = {
  ballpoint: INK.blue, fountain: INK.black, fineliner: INK.teal, calligraphy: INK.violet, brush: INK.red,
  marker: INK.orange, signature: "#1e3a8a", rainbow: "#000", glitter: INK.gold, highlighter: "#fde047",
};
function PenRow({ id, name, i, hover }: { id: PenId; name: string; i: number; hover: boolean }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const inView = useInView(ref, { once: true });
  useEffect(() => {
    const c = ref.current;
    if (!c || !inView) return;
    const dpr = window.devicePixelRatio || 1;
    const W = 230, H = 40;
    c.width = W * dpr; c.height = H * dpr;
    const ctx = c.getContext("2d")!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const pts = curve([[8, 26], [50, 10], [92, 30], [140, 12], [186, 28], [222, 16]], 14, 0.4, i + 3);
    let k = 2;
    let raf = 0;
    const step = () => {
      ctx.clearRect(0, 0, W, H);
      drawStroke(ctx, { pen: id, color: PEN_COLORS[id], points: pts.slice(0, k), scale: id === "highlighter" ? 0.9 : 1, seed: i * 99 + 1 });
      k += 3;
      if (k <= pts.length + 2) raf = requestAnimationFrame(step);
    };
    const t = setTimeout(() => (raf = requestAnimationFrame(step)), i * 90);
    return () => { clearTimeout(t); cancelAnimationFrame(raf); };
  }, [id, i, inView, hover]);
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 14, padding: "6px 10px", borderRadius: 10, background: "#fbfbf9" }}>
      <span style={{ width: 92, fontSize: 13, color: "#3f3f46", fontWeight: 600 }}>{name}</span>
      <canvas ref={ref} style={{ width: 230, height: 40, maxWidth: "calc(100% - 106px)" }} />
    </div>
  );
}
function PensCard() {
  const [hover, setHover] = useState(false);
  return (
    <Card span={2}>
      <div style={{ display: "grid", gridTemplateColumns: "minmax(0,1fr) minmax(0,1.15fr)", gap: 28, alignItems: "center" }} className="stack-sm">
        <CardHead kicker="Nine pens" title="Every nib you'd want, with real pressure." body="Fountain, calligraphy, a speed-sensitive signature pen, rainbow and glitter. Strokes are smoothed into curves while you write, with tapered ends and a stabiliser you can tune. Hover to ink them again." />
        <div onMouseEnter={() => setHover((h) => !h)} style={{ display: "grid", gap: 6, padding: 12, borderRadius: 14, background: "#ececea", boxShadow: "inset 0 0 0 1px rgba(0,0,0,.06)" }}>
          {PENS.map((p, i) => <PenRow key={p.id} id={p.id} name={p.name} i={i} hover={hover} />)}
        </div>
      </div>
    </Card>
  );
}

// ---- diagrams: drag a box, the connector stays stuck ----
function DiagramCard() {
  const area = useRef<HTMLDivElement>(null);
  const ax = useMotionValue(0), ay = useMotionValue(0);
  const bx = useMotionValue(0), by = useMotionValue(0);
  const A = { x: 22, y: 40, w: 120, h: 58 }, B = { x: 176, y: 160, w: 124, h: 58 };
  const path = useTransform([ax, ay, bx, by], ([x1, y1, x2, y2]: number[]) => {
    const sx = A.x + A.w / 2 + x1, sy = A.y + A.h + y1;
    const ex = B.x + x2, ey = B.y + B.h / 2 + y2;
    return `M ${sx} ${sy} C ${sx} ${sy + 60}, ${ex - 70} ${ey}, ${ex - 6} ${ey}`;
  });
  const head = useTransform([bx, by], ([x2, y2]: number[]) => {
    const ex = B.x + x2 - 4, ey = B.y + B.h / 2 + y2;
    return `M ${ex - 12} ${ey - 7} L ${ex} ${ey} L ${ex - 12} ${ey + 7}`;
  });
  const box = (b: typeof A, x: typeof ax, y: typeof ay, fill: string, stroke: string, ink: string, label: string) => (
    <motion.div
      drag
      dragConstraints={area}
      dragMomentum={false}
      whileDrag={{ scale: 1.04, cursor: "grabbing" }}
      style={{
        x, y, position: "absolute", left: b.x, top: b.y, width: b.w, height: b.h, borderRadius: 14, cursor: "grab",
        background: fill, border: `2.5px solid ${stroke}`, display: "grid", placeItems: "center",
        fontFamily: "var(--font-kalam)", fontWeight: 700, fontSize: 22, color: ink, userSelect: "none", touchAction: "none",
        boxShadow: "0 6px 16px rgba(0,0,0,.12)",
      }}
    >
      {label}
    </motion.div>
  );
  return (
    <Card>
      <CardHead kicker="Diagrams" title="Connectors that stick." body="11 shapes, fills, bendable arrows and text inside boxes. Drag a box: its arrow follows." />
      <div ref={area} style={{ position: "relative", height: 270, marginTop: 20, borderRadius: 14, background: "#fbfbf9", overflow: "hidden",
        backgroundImage: "radial-gradient(rgba(0,0,0,.13) 1px, transparent 1px)", backgroundSize: "18px 18px" }}>
        <svg style={{ position: "absolute", inset: 0, width: "100%", height: "100%", pointerEvents: "none" }}>
          <motion.path d={path} fill="none" stroke="#475569" strokeWidth={2.4} strokeLinecap="round" />
          <motion.path d={head} fill="none" stroke="#475569" strokeWidth={2.4} strokeLinecap="round" strokeLinejoin="round" />
        </svg>
        {box(A, ax, ay, "#ede9fe", "#7c3aed", "#4c1d95", "Lecture")}
        {box(B, bx, by, "#dcfce7", "#16a34a", "#14532d", "Summary")}
        <span style={{ position: "absolute", right: 12, bottom: 10, fontSize: 12, color: "#71717a" }}>drag the boxes ↔</span>
      </div>
    </Card>
  );
}

// ---- PDF: a lecture page with ink and Find ----
function PdfCard() {
  const ref = useRef<HTMLDivElement>(null);
  const play = useInView(ref, { once: true, margin: "-60px" });
  const [find, setFind] = useState(false);
  useEffect(() => {
    if (!play) return;
    const t = setTimeout(() => setFind(true), 2600);
    return () => clearTimeout(t);
  }, [play]);
  return (
    <Card>
      <CardHead kicker="Annotate any PDF" title="Write on slides and papers." body="Exports keep the original pages, so text stays selectable. ⌘F finds text inside the PDF." />
      <div ref={ref} style={{ position: "relative", marginTop: 20, borderRadius: 12, background: "#fff", height: 270, overflow: "hidden", boxShadow: "0 10px 30px rgba(0,0,0,.35)" }}>
        <div style={{ padding: "18px 20px", color: "#1f2937", fontSize: 12 }}>
          <div style={{ display: "inline-block", background: "#2563eb", color: "#fff", fontWeight: 700, fontSize: 11, padding: "2px 8px", borderRadius: 5 }}>Q4</div>
          <span style={{ fontWeight: 700, marginLeft: 8, fontSize: 13 }}>Show that X = {"{"}(x₁, x₂): 9x₁² + 4x₂² ≤ 36{"}"} is convex.</span>
          <p style={{ margin: "10px 0 0", lineHeight: 1.6, color: "#374151" }}>
            A set S is <mark style={{ background: find ? "rgba(250,204,21,.65)" : "transparent", transition: "background .4s", padding: "0 2px", borderRadius: 3 }}>convex</mark> if for any two points X₁, X₂ ∈ S, every point of the
            segment joining them also belongs to S. Take λX₁ + (1−λ)X₂, 0 ≤ λ ≤ 1 …
          </p>
          <svg viewBox="0 0 160 110" style={{ width: 150, marginTop: 8 }}>
            <ellipse cx="80" cy="55" rx="40" ry="50" fill="#a7f3d0" stroke="#059669" strokeWidth="2" />
            <line x1="20" y1="55" x2="140" y2="55" stroke="#6b7280" />
            <line x1="80" y1="2" x2="80" y2="108" stroke="#6b7280" />
          </svg>
        </div>
        <svg viewBox="0 0 400 270" style={{ position: "absolute", inset: 0, width: "100%", height: "100%", pointerEvents: "none" }}>
          <AnimatedInk ctrl={[[200, 150], [240, 132], [292, 140], [320, 160]]} penId="fountain" color={INK.red} delay={0.3} duration={0.5} play={play} />
          <WrittenText x={214} y={196} text="ellipse ⇒ convex ✓" size={24} color={INK.red} delay={0.8} duration={1.1} play={play} />
          <AnimatedInk ctrl={[[54, 178], [70, 150], [104, 176]]} penId="ballpoint" color={INK.blue} delay={1.9} duration={0.4} play={play} />
        </svg>
        <AnimatePresence>
          {find && (
            <motion.div initial={{ opacity: 0, y: -8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0 }}
              style={{ position: "absolute", top: 10, right: 10, display: "flex", alignItems: "center", gap: 8, padding: "6px 10px", borderRadius: 10, background: "#26272c", color: "#eee", fontSize: 12 }}>
              <Search size={13} /> convex <span style={{ color: "#9b9aab" }}>1 of 3</span>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </Card>
  );
}

// ---- handwriting fonts ----
const FONTS = [
  { name: "Shantell Sans", css: "var(--font-shantell)" },
  { name: "Caveat", css: "var(--font-caveat)" },
  { name: "Kalam", css: "var(--font-kalam)" },
  { name: "Patrick Hand", css: "var(--font-patrick)" },
];
function FontsCard() {
  const [i, setI] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const inView = useInView(ref);
  useEffect(() => {
    if (!inView) return;
    const t = setInterval(() => setI((v) => (v + 1) % FONTS.length), 1800);
    return () => clearInterval(t);
  }, [inView]);
  return (
    <Card>
      <CardHead kicker="Handwriting fonts" title="Type, and it still looks written." body="Five bundled handwriting fonts, embedded in every PDF you export." />
      <div ref={ref} style={{ marginTop: 20, height: 150, borderRadius: 14, background: "#fbfbf9", display: "grid", placeItems: "center", position: "relative", overflow: "hidden" }}>
        <AnimatePresence mode="wait">
          <motion.div key={i} initial={{ opacity: 0, y: 14, filter: "blur(4px)" }} animate={{ opacity: 1, y: 0, filter: "blur(0px)" }} exit={{ opacity: 0, y: -14, filter: "blur(4px)" }}
            transition={{ duration: 0.4 }} style={{ fontFamily: FONTS[i].css, fontSize: 38, color: "#1c1c22", textAlign: "center", lineHeight: 1.1 }}>
            Meeting at 4 pm ✎
            <div style={{ fontFamily: "var(--font-inter)", fontSize: 12, color: "#71717a", marginTop: 8 }}>{FONTS[i].name}</div>
          </motion.div>
        </AnimatePresence>
      </div>
    </Card>
  );
}

function FilesCard() {
  return (
    <Card>
      <CardHead kicker="Yours, offline" title="Plain files, in a folder you choose." body="No account needed to write. Autosaves every 20 s. Opens and saves Xournal++ .xopp, or self-contained .dott with images and PDF inside." />
      <div style={{ marginTop: 20, display: "grid", gap: 8 }}>
        {[
          { icon: <FileText size={16} />, name: "Compiler-Design-ans.dott", meta: "63 pages · 2.1 MB" },
          { icon: <FileText size={16} />, name: "compiler-design.xopp", meta: "Xournal++ · 15 pages" },
          { icon: <FolderOpen size={16} />, name: "~/Documents/dot", meta: "18 notebooks" },
          { icon: <WifiOff size={16} />, name: "Works with Wi-Fi off", meta: "always" },
        ].map((f, i) => (
          <motion.div key={f.name} initial={{ opacity: 0, x: -16 }} whileInView={{ opacity: 1, x: 0 }} viewport={{ once: true }} transition={{ delay: i * 0.08 }}
            style={{ display: "flex", alignItems: "center", gap: 10, padding: "10px 12px", borderRadius: 10, background: "#202127", fontSize: 13.5 }}>
            <span style={{ color: "var(--violet-2)" }}>{f.icon}</span>
            <span style={{ flex: 1, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{f.name}</span>
            <span style={{ color: "var(--faint)", fontSize: 12 }}>{f.meta}</span>
          </motion.div>
        ))}
      </div>
    </Card>
  );
}

export default function Features() {
  const items = useMemo(() => [<PensCard key="p" />, <DiagramCard key="d" />, <PdfCard key="pdf" />, <FontsCard key="f" />, <FilesCard key="files" />], []);
  return (
    <section id="features" className="section">
      <div className="wrap">
        <Reveal>
          <span className="eyebrow">Features</span>
          <h2 className="h2">Everything you need.<br /><span style={{ color: "var(--muted)" }}>Nothing in your way.</span></h2>
          <p className="lead">A full-screen page, one floating dock, and the tools that make handwritten notes useful. Every card below is live: try it.</p>
        </Reveal>
        <div className="bento" style={{ marginTop: 48 }}>
          {items}
        </div>
      </div>
      <style>{`
        .bento { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 18px; }
        @media (max-width: 1000px) { .bento { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
        @media (max-width: 680px) { .bento { grid-template-columns: minmax(0, 1fr); } .bento .feature { grid-column: span 1 !important; } .stack-sm { grid-template-columns: minmax(0,1fr) !important; } }
      `}</style>
    </section>
  );
}
