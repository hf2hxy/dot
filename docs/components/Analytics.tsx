"use client";

import { motion, useInView } from "motion/react";
import { useMemo, useRef, useState } from "react";
import { Calendar, ChevronLeft, Clock, Flame, Moon, PenTool, Star, Trash2, TrendingUp, Zap } from "lucide-react";
import { BADGES, TOOLS_USED } from "@/lib/data";
import { Avatar, CountUp, Reveal, Window } from "./ui";

const TILES = [
  { label: "Today", value: 135, fmt: "time", sub: "of writing", icon: Clock, c1: "#6366f1", c2: "#8b5cf6" },
  { label: "This week", value: 518, fmt: "time", sub: "since Monday", icon: Calendar, c1: "#06b6d4", c2: "#3b82f6" },
  { label: "All time", value: 518, fmt: "time", sub: "on 3 days", icon: TrendingUp, c1: "#10b981", c2: "#22c55e" },
  { label: "Streak", value: 3, fmt: "days", sub: "in a row, now", icon: Zap, c1: "#f97316", c2: "#ef4444" },
  { label: "Longest streak", value: 3, fmt: "days", sub: "best run", icon: Star, c1: "#f59e0b", c2: "#f97316" },
  { label: "Strokes", value: 10239, fmt: "n", sub: "pen and highlighter", icon: PenTool, c1: "#ec4899", c2: "#a855f7" },
];

function TimeValue({ minutes }: { minutes: number }) {
  const h = Math.floor(minutes / 60);
  return h > 0 ? (
    <><CountUp to={h} /> h <CountUp to={minutes % 60} /> min</>
  ) : (
    <><CountUp to={minutes} /> min</>
  );
}

