#!/usr/bin/env python3
"""Rebuild the embedded LXGW WenKai subset from the full font.

Usage:
    python3 make_subset.py /path/to/LXGWWenKai-Regular-full.ttf \
        ../../../../../internal/canvas/fonts/LXGWWenKai-Regular.ttf

Chars kept: ASCII, Latin-1, CJK punctuation, fullwidth forms, all GB 2312
bytes, and every non-ASCII character found in the Go sources.
"""
import glob, os, re, subprocess, sys, tempfile

def gb2312():
    out = []
    for hi in range(0xA1, 0xFA):
        for lo in range(0xA1, 0xFF):
            try:
                out.append(bytes([hi, lo]).decode("gb2312"))
            except UnicodeDecodeError:
                pass
    return set(out)

def main(src, dst):
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..")
    chars = set(chr(c) for c in range(0x20, 0x7F)) | set(chr(c) for c in range(0xA0, 0x100))
    chars |= set(chr(c) for c in range(0x3000, 0x3040)) | set(chr(c) for c in range(0xFF00, 0xFFF0))
    chars |= gb2312()
    for f in glob.glob(os.path.join(root, "internal", "**", "*.go"), recursive=True) + \
             glob.glob(os.path.join(root, "android_mobile", "**", "*.go"), recursive=True) + \
             glob.glob(os.path.join(root, "cmd", "**", "*.go"), recursive=True):
        if f.endswith("_test.go"):
            continue
        for ch in open(f, encoding="utf-8", errors="ignore").read():
            if ord(ch) > 0x7F:
                chars.add(ch)
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".txt", delete=False) as t:
        t.write("".join(sorted(chars)))
        name = t.name
    subprocess.run(["pyftsubset", src, "--text-file=" + name, "--output-file=" + dst, "--no-hinting"], check=True)
    os.unlink(name)

if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
