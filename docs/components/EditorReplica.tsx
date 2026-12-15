"use client";

import { AnimatePresence, motion, useInView } from "motion/react";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Eraser, Hand, Highlighter, Lasso, Maximize2, Minus, MousePointer2, PaintBucket, PenLine, Plus, Redo2, Shapes,
  Star, Trash2, Type, Undo2, ChevronUp, ChevronDown,
} from "lucide-react";
import { drawStroke, INK, PENS, type PenId, type Pt, type Stroke } from "@/lib/ink";
import { AnimatedInk, WrittenText } from "./AnimatedInk";
import { Logo, Window } from "./ui";

type Tool = "pen" | "highlighter" | "eraser";
const SWATCHES = [INK.black, INK.blue, INK.red, INK.green, INK.violet, INK.orange, INK.pink, INK.teal];

// The page's own ink, written in on load (coordinates on a 1000 × 640 page).
function PrewrittenPage({ play }: { play: boolean }) {
  const t = (s: number) => 0.35 + s; // seconds after the window appears
  return (
    <svg viewBox="0 0 1000 640" style={{ position: "absolute", inset: 0, width: "100%", height: "100%" }} aria-hidden>
      <WrittenText x={92} y={96} text="Weekly ideas" size={58} weight={700} delay={t(0)} duration={1.1} play={play} />
      <AnimatedInk ctrl={[[90, 118], [200, 124], [330, 116], [420, 121]]} penId="rainbow" rainbow scale={1.15} delay={t(1.05)} duration={0.7} play={play} />

      {/* to-do list with checks */}
      <AnimatedInk ctrl={[[98, 176], [106, 186], [126, 160]]} penId="fountain" color={INK.green} delay={t(1.7)} duration={0.35} play={play} steps={10} />
      <WrittenText x={146} y={186} text="Finish the DAA revision" size={36} delay={t(1.95)} duration={1.0} play={play} />

      <AnimatedInk ctrl={[[98, 236], [106, 246], [126, 220]]} penId="fountain" color={INK.green} delay={t(3.0)} duration={0.35} play={play} steps={10} />
      <AnimatedInk ctrl={[[262, 236], [340, 234], [420, 237]]} penId="highlighter" color="#fde047" scale={1.4} delay={t(3.3)} duration={0.5} play={play} />
      <WrittenText x={146} y={246} text="Annotate lecture 7 PDF" size={36} delay={t(3.3)} duration={1.0} play={play} />

      <AnimatedInk ctrl={[[100, 298], [126, 298]]} penId="ballpoint" color={INK.violet} delay={t(4.4)} duration={0.25} play={play} steps={6} />
      <AnimatedInk ctrl={[[116, 290], [127, 298], [116, 306]]} penId="ballpoint" color={INK.violet} delay={t(4.6)} duration={0.2} play={play} steps={6} />
      <WrittenText x={146} y={306} text="Try the glitter pen" size={36} color={INK.violet} delay={t(4.7)} duration={0.9} play={play} />
      {[...Array(5)].map((_, i) => (
        <motion.circle key={i} cx={420 + i * 14} cy={292 + (i % 2) * 10} r={2 + (i % 3)} fill="#facc15"
          initial={{ scale: 0, opacity: 0 }} animate={play ? { scale: [0, 1.4, 1], opacity: 1 } : {}} transition={{ delay: t(5.6) + i * 0.06, duration: 0.4 }} />
      ))}

      {/* a small diagram, Excalidraw-style */}
      <motion.g initial={{ opacity: 0 }} animate={{ opacity: play ? 1 : 0 }} transition={{ delay: t(5.9), duration: 0.3 }}>
        <rect x="610" y="150" width="150" height="74" rx="14" fill="#ede9fe" stroke="#7c3aed" strokeWidth="2.5" />
        <text x="685" y="195" textAnchor="middle" fontFamily="var(--font-kalam)" fontWeight="700" fontSize="24" fill="#4c1d95">Idea</text>
      </motion.g>
      <motion.g initial={{ opacity: 0 }} animate={{ opacity: play ? 1 : 0 }} transition={{ delay: t(6.5), duration: 0.3 }}>
        <rect x="780" y="300" width="150" height="74" rx="14" fill="#fce7f3" stroke="#db2777" strokeWidth="2.5" />
        <text x="855" y="345" textAnchor="middle" fontFamily="var(--font-kalam)" fontWeight="700" fontSize="24" fill="#831843">Notes</text>
      </motion.g>
      <AnimatedInk ctrl={[[700, 226], [730, 290], [776, 330]]} penId="fineliner" color="#475569" scale={1.2} delay={t(6.2)} duration={0.4} play={play} />
      <AnimatedInk ctrl={[[760, 318], [778, 334], [756, 340]]} penId="fineliner" color="#475569" scale={1.2} delay={t(6.55)} duration={0.2} play={play} steps={6} />

      <WrittenText x={612} y={470} text="↙ write anywhere on this page" size={30} color="#8b5cf6" delay={t(7.0)} duration={1.0} play={play} />
    </svg>
  );
}