// A year of writing, made up but plausible: busier on weekdays and lately.
function useYear() {
  return useMemo(() => {
    let s = 12345;
    const r = () => ((s = (s * 1103515245 + 12345) % 2147483648) / 2147483648);
    return Array.from({ length: 53 }, (_, w) =>
      Array.from({ length: 7 }, (_, d) => {
        const recent = w / 53;
        const weekday = d < 5 ? 1 : 0.55;
        const v = r() * weekday * (0.35 + recent);
        return v < 0.32 ? 0 : v < 0.48 ? 1 : v < 0.62 ? 2 : v < 0.78 ? 3 : 4;
      }),
    );
  }, []);
}
const HEAT = ["#232429", "#4a1d6e", "#7e22ce", "#a855f7", "#e9d5ff"];
const MONTHS = ["Dec", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

const BADGE_ICON: Record<string, React.ReactNode> = {
  time: <Clock size={20} />, streak: <Flame size={20} />, ink: <PenTool size={20} />, pen: <Star size={20} />, night: <Moon size={20} />,
};
const BADGE_HUE: Record<string, string> = { time: "#8b5cf6", streak: "#f97316", ink: "#14b8a6", pen: "#ec4899", night: "#6366f1" };

export default function Analytics() {
  const year = useYear();
  const heatRef = useRef<HTMLDivElement>(null);
  const heatIn = useInView(heatRef, { once: true, margin: "-80px" });
  const [hover, setHover] = useState<string | null>(null);
  const max = TOOLS_USED[0].n;

  return (
    <section id="analytics" className="section">
      <div className="wrap">
        <Reveal>
          <span className="eyebrow">Analytics</span>
          <h2 className="h2">Watch the hours<br /><span className="grad-text">add up.</span></h2>
          <p className="lead">
            dot! keeps a private dashboard of your writing: time today and this week, streaks, the pens you reach for, and 53 badges to earn.
            It lives on your computer; sign in only if you want it on the Leaderboard.
          </p>
        </Reveal>

        <Reveal delay={0.1} style={{ marginTop: 48 }}>
          <Window title="Analytics — dot! · you@gmail.com">
            <div style={{ background: "#141418", padding: "clamp(14px, 3vw, 30px)" }}>
              {/* header */}
              <div style={{ position: "relative", borderRadius: 18, padding: "20px 22px", overflow: "hidden",
                background: "linear-gradient(100deg, rgba(139,92,246,.30), rgba(30,31,36,1) 55%, rgba(236,72,153,.22))", border: "1px solid rgba(255,255,255,.07)" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 18, flexWrap: "wrap" }}>
                  <span className="flat"><ChevronLeft size={15} /> Home</span>
                  <div style={{ position: "relative" }}>
                    <svg width="84" height="84" viewBox="0 0 84 84" style={{ position: "absolute", inset: -4 }}>
                      <circle cx="42" cy="42" r="38" fill="none" stroke="rgba(255,255,255,.08)" strokeWidth="5" />
                      <motion.circle cx="42" cy="42" r="38" fill="none" stroke="url(#ring)" strokeWidth="5" strokeLinecap="round"
                        transform="rotate(-90 42 42)" initial={{ pathLength: 0 }} whileInView={{ pathLength: 0.36 }} viewport={{ once: true }} transition={{ duration: 1.6, ease: "easeOut" }} />
                      <defs><linearGradient id="ring"><stop offset="0" stopColor="#8b5cf6" /><stop offset="1" stopColor="#ec4899" /></linearGradient></defs>
                    </svg>
                    <Avatar initials="YOU" hue="#8b5cf6" size={76} />
                    <span style={{ position: "absolute", bottom: -6, left: "50%", transform: "translateX(-50%)", background: "var(--grad)", borderRadius: 999,
                      fontSize: 12, fontWeight: 800, padding: "1px 8px", boxShadow: "0 0 0 3px #1e1f24" }}>8</span>
                  </div>
                  <div style={{ flex: "1 1 260px" }}>
                    <div style={{ fontSize: "clamp(28px, 4vw, 40px)", fontWeight: 800, letterSpacing: "-0.03em", lineHeight: 1.05 }}>Analytics</div>
                    <div style={{ color: "var(--muted)", fontSize: 14 }}>Counting since 2 Dec 2026 · 16 of 53 badges earned</div>
                    <div style={{ display: "flex", alignItems: "center", gap: 12, marginTop: 8, flexWrap: "wrap" }}>
                      <span style={{ color: "#f0abfc", fontSize: 13.5 }}>Level 8 · Scholar</span>
                      <div style={{ width: 220, maxWidth: "50vw", height: 8, borderRadius: 4, background: "rgba(255,255,255,.1)", overflow: "hidden" }}>
                        <motion.div initial={{ width: 0 }} whileInView={{ width: "36%" }} viewport={{ once: true }} transition={{ duration: 1.6, ease: "easeOut" }}
                          style={{ height: "100%", background: "var(--grad)", borderRadius: 4 }} />
                      </div>
                      <span className="mono" style={{ color: "var(--muted)", fontSize: 12.5 }}><CountUp to={3079} /> XP · 521 to Level 9</span>
                    </div>
                  </div>
                  <span className="flat hide-md"><Trash2 size={15} /> Reset analytics</span>
                </div>
              </div>

              {/* tiles */}
              <div className="tiles" style={{ marginTop: 16 }}>
                {TILES.map((t, i) => (
                  <motion.div key={t.label} className="card" initial={{ opacity: 0, y: 20 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true }}
                    transition={{ delay: i * 0.06, duration: 0.6 }} whileHover={{ y: -3 }} style={{ padding: 18, background: "#1b1c21" }}>
                    <div style={{ display: "flex", alignItems: "center", gap: 10, color: "var(--muted)", fontSize: 14 }}>
                      <span style={{ width: 30, height: 30, borderRadius: 8, display: "grid", placeItems: "center", color: "#fff", background: `linear-gradient(135deg, ${t.c1}, ${t.c2})` }}><t.icon size={16} /></span>
                      {t.label}
                    </div>
                    <div className="mono" style={{ fontSize: 24, fontWeight: 800, marginTop: 12, letterSpacing: "-0.02em" }}>
                      {t.fmt === "time" ? <TimeValue minutes={t.value} /> : t.fmt === "days" ? <><CountUp to={t.value} /> days</> : <CountUp to={t.value} />}
                    </div>
                    <div style={{ color: "var(--muted)", fontSize: 13 }}>{t.sub}</div>
                  </motion.div>
                ))}
              </div>

              {/* heatmap */}
              <div className="card" style={{ marginTop: 16, padding: 20, background: "#1b1c21" }}>
                <div style={{ display: "flex", alignItems: "baseline", gap: 12, flexWrap: "wrap" }}>
                  <strong style={{ fontSize: 17 }}>Time writing</strong>
                  <span style={{ color: "var(--muted)", fontSize: 13 }}>212 h in the last year</span>
                  <span style={{ flex: 1 }} />
                  <span className="flat" style={{ height: 32 }}>Recent ▾</span>
                </div>
                <div ref={heatRef} className="scroll-x" style={{ marginTop: 16 }}>
                  <div style={{ display: "grid", gridTemplateColumns: "28px repeat(53, minmax(9px, 1fr))", gap: 3, minWidth: 640 }}>
                    <span />
                    {Array.from({ length: 53 }, (_, w) => (
                      <span key={w} style={{ fontSize: 10, color: "var(--faint)", height: 14 }}>{w % 4.4 < 1 ? MONTHS[Math.floor(w / 4.4)] : ""}</span>
                    ))}
                    {Array.from({ length: 7 }, (_, d) => (
                      <div key={d} style={{ display: "contents" }}>
                        <span style={{ fontSize: 10, color: "var(--faint)", lineHeight: "11px" }}>{["Mon", "", "Wed", "", "Fri", "", ""][d]}</span>
                        {year.map((wk, w) => {
                          const v = wk[d];
                          const k = `${w}-${d}`;
                          return (
                            <motion.span
                              key={k}
                              initial={{ opacity: 0, scale: 0.4 }}
                              animate={heatIn ? { opacity: 1, scale: 1 } : {}}
                              transition={{ delay: w * 0.018 + d * 0.01, duration: 0.3 }}
                              onMouseEnter={() => setHover(`${["Mon","Tue","Wed","Thu","Fri","Sat","Sun"][d]}, week ${w + 1} · ${v === 0 ? "no writing" : `${[0, 20, 55, 95, 160][v]} min`}`)}
                              onMouseLeave={() => setHover(null)}
                              style={{ aspectRatio: "1", borderRadius: 3, background: HEAT[v], boxShadow: v === 4 ? "0 0 8px rgba(233,213,255,.5)" : undefined }}
                            />
                          );
                        })}
                      </div>
                    ))}
                  </div>
                </div>
                <div style={{ display: "flex", justifyContent: "space-between", marginTop: 12, fontSize: 13, color: "var(--muted)", flexWrap: "wrap", gap: 8 }}>
                  <span>{hover ?? "Busiest day: 6 h 20 min"}</span>
                  <span style={{ display: "flex", alignItems: "center", gap: 4 }}>Less {HEAT.map((c) => <i key={c} style={{ width: 11, height: 11, borderRadius: 3, background: c, display: "inline-block" }} />)} More</span>
                </div>
              </div>

              {/* tools */}
              <div className="card" style={{ marginTop: 16, padding: 20, background: "#1b1c21" }}>
                <strong style={{ fontSize: 17 }}>What you use most</strong>
                <div style={{ display: "grid", gap: 10, marginTop: 14 }}>
                  {TOOLS_USED.map((t, i) => (
                    <div key={t.name} style={{ display: "grid", gridTemplateColumns: "130px 1fr 56px", alignItems: "center", gap: 12, fontSize: 14 }}>
                      <span>{t.name}</span>
                      <div style={{ height: 9, borderRadius: 5, background: "#26272d", overflow: "hidden" }}>
                        <motion.div initial={{ width: 0 }} whileInView={{ width: `${Math.max(1.5, (t.n / max) * 100)}%` }} viewport={{ once: true }}
                          transition={{ duration: 1.2, delay: i * 0.08, ease: [0.22, 1, 0.36, 1] }} style={{ height: "100%", borderRadius: 5, background: "var(--grad)" }} />
                      </div>
                      <span className="mono" style={{ textAlign: "right", color: "var(--muted)" }}><CountUp to={t.n} /></span>
                    </div>
                  ))}
                </div>
              </div>

              {/* badges */}
              <div style={{ display: "flex", alignItems: "baseline", gap: 12, margin: "26px 0 12px" }}>
                <strong style={{ fontSize: 22 }}>Badges</strong>
                <span style={{ color: "var(--muted)", fontSize: 13 }}>16 of 53 earned · hover one</span>
              </div>
              <div className="badges">
                {BADGES.map((b, i) => {
                  const hue = BADGE_HUE[b.kind];
                  return (
                    <motion.div key={b.name} initial={{ opacity: 0, y: 16 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true }} transition={{ delay: i * 0.05 }}
                      whileHover={{ y: -4, rotateX: 6, rotateY: -6 }} className="card"
                      style={{ padding: 14, display: "flex", gap: 12, alignItems: "center", transformPerspective: 600,
                        background: b.earned ? `linear-gradient(120deg, ${hue}38, #1b1c21 65%)` : "#1b1c21",
                        borderColor: b.earned ? `${hue}66` : undefined, borderTop: b.earned ? `2px solid ${hue}` : undefined }}>
                      <span style={{ width: 46, height: 46, borderRadius: "50%", flex: "none", display: "grid", placeItems: "center", color: b.earned ? "#fff" : hue,
                        background: b.earned ? `radial-gradient(circle at 35% 30%, ${hue}, ${hue}aa)` : `${hue}22`, boxShadow: b.earned ? `0 0 18px ${hue}66` : undefined }}>
                        {BADGE_ICON[b.kind]}
                      </span>
                      <span style={{ minWidth: 0, flex: 1 }}>
                        <span style={{ display: "block", fontWeight: 700, color: b.earned ? "var(--text)" : "#b9b8c6" }}>{b.name}</span>
                        <span style={{ display: "block", fontSize: 12.5, color: "var(--muted)" }}>{b.desc}</span>
                        {b.earned ? (
                          <span style={{ display: "block", fontSize: 12, color: hue, marginTop: 2 }}>Earned 3 Dec 2026</span>
                        ) : (
                          <span style={{ display: "block", height: 5, borderRadius: 3, background: "#2a2b31", marginTop: 7, overflow: "hidden" }}>
                            <motion.span initial={{ width: 0 }} whileInView={{ width: `${(b.progress ?? 0) * 100}%` }} viewport={{ once: true }} transition={{ duration: 1, delay: 0.3 }}
                              style={{ display: "block", height: "100%", background: hue, borderRadius: 3 }} />
                          </span>
                        )}
                      </span>
                    </motion.div>
                  );
                })}
              </div>
            </div>
          </Window>
        </Reveal>
      </div>
      <style>{`
        .tiles { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 12px; }
        .badges { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
        @media (max-width: 1100px) { .tiles { grid-template-columns: repeat(3, minmax(0, 1fr)); } .badges { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
        @media (max-width: 640px) { .tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); } .badges { grid-template-columns: minmax(0, 1fr); } .hide-md { display: none !important; } }
      `}</style>
    </section>
  );
}
