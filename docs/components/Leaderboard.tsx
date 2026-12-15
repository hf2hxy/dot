"use client";

import { AnimatePresence, LayoutGroup, motion } from "motion/react";
import { useEffect, useState } from "react";
import { ChevronLeft, Download, RefreshCw } from "lucide-react";
import { DOWNLOADS, PLAYERS_ALL, PLAYERS_WEEK } from "@/lib/data";
import { Avatar, CountUp, Reveal, Window, useOS } from "./ui";

type Player = (typeof PLAYERS_ALL)[number];
const PODIUM_HUE = ["#f5b82e", "#38bdf8", "#22c55e"]; // gold, silver-blue, green as in the app

function fmtValue(p: Player, week: boolean) {
  return week ? `${Math.floor(p.xp / 60)} h ${String(p.xp % 60).padStart(2, "0")} min` : `${p.xp.toLocaleString("en-US")} XP`;
}

function Crown() {
  return (
    <motion.svg width="58" height="40" viewBox="0 0 58 40" initial={{ y: -14, opacity: 0, rotate: -8 }} animate={{ y: 0, opacity: 1, rotate: 0 }}
      transition={{ type: "spring", stiffness: 260, damping: 12, delay: 0.3 }} style={{ display: "block", margin: "0 auto -6px", filter: "drop-shadow(0 4px 10px rgba(245,184,46,.5))" }}>
      <path d="M6 34 L4 10 L18 22 L29 4 L40 22 L54 10 L52 34 Z" fill="#f5b82e" stroke="#d99a12" strokeWidth="1.5" strokeLinejoin="round" />
      {[4, 29, 54].map((x, i) => <circle key={i} cx={x} cy={i === 1 ? 4 : 10} r="3.6" fill="#f5b82e" />)}
    </motion.svg>
  );
}