export default function EditorReplica() {
  const shell = useRef<HTMLDivElement>(null);
  const paper = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const inView = useInView(shell, { margin: "-10%" });
  const [play, setPlay] = useState(false);

  const [tool, setTool] = useState<Tool>("pen");
  const [penId, setPenId] = useState<PenId>("fountain");
  const [color, setColor] = useState<string>(INK.blue);
  const [picker, setPicker] = useState(false);
  const [strokes, setStrokes] = useState<Stroke[]>([]);
  const [redo, setRedo] = useState<Stroke[]>([]);
  const live = useRef<Stroke | null>(null);
  const last = useRef<{ x: number; y: number; t: number; p: number } | null>(null);

  const [focus, setFocus] = useState(false);
  const [hint, setHint] = useState(false);
  const [toast, setToast] = useState<string | null>(null);
  const [badge, setBadge] = useState<null | { title: string; name: string; desc: string }>(null);
  const queued = useRef<typeof badge>(null);
  const earned = useRef(0);

  useEffect(() => {
    if (inView && !play) setPlay(true);
  }, [inView, play]);

  // "Press F for focus mode", a few seconds after the page appears.
  useEffect(() => {
    if (!play) return;
    const a = setTimeout(() => setHint(true), 8600);
    const b = setTimeout(() => setHint(false), 14600);
    return () => { clearTimeout(a); clearTimeout(b); };
  }, [play]);

  const say = useCallback((msg: string) => {
    setToast(msg);
    window.clearTimeout((say as unknown as { t?: number }).t);
    (say as unknown as { t?: number }).t = window.setTimeout(() => setToast(null), 2500);
  }, []);

  // Badges wait while focus mode is on, then slide in once it ends.
  const award = useCallback((b: NonNullable<typeof badge>) => {
    if (focus) queued.current = b;
    else setBadge(b);
  }, [focus]);
  useEffect(() => {
    if (!focus && queued.current) {
      const b = queued.current;
      queued.current = null;
      const t = setTimeout(() => setBadge(b), 500);
      return () => clearTimeout(t);
    }
  }, [focus]);
  useEffect(() => {
    if (!badge) return;
    const t = setTimeout(() => setBadge(null), 3600);
    return () => clearTimeout(t);
  }, [badge]);

  const toggleFocus = useCallback(() => {
    setHint(false);
    setFocus((f) => {
      const on = !f;
      say(on ? "Focus mode · no badges or pop-ups · press F or Esc to exit" : "Focus mode off");
      return on;
    });
  }, [say]);

  // ---- drawing ----
  const redraw = useCallback(() => {
    const c = canvas.current;
    if (!c) return;
    const ctx = c.getContext("2d")!;
    const dpr = window.devicePixelRatio || 1;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, c.width, c.height);
    for (const s of strokes) drawStroke(ctx, s);
    if (live.current) drawStroke(ctx, live.current, false);
  }, [strokes]);

  useEffect(() => {
    const c = canvas.current;
    const p = paper.current;
    if (!c || !p) return;
    const fit = () => {
      const r = p.getBoundingClientRect();
      const dpr = window.devicePixelRatio || 1;
      c.width = Math.round(r.width * dpr);
      c.height = Math.round(r.height * dpr);
      c.style.width = `${r.width}px`;
      c.style.height = `${r.height}px`;
      redraw();
    };
    fit();
    const ro = new ResizeObserver(fit);
    ro.observe(p);
    return () => ro.disconnect();
  }, [redraw]);
  useEffect(() => { redraw(); }, [redraw]);

  const scaleNow = () => (paper.current ? paper.current.getBoundingClientRect().width / 1000 : 1) * 1.6;

  const point = (e: React.PointerEvent): Pt => {
    const r = paper.current!.getBoundingClientRect();
    const x = e.clientX - r.left;
    const y = e.clientY - r.top;
    const t = performance.now();
    let p = 0.5;
    if (e.pointerType === "pen" && e.pressure > 0) p = e.pressure;
    else if (last.current) {
      // no stylus: faster strokes come out thinner, like a real nib
      const v = Math.hypot(x - last.current.x, y - last.current.y) / Math.max(1, t - last.current.t);
      p = last.current.p * 0.7 + Math.max(0.22, Math.min(1, 1.05 - v * 0.35)) * 0.3;
    }
    last.current = { x, y, t, p };
    return [x, y, p];
  };

  const eraseAt = (x: number, y: number) => {
    const r = 14;
    setStrokes((ss) => {
      const keep = ss.filter((s) => !s.points.some((q) => Math.hypot(q[0] - x, q[1] - y) < r));
      return keep.length === ss.length ? ss : keep;
    });
  };

  const onDown = (e: React.PointerEvent) => {
    if (e.button !== 0) return;
    (e.target as Element).setPointerCapture(e.pointerId);
    setPicker(false);
    last.current = null;
    const pt = point(e);
    if (tool === "eraser") {
      eraseAt(pt[0], pt[1]);
      return;
    }
    live.current = {
      pen: tool === "highlighter" ? "highlighter" : penId,
      color: tool === "highlighter" ? "#fde047" : penId === "glitter" ? "#d4a017" : color,
      points: [pt],
      scale: scaleNow(),
      seed: Math.floor(Math.random() * 1e6),
    };
    redraw();
  };
  const onMove = (e: React.PointerEvent) => {
    if (tool === "eraser" && e.buttons === 1) {
      const pt = point(e);
      eraseAt(pt[0], pt[1]);
      return;
    }
    if (!live.current) return;
    const events = (e.nativeEvent as PointerEvent).getCoalescedEvents?.() ?? [e.nativeEvent];
    for (const ce of events) live.current.points.push(point(ce as unknown as React.PointerEvent));
    redraw();
  };
  const onUp = () => {
    const s = live.current;
    live.current = null;
    if (!s || s.points.length < 2) { redraw(); return; }
    setStrokes((ss) => [...ss, s]);
    setRedo([]);
    earned.current++;
    if (earned.current === 3) award({ title: "BADGE UNLOCKED", name: "First ink", desc: "You wrote on the dot! website" });
    if (earned.current === 12) award({ title: "LEVEL UP", name: "Level 2 · Sketcher", desc: "Keep writing to fill the next ring" });
  };

  const undo = useCallback(() => {
    if (!strokes.length) return;
    setRedo((r) => [...r, strokes[strokes.length - 1]]);
    setStrokes(strokes.slice(0, -1));
  }, [strokes]);
  const redoOne = useCallback(() => {
    if (!redo.length) return;
    setStrokes((ss) => [...ss, redo[redo.length - 1]]);
    setRedo(redo.slice(0, -1));
  }, [redo]);

  // Keys work while the editor is on screen: F, Esc, 1–9, ⌘Z.
  useEffect(() => {
    if (!inView) return;
    const on = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement)?.closest("input, textarea")) return;
      const mod = e.metaKey || e.ctrlKey;
      if (mod && e.key.toLowerCase() === "z") {
        e.preventDefault();
        if (e.shiftKey) redoOne(); else undo();
      } else if (!mod && e.key.toLowerCase() === "f") {
        toggleFocus();
      } else if (e.key === "Escape" && focus) {
        toggleFocus();
      } else if (!mod && /^[1-9]$/.test(e.key)) {
        const p = PENS[Number(e.key) - 1];
        if (p) { setTool(p.id === "highlighter" ? "highlighter" : "pen"); if (p.id !== "highlighter") setPenId(p.id); say(`${p.name} pen`); }
      } else if (!mod && e.key.toLowerCase() === "e") {
        setTool("eraser");
      } else if (!mod && e.key.toLowerCase() === "p") {
        setTool("pen");
      }
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, [inView, focus, toggleFocus, undo, redoOne, say]);

  const dockBtn = (active: boolean, onClick: () => void, icon: React.ReactNode, label: string) => (
    <button
      key={label}
      onClick={onClick}
      aria-label={label}
      title={label}
      style={{
        width: 34, height: 34, borderRadius: 9, display: "grid", placeItems: "center",
        background: active ? "var(--violet)" : "transparent", color: active ? "#fff" : "#d8d7e0",
        transition: "background .15s",
      }}
    >
      {icon}
    </button>
  );

  const chrome = { transition: "opacity .35s ease, transform .35s ease", opacity: focus ? 0 : 1, pointerEvents: focus ? "none" : "auto" } as const;

  return (
    <div ref={shell} style={{ position: "relative" }}>
      <Window title={`Weekly ideas — dot! · you@gmail.com`}>
        <div style={{ position: "relative", background: "var(--desk)", padding: "70px clamp(10px, 4vw, 56px) 76px" }}>
          {/* the dock */}
          <div
            style={{
              position: "absolute", top: 14, left: "50%", transform: "translateX(-50%)", zIndex: 5,
              display: "flex", alignItems: "center", gap: 2, padding: 5, borderRadius: 14,
              background: "#26272c", boxShadow: "0 8px 24px rgba(0,0,0,.45), inset 0 0 0 1px rgba(255,255,255,.06)",
              maxWidth: "calc(100% - 20px)", overflowX: "auto",
            }}
          >
            {dockBtn(false, () => say("Lasso: select ink to move or restyle"), <Lasso size={17} />, "Lasso")}
            {dockBtn(false, () => say("Select tool"), <MousePointer2 size={17} />, "Select")}
            {dockBtn(tool === "pen", () => { setTool("pen"); setPicker((v) => tool === "pen" ? !v : true); }, <PenLine size={17} />, "Pen")}
            {dockBtn(tool === "highlighter", () => { setTool("highlighter"); setPicker(false); }, <Highlighter size={17} />, "Highlighter")}
            {dockBtn(tool === "eraser", () => { setTool("eraser"); setPicker(false); }, <Eraser size={17} />, "Eraser")}
            {dockBtn(false, () => say("Shapes: draw roughly and hold to snap clean"), <Shapes size={17} />, "Shapes")}
            {dockBtn(false, () => say("Fill"), <PaintBucket size={17} />, "Fill")}
            {dockBtn(false, () => say("Text in handwriting fonts"), <Type size={17} />, "Text")}
            <button aria-label="Laser" title="Laser pointer" onClick={() => say("Laser pointer")} style={{ width: 34, height: 34, display: "grid", placeItems: "center" }}>
              <span style={{ width: 16, height: 16, borderRadius: "50%", background: "#e11d48", boxShadow: "0 0 0 3px rgba(225,29,72,.25), 0 0 10px #e11d48" }} />
            </button>
            {dockBtn(false, () => say("Pan · hold Space"), <Hand size={17} />, "Pan")}
            <span style={{ width: 1, height: 22, background: "rgba(255,255,255,.1)", margin: "0 4px" }} />
            <button aria-label="Colour" onClick={() => { setTool("pen"); setPicker((v) => !v); }} style={{ width: 34, height: 34, borderRadius: 9, display: "grid", placeItems: "center", background: "#1d1e22" }}>
              <span style={{ width: 14, height: 14, borderRadius: "50%", background: tool === "highlighter" ? "#fde047" : color, boxShadow: "0 0 0 2px rgba(255,255,255,.25)" }} />
            </button>
            {dockBtn(false, () => say("Favourite pens · keys 1–8"), <Star size={17} />, "Favourites")}
          </div>

          {/* pen picker */}
          <AnimatePresence>
            {picker && (
              <motion.div
                initial={{ opacity: 0, y: -8, scale: 0.97 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={{ opacity: 0, y: -6, scale: 0.98 }}
                transition={{ duration: 0.18 }}
                style={{
                  position: "absolute", top: 62, left: "50%", translateX: "-50%", zIndex: 6, width: 330, maxWidth: "calc(100% - 20px)",
                  background: "#232428", borderRadius: 14, padding: 14, boxShadow: "0 20px 50px rgba(0,0,0,.6), inset 0 0 0 1px rgba(255,255,255,.07)",
                }}
              >
                <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: ".08em", color: "var(--muted)", marginBottom: 8 }}>PEN</div>
                <div style={{ display: "grid", gridTemplateColumns: "repeat(3, 1fr)", gap: 6 }}>
                  {PENS.filter((p) => p.id !== "highlighter").map((p, i) => (
                    <button key={p.id} onClick={() => { setPenId(p.id); setTool("pen"); }}
                      style={{ padding: "8px 8px", borderRadius: 9, textAlign: "left", fontSize: 12.5, display: "flex", justifyContent: "space-between",
                        background: penId === p.id ? "rgba(139,92,246,.22)" : "#1b1c20", boxShadow: penId === p.id ? "inset 0 0 0 1px var(--violet)" : "none" }}>
                      <span>{p.name}</span><span style={{ color: "var(--faint)" }}>{i + 1}</span>
                    </button>
                  ))}
                </div>
                <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: ".08em", color: "var(--muted)", margin: "14px 0 8px" }}>COLOUR</div>
                <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  {SWATCHES.map((c) => (
                    <button key={c} aria-label={`Colour ${c}`} onClick={() => { setColor(c); setTool("pen"); }}
                      style={{ width: 26, height: 26, borderRadius: "50%", background: c, boxShadow: color === c ? "0 0 0 2px #232428, 0 0 0 4px var(--violet)" : "inset 0 0 0 1px rgba(255,255,255,.15)" }} />
                  ))}
                </div>
              </motion.div>
            )}
          </AnimatePresence>

          {/* undo / redo / clear, top right */}
          <div style={{ ...chrome, position: "absolute", top: 14, right: 14, display: "flex", gap: 2, padding: 5, borderRadius: 12, background: "#26272c" }} className="hide-sm">
            {dockBtn(false, undo, <Undo2 size={16} />, "Undo (⌘Z)")}
            {dockBtn(false, redoOne, <Redo2 size={16} />, "Redo (⇧⌘Z)")}
            {dockBtn(false, () => { setStrokes([]); setRedo([]); say("Cleared your ink"); }, <Trash2 size={16} />, "Clear your ink")}
          </div>

          {/* the page */}
          <div
            ref={paper}
            style={{
              position: "relative", width: "100%", aspectRatio: "1000 / 640", background: "#fdfdfb", borderRadius: 3,
              boxShadow: "0 18px 50px rgba(0,0,0,.55), 0 0 0 1px rgba(0,0,0,.4)",
              backgroundImage: "linear-gradient(90deg, transparent 7.3%, rgba(239,68,68,.35) 7.3%, rgba(239,68,68,.35) 7.45%, transparent 7.45%), repeating-linear-gradient(transparent 0, transparent calc(9.375% - 1px), rgba(59,130,246,.22) calc(9.375% - 1px), rgba(59,130,246,.22) 9.375%)",
              cursor: tool === "eraser" ? "cell" : "crosshair", touchAction: "none", overflow: "hidden",
            }}
          >
            <PrewrittenPage play={play} />
            <canvas
              ref={canvas}
              style={{ position: "absolute", inset: 0 }}
              onPointerDown={onDown}
              onPointerMove={onMove}
              onPointerUp={onUp}
              onPointerCancel={onUp}
              aria-label="Write here"
            />
          </div>

          {/* bottom corners */}
          <div style={{ ...chrome, position: "absolute", left: 14, bottom: 16, display: "flex", alignItems: "center", gap: 8 }}>
            <div style={{ width: 40, height: 40, borderRadius: "50%", background: "#26272c", display: "grid", placeItems: "center" }}><Logo size={26} /></div>
            <div className="hide-sm" style={{ display: "flex", alignItems: "center", gap: 6, height: 38, padding: "0 10px", borderRadius: 12, background: "#26272c", fontSize: 13 }}>
              <ChevronUp size={15} color="#aaa" /> <span className="mono">1 / 1</span> <ChevronDown size={15} color="#aaa" /> <Plus size={15} color="#aaa" style={{ marginLeft: 6 }} />
            </div>
          </div>
          <div style={{ ...chrome, position: "absolute", right: 14, bottom: 16, display: "flex", alignItems: "center", gap: 10, height: 38, padding: "0 12px", borderRadius: 12, background: "#26272c", fontSize: 13 }}>
            <span className="hide-sm" style={{ color: "var(--violet-2)" }}>Stylus pressure</span>
            <span className="hide-sm" style={{ width: 1, height: 18, background: "rgba(255,255,255,.1)" }} />
            <Minus size={15} color="#bbb" /> <span className="mono">125%</span> <Plus size={15} color="#bbb" /> <Maximize2 size={14} color="#bbb" />
          </div>

          {/* focus hint */}
          <AnimatePresence>
            {hint && !focus && (
              <motion.button
                onClick={toggleFocus}
                initial={{ opacity: 0, y: 16 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: 10 }}
                transition={{ duration: 0.35, ease: [0.22, 1, 0.36, 1] }}
                style={{
                  position: "absolute", left: "50%", bottom: 22, translateX: "-50%", zIndex: 7, display: "flex", alignItems: "center", gap: 14,
                  padding: "12px 22px 12px 14px", borderRadius: 16, background: "#1e1f24", border: "2px solid var(--violet)",
                  boxShadow: "0 16px 40px rgba(0,0,0,.6)", textAlign: "left", whiteSpace: "nowrap",
                }}
              >
                <span style={{ width: 40, height: 40, borderRadius: 10, background: "var(--violet)", display: "grid", placeItems: "center", fontWeight: 800, fontSize: 19, color: "#fff" }}>F</span>
                <span>
                  <span style={{ display: "block", fontWeight: 800, fontSize: 16 }}>Press F for focus mode</span>
                  <span style={{ display: "block", color: "var(--muted)", fontSize: 13 }}>No badges or pop-ups while you write</span>
                </span>
              </motion.button>
            )}
          </AnimatePresence>

          {/* toast */}
          <AnimatePresence>
            {toast && (
              <motion.div
                key={toast}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0 }}
                style={{ position: "absolute", left: "50%", translateX: "-50%", bottom: hint && !focus ? 100 : 22, zIndex: 8,
                  padding: "7px 14px", borderRadius: 999, background: "#26272c", fontSize: 13, whiteSpace: "nowrap", boxShadow: "0 8px 20px rgba(0,0,0,.4)" }}
              >
                {toast}
              </motion.div>
            )}
          </AnimatePresence>

          {/* badge slide-in */}
          <AnimatePresence>
            {badge && (
              <motion.div
                initial={{ x: -380, opacity: 0 }}
                animate={{ x: 0, opacity: 1 }}
                exit={{ x: -380, opacity: 0 }}
                transition={{ type: "spring", stiffness: 260, damping: 26 }}
                style={{
                  position: "absolute", left: 18, top: 74, zIndex: 9, display: "flex", alignItems: "center", gap: 14, padding: "14px 18px 14px 14px",
                  borderRadius: 14, background: "linear-gradient(90deg, rgba(249,115,22,.22), rgba(30,31,36,1) 70%)", border: "1px solid rgba(255,255,255,.08)",
                  boxShadow: "0 20px 50px rgba(0,0,0,.6)", maxWidth: 340,
                }}
              >
                <motion.span
                  initial={{ rotate: -30, scale: 0.6 }}
                  animate={{ rotate: 0, scale: 1 }}
                  transition={{ type: "spring", stiffness: 300, damping: 12, delay: 0.15 }}
                  style={{ width: 48, height: 48, borderRadius: "50%", flex: "none", display: "grid", placeItems: "center", fontSize: 22,
                    background: "radial-gradient(circle at 35% 30%, #fdba74, #f97316 60%, #c2410c)", boxShadow: "0 0 0 4px rgba(249,115,22,.25)" }}
                >
                  {badge.title === "LEVEL UP" ? "⭐" : "✍️"}
                </motion.span>
                <span>
                  <span style={{ display: "block", fontSize: 11, fontWeight: 800, letterSpacing: ".08em", color: "#fdba74" }}>{badge.title}</span>
                  <span style={{ display: "block", fontWeight: 800, fontSize: 16 }}>{badge.name}</span>
                  <span style={{ display: "block", color: "var(--muted)", fontSize: 12.5 }}>{badge.desc}</span>
                </span>
              </motion.div>
            )}
          </AnimatePresence>

          {focus && (
            <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} style={{ position: "absolute", top: 20, right: 18, fontSize: 12, color: "var(--violet-2)", display: "flex", gap: 6, alignItems: "center" }}>
              <span style={{ width: 7, height: 7, borderRadius: "50%", background: "var(--violet)", boxShadow: "0 0 10px var(--violet)" }} /> Focus
            </motion.div>
          )}
        </div>
      </Window>
      <style>{`@media (max-width: 720px) { .hide-sm { display: none !important; } }`}</style>
    </div>
  );
}
