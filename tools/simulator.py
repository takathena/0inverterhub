#!/usr/bin/env python3
"""
Simulator gateway InverterHub.

Mengambil profil perangkat dari server (GET /api/device/config), membangun
register mentah yang masuk akal, lalu mengirim POST /api/ingest.

Contoh:
  python3 tools/simulator.py --url http://localhost:8080 --token ih_XXXX --interval 10
  python3 tools/simulator.py --url http://localhost:8080 --token ih_XXXX --legacy
"""
import argparse
import json
import math
import os
import random
import sys
import time
import urllib.error
import urllib.request

SERVER = "http://localhost:8080"
TOKEN = ""


def request(method, path, payload=None):
    data = None
    headers = {"X-Device-Token": TOKEN}
    if payload is not None:
        data = json.dumps(payload).encode()
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(SERVER + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return r.status, json.loads(r.read().decode() or "{}")
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read().decode() or "{}")
        except Exception:
            return e.code, {}
    except Exception as e:
        return 0, {"error": str(e)}


def put_raw(arr, index, value):
    if 0 <= index < len(arr):
        arr[index] = int(value) & 0xFFFF


def put_u32(arr, index, value, reverse=False):
    u = int(value) & 0xFFFFFFFF
    hi, lo = (u >> 16) & 0xFFFF, u & 0xFFFF
    if reverse:
        hi, lo = lo, hi
    put_raw(arr, index, hi)
    put_raw(arr, index + 1, lo)


def scale_value(key, scale, offset):
    """Nilai fisik masuk akal berdasarkan nama field kanonik/umum."""
    k = key.lower()
    if "soc" in k:
        return 68
    if "pv" in k and ("_w" in k or k.endswith("w")):
        return random.randint(1200, 3600)
    if "pv" in k and "_v" in k:
        return 360
    if "pv" in k and "_a" in k:
        return 9
    if "out_w" in k or "load_w" in k or k == "inv_w":
        return random.randint(700, 1600)
    if "bat_w" in k:
        return random.choice([-600, -350, 250])
    if "bat_v" in k:
        return 51.5
    if "bat_a" in k:
        return random.randint(-12, 12)
    if "grid_v" in k:
        return 230
    if "grid_w" in k or "acin_w" in k:
        return 0
    if "temp" in k:
        return 38
    if "fault" in k or "warning" in k:
        return 0
    if "hz" in k:
        return 50
    if "kwh_today" in k or "epv" in k:
        return 8.5
    if "kwh_total" in k:
        return 420
    if "status" in k or "state" in k:
        return 1
    return 0


def build_from_decoder(decoder, input_size, holding_size):
    inp = [0] * max(1, input_size)
    hold = [0] * max(1, holding_size)
    for entry in (decoder or {}).get("input", []):
        i = int(entry.get("i", 0))
        key = str(entry.get("k", ""))
        typ = str(entry.get("t") or "u16").lower()
        scale = float(entry.get("s", 1) or 1)
        offset = float(entry.get("o", 0) or 0)
        physical = scale_value(key, scale, offset)
        raw = (physical - offset) / scale if scale else physical
        if typ in ("u32", "s32", "u32r", "s32r"):
            put_u32(inp, i, int(raw), reverse=typ.endswith("r"))
        elif typ in ("f32", "f32r"):
            put_u32(inp, i, int(raw), reverse=typ.endswith("r"))
        else:
            put_raw(inp, i, int(raw))
    for entry in (decoder or {}).get("holding", []):
        i = int(entry.get("i", 0))
        put_raw(hold, i, int(scale_value(str(entry.get("k", "")), 1, 0)))
    return inp, hold