function PodiumSpot({ p, rank, week }: { p: Player; rank: number; week: boolean }) {
  const first = rank === 1;
  const hue = PODIUM_HUE[rank - 1];
  return (
    <motion.div
      layout
      layoutId={`pod-${p.name}`}
      transition={{ type: "spring", stiffness: 220, damping: 26 }}
      style={{
        order: rank === 1 ? 2 : rank === 2 ? 1 : 3, flex: first ? "1.25 1 0" : "1 1 0", minWidth: 0,
        marginTop: first ? 0 : 56, padding: first ? "0 14px 34px" : "0 12px 26px", textAlign: "center", position: "relative",
        borderRadius: first ? "40px 40px 14px 14px" : 14,
        background: first ? "linear-gradient(180deg, #3b2a75, #2b2153)" : "#1d1e23",
        boxShadow: first ? "0 20px 50px rgba(91,63,196,.35)" : undefined,
      }}
    >
      <div style={{ transform: `translateY(${first ? -48 : -34}px)`, marginBottom: first ? -36 : -24 }}>
        {first && <Crown />}
        <div style={{ position: "relative", width: "fit-content", margin: "0 auto" }}>
          <Avatar initials={p.initials} hue={p.hue} size={first ? 104 : 80} ring={hue} />
          <span style={{ position: "absolute", left: "50%", bottom: -10, transform: "translateX(-50%) rotate(45deg)", width: 22, height: 22, background: hue, borderRadius: 4,
            display: "grid", placeItems: "center", boxShadow: "0 0 0 3px #16161a" }}>
            <span style={{ transform: "rotate(-45deg)", fontSize: 12, fontWeight: 800, color: "#fff" }}>{rank}</span>
          </span>
        </div>
      </div>
      <div style={{ fontWeight: 700, fontSize: first ? 18 : 16, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}><span style={{ color: p.me ? "var(--violet-2)" : undefined }}>{p.me ? "You" : p.name}</span></div>
      <div className="mono" style={{ color: hue, fontWeight: 800, fontSize: first ? 30 : 24, letterSpacing: "-0.02em", lineHeight: 1.2 }}>
        {week ? fmtValue(p, true) : <><CountUp to={p.xp} key={`${p.name}-${p.xp}`} /> XP</>}
      </div>
      <div style={{ color: "var(--muted)", fontSize: 13 }}>Level {p.level} · {p.title}</div>
    </motion.div>
  );
}

export default function Leaderboard() {
  const os = useOS();
  const best = DOWNLOADS.find((d) => d.os === (os ?? "mac")) ?? DOWNLOADS[0];
  const [week, setWeek] = useState(false);
  const [spin, setSpin] = useState(false);
  const [updated, setUpdated] = useState("just now");
  const [ago, setAgo] = useState(0);
  const players = week ? PLAYERS_WEEK : PLAYERS_ALL;
  const me = players.findIndex((p) => p.me) + 1;

  useEffect(() => {
    const t = setInterval(() => setAgo((a) => a + 1), 60000);
    return () => clearInterval(t);
  }, []);
  useEffect(() => setUpdated(ago === 0 ? "just now" : `${ago} min ago`), [ago]);

  const refresh = () => {
    setSpin(true);
    setTimeout(() => { setSpin(false); setAgo(0); setUpdated("just now"); }, 900);
  };

  return (
    <section id="leaderboard" className="section" style={{ overflow: "hidden" }}>
      <div className="aurora" style={{ top: 200, opacity: 0.7 }} />
      <div className="wrap" style={{ position: "relative" }}>
        <Reveal style={{ textAlign: "center" }}>
          <span className="eyebrow">Leaderboard · new</span>
          <h2 className="h2">Every minute you write<br /><span className="grad-text">earns XP.</span></h2>
          <p className="lead" style={{ margin: "0 auto" }}>
            Sign in with Google inside dot! and your progress joins the board: all-time XP, or who wrote the most this week.
            Your notebooks are never uploaded, only your numbers.
          </p>
        </Reveal>

        <Reveal delay={0.1} style={{ marginTop: 50 }}>
          <Window title="Leaderboard — dot! · you@gmail.com" style={{ maxWidth: 980, margin: "0 auto" }}>
            <div style={{ background: "#141418", padding: "clamp(14px, 3vw, 28px)" }}>
              <div style={{ borderRadius: 18, padding: "18px 20px", background: "linear-gradient(100deg, rgba(91,63,196,.55), rgba(30,31,36,1) 60%)", border: "1px solid rgba(255,255,255,.07)" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 16, flexWrap: "wrap" }}>
                  <span className="flat"><ChevronLeft size={15} /> Home</span>
                  <div style={{ flex: "1 1 220px" }}>
                    <div style={{ fontSize: "clamp(26px, 3.6vw, 36px)", fontWeight: 800, letterSpacing: "-0.03em", lineHeight: 1.05 }}>Leaderboard</div>
                    <div style={{ color: "var(--muted)", fontSize: 13.5 }}>Signed in as You · you&apos;re #{me} of {players.length} players</div>
                  </div>
                  <button className="flat" onClick={refresh}>
                    <motion.span animate={{ rotate: spin ? 360 : 0 }} transition={{ duration: 0.9, ease: "easeInOut" }} style={{ display: "grid" }}><RefreshCw size={15} /></motion.span>
                    {spin ? "Refreshing…" : "Refresh"}
                  </button>
                </div>
                <div style={{ display: "flex", alignItems: "center", gap: 8, marginTop: 16, flexWrap: "wrap" }}>
                  <LayoutGroup id="tabs">
                    {[{ k: false, l: "All time · XP" }, { k: true, l: "This week · time written" }].map((t) => (
                      <button key={t.l} onClick={() => setWeek(t.k)} style={{ position: "relative", padding: "7px 14px", borderRadius: 999, fontSize: 13.5, background: "#25262c", color: week === t.k ? "#fff" : "var(--text)" }}>
                        {week === t.k && <motion.span layoutId="tab" style={{ position: "absolute", inset: 0, borderRadius: 999, background: "var(--violet)" }} transition={{ type: "spring", stiffness: 380, damping: 32 }} />}
                        <span style={{ position: "relative" }}>{t.l}</span>
                      </button>
                    ))}
                  </LayoutGroup>
                  <span style={{ flex: 1 }} />
                  <span style={{ color: "var(--muted)", fontSize: 12.5 }}>Updated {updated}</span>
                </div>
              </div>

              <LayoutGroup id="board">
                <div style={{ display: "flex", alignItems: "flex-start", gap: "clamp(8px, 2vw, 18px)", maxWidth: 760, margin: "70px auto 0" }}>
                  {players.slice(0, 3).map((p, i) => <PodiumSpot key={p.name} p={p} rank={i + 1} week={week} />)}
                </div>
                <div style={{ maxWidth: 760, margin: "22px auto 0", display: "grid", gap: 8 }}>
                  <AnimatePresence initial={false}>
                    {players.slice(3).map((p, i) => (
                      <motion.div key={p.name} layout layoutId={`row-${p.name}`} initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }}
                        transition={{ type: "spring", stiffness: 220, damping: 26 }}
                        style={{ display: "flex", alignItems: "center", gap: 14, padding: "10px 16px", borderRadius: 12,
                          background: p.me ? "rgba(139,92,246,.18)" : "#1b1c21", border: `1px solid ${p.me ? "rgba(139,92,246,.5)" : "rgba(255,255,255,.06)"}` }}>
                        <span className="mono" style={{ width: 22, color: "var(--muted)", fontWeight: 700 }}>{i + 4}</span>
                        <Avatar initials={p.initials} hue={p.hue} size={36} />
                        <span style={{ flex: 1, fontWeight: 600 }}>{p.me ? "You" : p.name}</span>
                        <span style={{ color: "var(--muted)", fontSize: 13 }} className="hide-sm2">Level {p.level} · {p.title}</span>
                        <span className="mono" style={{ fontWeight: 700, minWidth: 100, textAlign: "right" }}>{fmtValue(p, week)}</span>
                      </motion.div>
                    ))}
                  </AnimatePresence>
                </div>
              </LayoutGroup>
              <p style={{ textAlign: "center", color: "var(--faint)", fontSize: 12, marginTop: 18 }}>Sample players. Yours will be real.</p>
            </div>
          </Window>
        </Reveal>

        <Reveal delay={0.15} style={{ display: "flex", justifyContent: "center", gap: 12, marginTop: 34, flexWrap: "wrap" }}>
          <a className="btn btn-primary" href={best.href}><Download size={18} /> Get dot! and join the board</a>
          <a className="btn btn-ghost" href="#download">All downloads</a>
        </Reveal>
      </div>
      <style>{`@media (max-width: 640px) { .hide-sm2 { display: none; } }`}</style>
    </section>
  );
}
