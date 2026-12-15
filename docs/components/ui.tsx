"use client";

import { animate, motion, useInView, useMotionValue, useTransform, type HTMLMotionProps } from "motion/react";
import Lenis from "lenis";
import { useEffect, useRef, useState } from "react";

// Smooth, weighted scrolling for the whole page.
export function SmoothScroll() {
  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const lenis = new Lenis({ duration: 1.15, smoothWheel: true });
    let id = 0;
    const raf = (t: number) => {
      lenis.raf(t);
      id = requestAnimationFrame(raf);
    };
    id = requestAnimationFrame(raf);
    // in-page links scroll smoothly too
    const onClick = (e: MouseEvent) => {
      const a = (e.target as HTMLElement).closest("a[href^='#']") as HTMLAnchorElement | null;
      if (!a) return;
      const el = document.querySelector(a.getAttribute("href")!);
      if (!el) return;
      e.preventDefault();
      lenis.scrollTo(el as HTMLElement, { offset: -80 });
    };
    document.addEventListener("click", onClick);
    return () => {
      cancelAnimationFrame(id);
      document.removeEventListener("click", onClick);
      lenis.destroy();
    };
  }, []);
  return null;
}

// Fades and lifts its children in when scrolled into view.
export function Reveal({ delay = 0, y = 28, children, ...rest }: { delay?: number; y?: number } & HTMLMotionProps<"div">) {
  return (
    <motion.div
      initial={{ opacity: 0, y, filter: "blur(6px)" }}
      whileInView={{ opacity: 1, y: 0, filter: "blur(0px)" }}
      viewport={{ once: true, margin: "-80px" }}
      transition={{ duration: 0.8, delay, ease: [0.22, 1, 0.36, 1] }}
      {...rest}
    >
      {children}
    </motion.div>
  );
}

// A number that counts up the first time it's seen.
export function CountUp({ to, decimals = 0, duration = 1.6, prefix = "", suffix = "", sep = true }: {
  to: number; decimals?: number; duration?: number; prefix?: string; suffix?: string; sep?: boolean;
}) {
  const ref = useRef<HTMLSpanElement>(null);
  const inView = useInView(ref, { once: true, margin: "-40px" });
  const mv = useMotionValue(0);
  const text = useTransform(mv, (v) => {
    const n = v.toFixed(decimals);
    return prefix + (sep ? Number(n).toLocaleString("en-US", { minimumFractionDigits: decimals }) : n) + suffix;
  });
  useEffect(() => {
    if (!inView) return;
    const c = animate(mv, to, { duration, ease: [0.16, 1, 0.3, 1] });
    return () => c.stop();
  }, [inView, to, duration, mv]);
  return <motion.span ref={ref}>{text}</motion.span>;
}

// dot!'s real mark (the app's own artwork): white on dark, or the
// purple app icon with `icon`.
export function Logo({ size = 30, icon = false }: { size?: number; icon?: boolean }) {
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={icon ? "/images/logo.png" : "/images/mark.png"}
      alt=""
      aria-hidden
      width={size}
      height={size}
      style={{ width: size, height: size, display: "block", flex: "none" }}
    />
  );
}

export function Wordmark({ size = 22 }: { size?: number }) {
  return (
    <span style={{ fontWeight: 800, fontSize: size, letterSpacing: "-0.03em" }}>
      dot<span style={{ color: "var(--violet)" }}>!</span>
    </span>
  );
}

// Which computer is this? (for the download button) Android says it's
// Linux too, so it's asked about first; an Android phone's browser also
// says "Mobile", a tablet's doesn't.
export function useOS() {
  const [os, setOS] = useState<"mac" | "windows" | "linux" | "android" | "phone" | null>(null);
  useEffect(() => {
    const ua = navigator.userAgent;
    setOS(/Android/i.test(ua) ? (/Mobile/i.test(ua) ? "phone" : "android") : /Mac/i.test(ua) ? "mac" : /Win/i.test(ua) ? "windows" : /Linux|X11/i.test(ua) ? "linux" : null);
  }, []);
  return os;
}

// Cards light up under the pointer.
export function useGlow<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const on = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      el.style.setProperty("--mx", `${e.clientX - r.left}px`);
      el.style.setProperty("--my", `${e.clientY - r.top}px`);
    };
    el.addEventListener("pointermove", on);
    return () => el.removeEventListener("pointermove", on);
  }, []);
  return ref;
}

// The window frame the replicas sit in.
export function Window({ title, children, className = "", style }: { title: string; children: React.ReactNode; className?: string; style?: React.CSSProperties }) {
  return (
    <div className={`win ${className}`} style={style}>
      <div className="win-bar">
        <div className="dots">
          <span style={{ background: "#ff5f57" }} />
          <span style={{ background: "#febc2e" }} />
          <span style={{ background: "#28c840" }} />
        </div>
        <div className="title">{title}</div>
      </div>
      {children}
    </div>
  );
}

// A simple avatar: initials on a coloured disc (the replicas use no real people).
export function Avatar({ initials, hue, size = 40, ring }: { initials: string; hue: string; size?: number; ring?: string }) {
  return (
    <div
      style={{
        width: size, height: size, borderRadius: "50%", flex: "none",
        background: `radial-gradient(circle at 30% 25%, ${hue}ee, ${hue}88 60%, ${hue}55)`,
        display: "grid", placeItems: "center", color: "#fff", fontWeight: 800,
        fontSize: size * (initials.length > 2 ? 0.26 : 0.34), letterSpacing: "0.02em",
        boxShadow: ring ? `0 0 0 3px ${ring}, 0 0 0 6px rgba(0,0,0,.35)` : undefined,
      }}
    >
      {initials}
    </div>
  );
}

export function GithubIcon({ size = 18 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <path d="M12 .5a11.5 11.5 0 0 0-3.64 22.41c.58.1.79-.25.79-.56v-2c-3.2.7-3.88-1.37-3.88-1.37-.52-1.33-1.28-1.69-1.28-1.69-1.04-.71.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.76 2.7 1.25 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.77 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.56A11.5 11.5 0 0 0 12 .5Z" />
    </svg>
  );
}