def build_growatt(input_size, holding_size):
    inp = [0] * max(1, input_size)
    hold = [0] * max(1, holding_size)
    minute = int(time.time() // 60 % 1440)
    sun = max(0.0, math.sin(math.pi * ((minute - 350) / (1090 - 350)))) if 350 < minute < 1090 else 0.0
    pv = int(4200 * sun * (0.85 + 0.15 * random.random()))
    load = random.randint(400, 1400)
    put_raw(inp, 0, 1)
    put_raw(inp, 1, 3600)
    put_raw(inp, 2, 3600)
    put_u32(inp, 3, pv * 6)
    put_u32(inp, 5, pv * 4)
    put_u32(inp, 9, load * 10)
    put_u32(inp, 11, load * 11)
    put_u32(inp, 13, 0)
    put_raw(inp, 17, 5150)
    put_raw(inp, 18, 68)
    put_raw(inp, 20, 2300)
    put_raw(inp, 22, 2300)
    put_raw(inp, 25, 380)
    put_raw(inp, 26, 360)
    put_raw(inp, 27, 280)
    put_u32(inp, 36, 0)
    put_raw(inp, 40, 0)
    put_raw(inp, 41, 0)
    put_u32(inp, 48, int(4.8 * 10))
    put_u32(inp, 52, int(3.7 * 10))
    put_u32(inp, 56, 0)
    put_u32(inp, 60, 20)
    put_u32(inp, 64, 75)
    put_raw(inp, 68, 0)
    put_u32(inp, 77, (-400 if sun > 0.4 else 250) & 0xFFFFFFFF)
    put_raw(inp, 80, 0)
    for idx, val in ((1, 0), (2, 0), (22, 1), (34, 60), (35, 564), (36, 540), (37, 460)):
        put_raw(hold, idx, val)
    return inp, hold


def build_deye(input_size, holding_size):
    inp = [0] * max(1, input_size)
    put_raw(inp, 0, 0x0300)
    put_raw(inp, 59, 1)
    put_raw(inp, 70, 25)
    put_raw(inp, 71, 40)
    put_u32(inp, 72, 1200, reverse=True)
    put_u32(inp, 74, 1100, reverse=True)
    put_raw(inp, 76, 0)
    put_raw(inp, 77, 0)
    put_raw(inp, 79, 5000)
    put_u32(inp, 81, 20, reverse=True)
    put_raw(inp, 84, 68)
    put_u32(inp, 85, 4200, reverse=True)
    put_raw(inp, 90, 1250)
    put_raw(inp, 91, 1350)
    put_u32(inp, 96, 8600, reverse=True)
    put_raw(inp, 101, 0)
    put_raw(inp, 103, 0)
    put_raw(inp, 108, 125)
    put_raw(inp, 109, 3800)
    put_raw(inp, 110, 90)
    put_raw(inp, 111, 3800)
    put_raw(inp, 112, 90)
    put_raw(inp, 150, 2300)
    put_raw(inp, 169, 0)
    put_raw(inp, 172, 0)
    put_raw(inp, 175, 1200)
    put_raw(inp, 178, 1200)
    put_raw(inp, 182, 1350)
    put_raw(inp, 183, 5150)
    put_raw(inp, 184, 68)
    put_raw(inp, 186, 2600)
    put_raw(inp, 187, 2600)
    put_raw(inp, 190, (-500) & 0xFFFF)
    put_raw(inp, 191, (-97) & 0xFFFF)
    put_raw(inp, 192, 5000)
    put_raw(inp, 193, 5000)
    for idx, val in ((210, 60), (211, 60), (220, 4400), (221, 4800), (222, 4600),
                     (230, 30), (232, 0), (243, 0), (244, 0), (247, 0), (248, 0)):
        put_raw(inp, idx, val)
    return inp, list(inp)


def legacy_payload():
    minute = int(time.time() // 60 % 1440)
    sun = max(0.0, math.sin(math.pi * ((minute - 350) / (1090 - 350)))) if 350 < minute < 1090 else 0.0
    return {
        "pvW": int(4200 * sun),
        "loadW": random.randint(400, 1400),
        "battW": -400 if sun > 0.4 else 250,
        "soc": 68,
        "gridW": 0,
        "tempC": 36,
    }


def main():
    global SERVER, TOKEN
    ap = argparse.ArgumentParser(description="Simulator gateway InverterHub")
    ap.add_argument("--url", default=os.environ.get("IH_URL", SERVER))
    ap.add_argument("--token", default=os.environ.get("IH_TOKEN", ""))
    ap.add_argument("--interval", type=int, default=10)
    ap.add_argument("--legacy", action="store_true")
    args = ap.parse_args()

    SERVER = args.url.rstrip("/")
    TOKEN = args.token
    if not TOKEN:
        print("token wajib: --token ih_... atau env IH_TOKEN", file=sys.stderr)
        sys.exit(1)

    status, cfg = request("GET", "/api/device/config")
    if status != 200:
        print(f"gagal mengambil config: HTTP {status} {cfg}", file=sys.stderr)
        sys.exit(1)
    prof = cfg.get("profile") or {}
    key = prof.get("key", "?")
    size_in = int(prof.get("inputSize") or 90)
    size_hold = int(prof.get("holdingSize") or 45)
    print(f"Device {cfg.get('device',{}).get('name','?')} · profil {key} · "
          f"input {size_in} · holding {size_hold} · interval {args.interval}s")

    seq = 0
    while True:
        seq += 1
        common = {
            "interval_sec": args.interval,
            "device_ts": int(time.time()),
            "payload_id": f"sim-{int(time.time())}-{seq}",
            "ok": True,
            "slave": 1,
        }
        if args.legacy:
            payload = {**common, **legacy_payload()}
        else:
            if "growatt" in key:
                inp, hold = build_growatt(size_in, size_hold)
            elif "deye" in key:
                inp, hold = build_deye(size_in, size_hold)
            else:
                inp, hold = build_from_decoder(prof.get("decoder"), size_in, size_hold)
            payload = {**common, "input_raw": inp, "holding_raw": hold, "error": None}

        status, resp = request("POST", "/api/ingest", payload)
        if status == 200:
            cmds = resp.get("commands", [])
            for c in cmds:
                print(f"  [cmd] reg {c['reg']} <- {c['value']} ({c.get('id','')[:8]})")
                time.sleep(0.5)
            if cmds:
                payload["cmd_results"] = [
                    {"id": c["id"], "ok": True, "readback": c["value"]} for c in cmds
                ]
                request("POST", "/api/ingest", payload)
            print(f"  [ingest] 200 OK pv={payload.get('pvW', '-')} "
                  f"legacy={args.legacy} cmd={len(cmds)}")
        elif status == 401:
            print("401 — token salah/revoked", file=sys.stderr)
            sys.exit(1)
        else:
            print(f"  [ingest] HTTP {status} {resp.get('error','')}", file=sys.stderr)
        time.sleep(args.interval)


if __name__ == "__main__":
    main()
