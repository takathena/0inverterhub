# InverterHub Gateway — firmware ESP32 MicroPython (UNIVERSAL)
#
# Satu firmware untuk banyak inverter Modbus RTU. Perilaku baca/tulis diambil
# dari PROFIL di server (GET /api/device/config):
#   read.blocks = [{fc, start, count, target}]  target: input|holding|both
#   inputSize / holdingSize = ukuran array dengan indeks ABSOLUT
#
# Didukung sejak awal:
#   - Growatt SPF 5000 ES / SPF 6000 ES Plus (FC04 telemetri, FC03 setting)
#   - Deye SUN-OG03LP1 3,6–6,6 kW (FC03 holding 0..279, dikirim sbg input+holding)
#   - Profil kustom apa pun yang mengikuti skema JSON InverterHub
#
# Wiring MAX485:
#   ESP32 GPIO17 (TX) -> DI
#   ESP32 GPIO16 (RX) <- RO
#   ESP32 GPIO4       -> DE + RE (disatukan)
#   GND ESP32         -> GND modul RS485 (wajib)
#   A/B modul RS485   -> A/B inverter (tukar bila timeout)
#
# Wiring DHT22 (sensor suhu + kelembaban ruangan, opsional):
#   DHT22 pin 1 (VDD) -> 3V3 ESP32
#   DHT22 pin 2 (DATA) -> GPIO27 ESP32 (+ pull-up 4,7k ke 3V3 bila sensor polos;
#                          modul breakout umumnya sudah ada pull-up)
#   DHT22 pin 4 (GND) -> GND ESP32
#   Set USE_DHT22 = False bila sensor tidak dipasang.
#
# Upload: main.py saja. WiFi, SERVER_URL, dan DEVICE_TOKEN di-hardcode di
# blok "EDIT DI SINI" di bawah. Portal provisioning dinonaktifkan sementara
# (set USE_PORTAL = True untuk mengaktifkannya kembali).
# Untuk tes kabel tanpa WiFi: set SELFTEST = True.

import network, socket, select, time, json, machine, gc, os, binascii
from machine import UART, Pin

try:
    import ssl
except ImportError:
    ssl = None

try:
    import dht
except ImportError:
    dht = None

# ================== EDIT DI SINI (HARDCODE) ==================
# Portal dinonaktifkan sementara: isi WiFi + server + token langsung di sini.
WIFI_SSID = "NAMA_WIFI"
WIFI_PASS = "PASSWORD_WIFI"
# Base URL API. Jangan tambahkan /api — firmware menambahkan /api/... sendiri.
# Port 8080 adalah port publik Caddy di server (port 80 tidak terbuka).
SERVER_URL = "http://10.10.66.20:8080"
# Token perangkat yang sudah ada di dashboard: "Inverter Utama"
# (profil growatt-spf-5000-es). Ganti bila memakai perangkat lain.
DEVICE_TOKEN = "ih_GANTI_DENGAN_TOKEN_PERANGKAT"
USE_PORTAL = False   # True = aktifkan portal provisioning lagi
# =============================================================

SLAVE_ADDR = 1
POLL_MS = 3000
POLL_MS_MIN = 2000
POLL_MS_MAX = 3600000
NTP_SERVER = "pool.ntp.org"
NTP_REFRESH_S = 6 * 3600
BAUD = 9600
UART_TX = 17
UART_RX = 16
DE_RE_PIN = 4
MIN_GAP_MS = 300
# Sensor DHT22 suhu+kelembaban ruangan (DATA di GPIO27, lihat wiring di atas).
USE_DHT22 = True
DHT_PIN = 27
DHT_MIN_GAP_MS = 2000   # DHT22 minimal 2 detik antar pembacaan
HTTP_TIMEOUT = 15
DEBUG = True
SELFTEST = False
BUFFER_MAX = 12

# Profil fallback bila server belum bisa dihubungi (format Growatt SPF).
FALLBACK_PROFILE = {
    "key": "growatt-fallback",
    "baudrate": 9600,
    "inputSize": 90,
    "holdingSize": 45,
    "slaveDefault": 1,
    "gapMs": 900,
    "read": {"blocks": [
        {"fc": 4, "start": 0, "count": 45, "target": "input"},
        {"fc": 4, "start": 45, "count": 45, "target": "input"},
        {"fc": 3, "start": 0, "count": 45, "target": "holding"},
    ]},
}

CONFIG_FILE = "config.json"
AP_PREFIX = "InverterHub-"
BTN_PIN = 0
HOLD_MS = 3000
PORTAL_TIMEOUT_MS = 15 * 60 * 1000
IP_BYTES = b"\xc0\xa8\x04\x01"

_payload_seq = 0
_boot_tag = None
_time_synced = False
_last_ntp = 0
_last_cmd = time.ticks_ms()
INPUT_BUF = [0] * 90
HOLDING_BUF = [0] * 45
INPUT_SIZE = 90
HOLDING_SIZE = 45
BLOCKS = FALLBACK_PROFILE["read"]["blocks"]
PROFILE_KEY = "growatt-fallback"
PROFILE_CACHE = {}
FORCE_CONFIG_REFRESH = False
_room_temp = None
_room_hum = None
_last_dht_ms = None
_dht_sensor = None
_wifi_ssid = ""
_device_ip = ""
_net_info_sent_ms = None
NET_INFO_INTERVAL_MS = 5 * 60 * 1000   # SSID/IP dikirim tiap 5 mnt (+ saat berubah)

try:
    gc.threshold(1024)
except Exception:
    pass


def log(*a):
    if DEBUG:
        print(*a)


def open_portal(reason):
    """Buka portal hanya bila USE_PORTAL=True; jika tidak, cukup beri pesan."""
    print(reason)
    if USE_PORTAL:
        start_portal()
    else:
        print("Portal nonaktif — ubah WIFI_SSID/WIFI_PASS/SERVER_URL/DEVICE_TOKEN")
        print("di blok 'EDIT DI SINI' pada main.py, lalu reset ESP32.")


# ---------- config.json ----------
def load_config():
    try:
        with open(CONFIG_FILE) as f:
            return json.load(f)
    except Exception:
        return {}


def save_config(d):
    with open(CONFIG_FILE, "w") as f:
        f.write(json.dumps(d))


# ---------- tombol BOOT ----------
_btn = Pin(BTN_PIN, Pin.IN, Pin.PULL_UP)
_press_start = None


def poll_boot_button(hold_ms=HOLD_MS):
    global _press_start
    now = time.ticks_ms()
    if _btn.value() == 0:
        if _press_start is None:
            _press_start = now
        elif time.ticks_diff(now, _press_start) >= hold_ms:
            _press_start = None
            return True
    else:
        _press_start = None
    return False


# ---------- UART / RS485 ----------
_uart_kw = dict(baudrate=BAUD, tx=UART_TX, rx=UART_RX, bits=8, parity=None, stop=1)
try:
    uart = UART(2, rxbuf=1024, **_uart_kw)
except TypeError:
    uart = UART(2, **_uart_kw)
de_re = Pin(DE_RE_PIN, Pin.OUT, value=0) if DE_RE_PIN is not None else None

try:
    wdt = machine.WDT(timeout=60000)
except Exception:
    wdt = None


def feed():
    if wdt:
        wdt.feed()


def crc16(data):
    crc = 0xFFFF
    for b in data:
        crc ^= b
        for _ in range(8):
            crc = (crc >> 1) ^ 0xA001 if crc & 1 else crc >> 1
    return crc


def _txrx(req, resp_len, timeout_ms=700):
    global _last_cmd
    wait = MIN_GAP_MS - time.ticks_diff(time.ticks_ms(), _last_cmd)
    if wait > 0:
        time.sleep_ms(wait)
    while uart.any():
        uart.read()

    frame = req + crc16(req).to_bytes(2, "little")
    if de_re is not None:
        de_re.value(1)
    uart.write(frame)
    try:
        uart.flush()
    except AttributeError:
        time.sleep_ms(len(frame) * 2 + 5)
    time.sleep_ms(2)
    if de_re is not None:
        de_re.value(0)

    buf = b""
    t0 = time.ticks_ms()
    while time.ticks_diff(time.ticks_ms(), t0) < timeout_ms:
        if uart.any():
            buf += uart.read() or b""
            if len(buf) >= resp_len:
                break
            if len(buf) >= 5 and buf[1] & 0x80:
                break
        time.sleep_ms(5)
    _last_cmd = time.ticks_ms()

    if len(buf) < 5:
        raise OSError("timeout modbus")
    if crc16(buf[:-2]) != int.from_bytes(buf[-2:], "little"):
        raise OSError("CRC salah")
    if buf[1] & 0x80:
        raise OSError("exception modbus %d" % buf[2])
    return buf


def read_regs(fc, addr, count):
    req = bytes([SLAVE_ADDR, fc, addr >> 8, addr & 0xFF, count >> 8, count & 0xFF])
    buf = _txrx(req, 5 + 2 * count)
    return [(buf[3 + 2 * i] << 8) | buf[4 + 2 * i] for i in range(count)]


def read_retry(fc, addr, count, tries=2):
    for i in range(tries):
        try:
            return read_regs(fc, addr, count)
        except OSError:
            if i == tries - 1:
                raise


def read_regs_into(out, fc, addr, count, off=0):
    req = bytes([SLAVE_ADDR, fc, addr >> 8, addr & 0xFF, count >> 8, count & 0xFF])
    buf = _txrx(req, 5 + 2 * count)
    for i in range(count):
        out[off + i] = (buf[3 + 2 * i] << 8) | buf[4 + 2 * i]
    return out


def _read_into_retry(out, fc, addr, count, off=0):
    for i in range(2):
        try:
            return read_regs_into(out, fc, addr, count, off)
        except OSError:
            if i == 1:
                raise


def write_reg(addr, val):
    req = bytes([SLAVE_ADDR, 6, addr >> 8, addr & 0xFF, val >> 8, val & 0xFF])
    _txrx(req, 8)


# ---------- profil ----------
def apply_profile(p):
    """Terapkan profil dari server ke buffer & parameter UART."""
    global INPUT_BUF, HOLDING_BUF, INPUT_SIZE, HOLDING_SIZE, BLOCKS
    global BAUD, SLAVE_ADDR, MIN_GAP_MS, PROFILE_KEY, PROFILE_CACHE

    if not isinstance(p, dict):
        return False
    blocks = (p.get("read") or {}).get("blocks") or []
    if not blocks:
        return False
    in_size = int(p.get("inputSize") or 0)
    hold_size = int(p.get("holdingSize") or 0)
    for b in blocks:
        end = int(b.get("start", 0)) + int(b.get("count", 0))
        t = b.get("target", "input")
        if t in ("input", "both") and end > in_size:
            in_size = end
        if t in ("holding", "both") and end > hold_size:
            hold_size = end
    if in_size <= 0:
        in_size = 90
    if hold_size <= 0:
        hold_size = 45

    INPUT_SIZE = in_size
    HOLDING_SIZE = hold_size
    INPUT_BUF = [0] * INPUT_SIZE
    HOLDING_BUF = [0] * HOLDING_SIZE
    BLOCKS = blocks
    PROFILE_KEY = p.get("key", "custom")
    SLAVE_ADDR = int(p.get("slaveDefault") or (p.get("read") or {}).get("slaveDefault") or 1)
    MIN_GAP_MS = int((p.get("read") or {}).get("gapMs") or 300)
    new_baud = int(p.get("baudrate") or 9600)
    if new_baud != BAUD:
        BAUD = new_baud
        try:
            uart.init(baudrate=BAUD, tx=UART_TX, rx=UART_RX, bits=8, parity=None, stop=1)
        except Exception as e:
            log("ganti baud gagal:", e)
    PROFILE_CACHE = p
    log("Profil aktif:", PROFILE_KEY, "input", INPUT_SIZE, "holding", HOLDING_SIZE, "baud", BAUD)
    return True


def cached_profile():
    cfg = load_config()
    p = cfg.get("profile") or FALLBACK_PROFILE
    apply_profile(p)


def read_profile():
    """Baca semua blok sesuai profil. Indeks array = alamat register absolut."""
    for b in BLOCKS:
        fc = int(b.get("fc", 4))
        start = int(b.get("start", 0))
        count = int(b.get("count", 1))
        target = b.get("target", "input" if fc == 4 else "holding")
        feed()
        if target == "input":
            _read_into_retry(INPUT_BUF, fc, start, count, start)
        elif target == "holding":
            _read_into_retry(HOLDING_BUF, fc, start, count, start)
        else:  # both
            _read_into_retry(INPUT_BUF, fc, start, count, start)
            for i in range(count):
                HOLDING_BUF[start + i] = INPUT_BUF[start + i]
    return True


def detect_inverter():
    for fc in (3, 4):
        try:
            read_regs(fc, 0, 1)
            log("Inverter menjawab FC", fc)
            return True
        except OSError:
            pass
    return False


# ---------- waktu NTP ----------
def sync_time(force=False):
    global _time_synced, _last_ntp
    now = time.ticks_ms()
    if not force and _time_synced:
        if time.ticks_diff(now, _last_ntp) < NTP_REFRESH_S * 1000:
            return True
    try:
        import ntptime
        ntptime.host = NTP_SERVER
        ntptime.settime()
        _time_synced = True
        _last_ntp = now
        log("NTP OK:", time.localtime())
        return True
    except Exception as e:
        log("NTP gagal:", e)
        _last_ntp = now
        return False


def _epoch_from_utc(tm):
    y, mo, d = tm[0], tm[1], tm[2]
    hh, mm, ss = tm[3], tm[4], tm[5]
    y2 = y - (1 if mo <= 2 else 0)
    era = (y2 if y2 >= 0 else y2 - 399) // 400
    yoe = y2 - era * 400
    doy = (153 * (mo + (-3 if mo > 2 else 9)) + 2) // 5 + d - 1
    doe = yoe * 365 + yoe // 4 - yoe // 100 + doy
    days = era * 146097 + doe - 719468
    return days * 86400 + hh * 3600 + mm * 60 + ss


def device_ts():
    if not _time_synced:
        return None
    try:
        tm = time.gmtime()
        if tm[0] >= 2020:
            return _epoch_from_utc(tm)
    except Exception:
        pass
    return None


# ---------- WiFi & HTTP ----------
def wifi_connect(ssid, password, timeout_ms=15000):
    wlan = network.WLAN(network.STA_IF)
    wlan.active(True)
    try:
        wlan.config(pm=network.WLAN.PM_NONE)
    except Exception:
        pass
    if wlan.isconnected():
        return wlan
    log("Konek WiFi ke", ssid, "...")
    try:
        wlan.connect(ssid, password)
    except Exception as e:
        log("wlan.connect gagal:", e)
    t0 = time.ticks_ms()
    while not wlan.isconnected():
        if time.ticks_diff(time.ticks_ms(), t0) > timeout_ms:
            log("WiFi gagal tersambung.")
            return wlan
        feed()
        time.sleep_ms(500)
    log("WiFi OK:", wlan.ifconfig())
    return wlan


def _parse_url(url):
    scheme = "https" if url.startswith("https://") else "http"
    rest = url.split("://", 1)[1] if "://" in url else url
    hostport, _, path = rest.partition("/")
    if ":" in hostport:
        host, p = hostport.rsplit(":", 1)
        port = int(p)
    else:
        host, port = hostport, 443 if scheme == "https" else 80
    return scheme, host, port, "/" + path


def _request(method, path, body=None):
    scheme, host, port, base = _parse_url(SERVER_URL.rstrip("/") + path)
    last_err = None
    for attempt in range(3):
        sock = None
        try:
            addr = socket.getaddrinfo(host, port, 0, socket.SOCK_STREAM)[0][-1]
            gc.collect()
            sock = socket.socket()
            sock.settimeout(HTTP_TIMEOUT)
            sock.connect(addr)
            if scheme == "https":
                if ssl is None:
                    raise OSError("ssl tidak tersedia")
                gc.collect()
                try:
                    sock = ssl.wrap_socket(sock, server_hostname=host, cert_reqs=ssl.CERT_NONE)
                except TypeError:
                    sock = ssl.wrap_socket(sock, cert_reqs=ssl.CERT_NONE)
            body = body or b""
            head = (
                "%s %s HTTP/1.0\r\nHost: %s\r\nContent-Type: application/json\r\n"
                "X-Device-Token: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n"
                % (method, base, host, DEVICE_TOKEN, len(body))
            ).encode()
            sock.sendall(head)
            off = 0
            while off < len(body):
                chunk = body[off:off + 256]
                sock.sendall(chunk)
                off += len(chunk)
            resp = b""
            while True:
                chunk = sock.recv(512)
                if not chunk:
                    break
                resp += chunk
            headb, _, rbody = resp.partition(b"\r\n\r\n")
            lines = headb.split(b"\r\n")
            if not lines or not lines[0]:
                raise OSError("respons kosong")
            parts = lines[0].split()
            status = int(parts[1]) if len(parts) > 1 else 0
            if b"transfer-encoding: chunked" in headb.lower():
                out = b""
                rest = rbody
                while True:
                    idx = rest.find(b"\r\n")
                    if idx < 0:
                        break
                    try:
                        size = int(rest[:idx].decode().strip(), 16)
                    except Exception:
                        break
                    if size == 0:
                        break
                    out += rest[idx + 2:idx + 2 + size]
                    rest = rest[idx + 2 + size + 2:]
                rbody = out
            try:
                obj = json.loads(rbody.decode() or "{}")
            except Exception:
                obj = None
            return status, obj
        except OSError as e:
            last_err = e
            feed()
            gc.collect()
            time.sleep(1 + attempt * 2)
        finally:
            if sock is not None:
                try:
                    sock.close()
                except Exception:
                    pass
    raise last_err


def fetch_config():
    global POLL_MS, FORCE_CONFIG_REFRESH
    try:
        status, obj = _request("GET", "/api/device/config")
        if status == 200 and isinstance(obj, dict):
            p = obj.get("profile") or {}
            if apply_profile(p):
                iv = int((obj.get("device") or {}).get("intervalSec") or 0)
                if iv > 0:
                    POLL_MS = min(POLL_MS_MAX, max(POLL_MS_MIN, iv * 1000))
                cfg = load_config()
                cfg["profile"] = p
                save_config(cfg)
                FORCE_CONFIG_REFRESH = False
                return True
        log("config server HTTP", status)
    except Exception as e:
        log("config server gagal:", e)
    cached_profile()
    return False


# ---------- perintah tulis ----------
def run_cmd(c):
    res = {"id": c.get("id"), "ok": False, "readback": None, "error": None}
    try:
        reg = int(c["reg"])
        val = int(c["value"])
        lo = int(c.get("min", 0))
        hi = int(c.get("max", 65535))
        if not lo <= val <= hi:
            raise ValueError("nilai %d di luar rentang %d-%d" % (val, lo, hi))
        write_reg(reg, val)
        feed()
        time.sleep_ms(700)
        rb = None
        for attempt in range(3):
            rb = read_retry(3, reg, 1)[0]
            res["readback"] = rb
            if rb == val:
                res["ok"] = True
                break
            time.sleep_ms(400)
        if not res["ok"]:
            res["error"] = "read-back %s != %s" % (rb, val)
    except Exception as e:
        res["error"] = str(e)
    log("Perintah:", res)
    return res


# ---------- info jaringan (SSID + IP ESP32, dikirim jarang) ----------
def update_net_info(wlan, ssid):
    """Catat SSID/IP terkini. Bila berubah, kirim pada payload berikutnya."""
    global _wifi_ssid, _device_ip, _net_info_sent_ms
    if ssid:
        _wifi_ssid = str(ssid)
    try:
        if wlan is not None and wlan.isconnected():
            ip = str(wlan.ifconfig()[0])
            if ip and ip != _device_ip:
                _device_ip = ip
                _net_info_sent_ms = None   # paksa kirim pada payload berikutnya
    except Exception:
        pass


def _net_info_due():
    """True bila SSID/IP boleh ikut payload ini (jarang, bukan tiap polling)."""
    if not _wifi_ssid:
        return False
    if _net_info_sent_ms is None:
        return True
    return time.ticks_diff(time.ticks_ms(), _net_info_sent_ms) >= NET_INFO_INTERVAL_MS


# ---------- sensor ruangan DHT22 ----------
def read_room_sensor():
    """Baca DHT22 (suhu C + kelembaban %). Cache bila terlalu cepat/gagal.

    Mengembalikan (temp_c, humidity) dari cache terakhir; (None, None)
    bila sensor dinonaktifkan, modul dht tidak tersedia, atau belum
    pernah berhasil membaca.
    """
    global _room_temp, _room_hum, _last_dht_ms, _dht_sensor
    if not USE_DHT22 or dht is None:
        return (_room_temp, _room_hum)
    now = time.ticks_ms()
    if _last_dht_ms is not None and time.ticks_diff(now, _last_dht_ms) < DHT_MIN_GAP_MS:
        return (_room_temp, _room_hum)
    _last_dht_ms = now
    try:
        if _dht_sensor is None:
            _dht_sensor = dht.DHT22(Pin(DHT_PIN))
        _dht_sensor.measure()
        t = _dht_sensor.temperature()
        h = _dht_sensor.humidity()
        # Validasi: None/NaN (t != t) dan rentang ukur DHT22 (-40..80 C, 0..100 %RH).
        if (t is not None and h is not None and t == t and h == h
                and -40 <= t <= 80 and 0 <= h <= 100):
            _room_temp = float(t)
            _room_hum = float(h)
            log("DHT22 ruangan: %.1f C, %.1f %%" % (_room_temp, _room_hum))
        else:
            log("DHT22 nilai tidak valid:", t, h)
    except Exception as e:
        log("DHT22 gagal baca:", e)
    return (_room_temp, _room_hum)


# ---------- payload ----------
def _payload_tag():
    global _boot_tag
    if _boot_tag is None:
        ts = device_ts()
        if ts:
            _boot_tag = str(ts)
        else:
            try:
                _boot_tag = binascii.hexlify(os.urandom(3)).decode()
            except Exception:
                _boot_tag = str(time.ticks_ms())
    return _boot_tag


def build_payload(ok, input_raw, holding_raw, err, results):
    global _payload_seq, _net_info_sent_ms
    _payload_seq = (_payload_seq + 1) % 0xFFFF
    uid = binascii.hexlify(machine.unique_id()).decode()[-6:]
    p = {
        "ok": ok,
        "slave": SLAVE_ADDR,
        "input_raw": input_raw,
        "holding_raw": holding_raw if HOLDING_SIZE > 0 else None,
        "error": err,
        "interval_sec": max(1, POLL_MS // 1000),
        "payload_id": "%s-%s-%06d" % (uid, _payload_tag(), _payload_seq),
        "profile_key": PROFILE_KEY,
    }
    ts = device_ts()
    if ts is not None:
        p["device_ts"] = ts
    room_t, room_h = read_room_sensor()
    if room_t is not None:
        p["room_temp_c"] = room_t
    if room_h is not None:
        p["room_humidity"] = room_h
    if _net_info_due():
        p["wifi_ssid"] = _wifi_ssid
        if _device_ip:
            p["device_ip"] = _device_ip
        _net_info_sent_ms = time.ticks_ms()
    if results:
        p["cmd_results"] = list(results)
    return p


# ---------- portal ----------
def _esc(s):
    return (str(s).replace("&", "&amp;").replace("<", "&lt;")
            .replace(">", "&gt;").replace('"', "&quot;"))


def _unquote(s):
    s = s.replace("+", " ")
    out = []
    i = 0
    while i < len(s):
        c = s[i]
        if c == "%" and i + 2 < len(s):
            try:
                out.append(chr(int(s[i + 1:i + 3], 16)))
                i += 3
                continue
            except ValueError:
                pass
        out.append(c)
        i += 1
    return "".join(out)


def _parse_qs(body):
    d = {}
    for pair in body.split("&"):
        if not pair:
            continue
        k, _, v = pair.partition("=")
        d[_unquote(k)] = _unquote(v)
    return d


PAGE = """<!doctype html><html lang="id"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>InverterHub Setup</title><style>
body{font-family:system-ui,-apple-system,sans-serif;background:#070b12;color:#e8eefc;margin:0;padding:24px}
.card{max-width:440px;margin:0 auto;background:#111a2b;border:1px solid #22314d;border-radius:18px;padding:22px}
h1{font-size:20px;margin:0 0 4px}p.sub{font-size:12px;color:#8fa1c0;margin:0 0 18px}
label{display:block;font-size:12px;color:#a9bad6;margin:12px 0 5px}
input{width:100%;box-sizing:border-box;padding:11px 12px;border:1px solid #2b3d5e;border-radius:10px;font-size:14px;background:#0b1220;color:#e8eefc}
button{margin-top:20px;width:100%;padding:12px;border:0;border-radius:10px;background:#38e0b0;color:#04120d;font-size:14px;font-weight:700}
.note{font-size:11px;color:#7f91b0;margin-top:14px;line-height:1.6}
</style></head><body><div class="card">
<h1>InverterHub Gateway</h1>
<p class="sub">Setup WiFi &amp; server<br>AP: __AP__ &middot; http://__IP__</p>
<form method="POST" action="/save" autocomplete="off">
<label>Nama WiFi (SSID)</label>
<input name="wifi_ssid" value="__SSID__" required>
<label>Password WiFi</label>
<input name="wifi_pass" type="password" placeholder="kosongkan bila tanpa password">
<label>URL Server</label>
<input name="server_url" value="__SERVER__" placeholder="http://192.168.1.10:8080" required>
<label>Device Token</label>
<input name="device_token" value="__TOKEN__" placeholder="ih_..." required>
<button type="submit">Simpan &amp; reboot</button>
</form>
<p class="note">Token dibuat di menu Perangkat &rarr; Tambah Perangkat. Firmware otomatis mengambil profil register dari server setelah terhubung.</p>
</div></body></html>"""

OK_PAGE = """<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Tersimpan</title></head><body style="font-family:system-ui;background:#070b12;color:#e8eefc;padding:32px;text-align:center">
<h2>Konfigurasi tersimpan</h2><p>Device akan reboot dan terhubung ke server.</p></body></html>"""

ERR_PAGE = """<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gagal</title></head><body style="font-family:system-ui;background:#070b12;color:#e8eefc;padding:32px;text-align:center">
<h2>Data belum lengkap</h2><p>SSID, URL server, dan token wajib diisi.</p></body></html>"""


def _resp(conn, status, body, extra=""):
    b = body.encode()
    conn.send(("HTTP/1.1 %s\r\nContent-Type: text/html; charset=utf-8\r\n"
               "Content-Length: %d\r\nConnection: close\r\n%s\r\n"
               % (status, len(b), extra)).encode())
    try:
        conn.send(b)
    except Exception:
        pass


def _dns_reply(data):
    if len(data) < 12:
        return b""
    i = 12
    while i < len(data) and data[i] != 0:
        i += 1 + data[i]
    qend = i + 5
    if qend > len(data):
        return b""
    qtype = (data[qend - 4] << 8) | data[qend - 3]
    question = data[12:qend]
    if qtype != 1:
        return data[0:2] + b"\x81\x80" + b"\x00\x01\x00\x00\x00\x00\x00\x00" + question
    return (data[0:2] + b"\x81\x80" + b"\x00\x01\x00\x01\x00\x00\x00\x00"
            + question + b"\xc0\x0c" + b"\x00\x01\x00\x01"
            + b"\x00\x00\x00\x3c" + b"\x00\x04" + IP_BYTES)


def _handle_http(conn, ap_ssid, ip):
    conn.settimeout(3)
    data = b""
    try:
        while b"\r\n\r\n" not in data and len(data) < 4096:
            chunk = conn.recv(512)
            if not chunk:
                break
            data += chunk
        head, _, rest = data.partition(b"\r\n\r\n")
        lines = head.split(b"\r\n")
        if not lines or not lines[0]:
            return
        parts = lines[0].split()
        if len(parts) < 2:
            return
        method = parts[0].decode()
        path = parts[1].decode()
        clen = 0
        for ln in lines[1:]:
            if ln.lower().startswith(b"content-length:"):
                try:
                    clen = int(ln.split(b":")[1].strip())
                except Exception:
                    clen = 0
        while len(rest) < clen:
            chunk = conn.recv(512)
            if not chunk:
                break
            rest += chunk
        body = rest[:clen].decode()
        cfg = load_config()

        if method == "POST" and path.startswith("/save"):
            form = _parse_qs(body)
            ssid = str(form.get("wifi_ssid", "")).strip()
            password = str(form.get("wifi_pass", ""))
            server = str(form.get("server_url", "")).strip().rstrip("/")
            token = str(form.get("device_token", "")).strip()
            if not ssid or not server or not token:
                _resp(conn, "400 Bad Request", ERR_PAGE)
                return
            cfg["wifi_ssid"] = ssid
            cfg["wifi_pass"] = password
            cfg["server_url"] = server
            cfg["device_token"] = token
            # hapus cache profil agar diambil ulang dari server
            cfg.pop("profile", None)
            save_config(cfg)
            _resp(conn, "200 OK", OK_PAGE)
            print("[portal] config disimpan untuk", ssid, "->", server)
            time.sleep(1)
            machine.reset()
        elif path in ("/generate_204", "/gen_204", "/hotspot-detect.html",
                      "/connecttest.txt", "/ncsi.txt", "/canonical.html", "/success.txt"):
            _resp(conn, "302 Found", "", extra="Location: http://%s/\r\n" % ip)
        else:
            ssid = str(cfg.get("wifi_ssid", ""))
            _resp(conn, "200 OK", PAGE.replace("__AP__", _esc(ap_ssid))
                  .replace("__IP__", _esc(ip))
                  .replace("__SSID__", _esc(ssid))
                  .replace("__SERVER__", _esc(cfg.get("server_url", SERVER_URL)))
                  .replace("__TOKEN__", _esc(cfg.get("device_token", ""))))
    except Exception as e:
        print("[portal] http error:", e)
    finally:
        try:
            conn.close()
        except Exception:
            pass


def start_portal():
    try:
        network.WLAN(network.STA_IF).active(False)
    except Exception:
        pass
    ap = network.WLAN(network.AP_IF)
    ap.active(True)
    uid = binascii.hexlify(machine.unique_id()).decode()[-4:].upper()
    ap_ssid = AP_PREFIX + uid
    try:
        ap.config(essid=ap_ssid, authmode=0)
    except Exception:
        ap.config(essid=ap_ssid)
    ip = ap.ifconfig()[0]
    print("")
    print("=== PORTAL INVERTERHUB ===")
    print("WiFi AP :", ap_ssid, "(terbuka)")
    print("Buka    : http://%s" % ip)
    print("Isi     : WiFi, URL server, device token")
    print("==========================")

    srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    srv.bind(("0.0.0.0", 80))
    srv.listen(2)
    srv.setblocking(False)
    dns = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    dns.bind(("0.0.0.0", 53))
    dns.setblocking(False)

    led = None
    try:
        led = Pin(2, Pin.OUT)
    except Exception:
        pass
    t0 = time.ticks_ms()
    last_blink = 0
    while True:
        if time.ticks_diff(time.ticks_ms(), t0) > PORTAL_TIMEOUT_MS:
            print("[portal] timeout, reboot.")
            machine.reset()
        now = time.ticks_ms()
        if led and time.ticks_diff(now, last_blink) > 500:
            led.value(1 - led.value())
            last_blink = now
        try:
            r, _, _ = select.select([srv, dns], [], [], 1)
        except Exception:
            time.sleep_ms(200)
            continue
        for s in r:
            if s is dns:
                try:
                    data, addr = dns.recvfrom(512)
                    rep = _dns_reply(data)
                    if rep:
                        dns.sendto(rep, addr)
                except Exception:
                    pass
            else:
                try:
                    conn, _ = srv.accept()
                    _handle_http(conn, ap_ssid, ip)
                except Exception as e:
                    print("[portal] accept:", e)


# ---------- selftest ----------
def run_selftest(loops=0):
    print("Selftest Modbus — profil", PROFILE_KEY, "baud", BAUD, "slave", SLAVE_ADDR)
    if not detect_inverter():
        print("GAGAL: tidak ada balasan. Cek A/B, GND, DE/RE, alamat slave, baud.")
        return
    i = 0
    while True:
        try:
            read_profile()
        except OSError as e:
            print("Baca gagal:", e)
            time.sleep(2)
            continue
        print("input[0..15] =", INPUT_BUF[:16])
        print("holding[0..15] =", HOLDING_BUF[:16])
        i += 1
        if loops and i >= loops:
            return
        time.sleep(3)


# ---------- siklus ----------
def poll_wait(ms):
    left = ms
    while left > 0:
        if poll_boot_button():
            open_portal("Tombol BOOT ditahan — membuka portal.")
        chunk = 200 if left > 200 else left
        time.sleep_ms(chunk)
        left -= chunk


def flush_buffer():
    """Kirim payload yang tertunda saat WiFi/server sempat putus."""
    if not offline_buf:
        return
    sent = []
    for payload in offline_buf[:]:
        try:
            body = json.dumps(payload).encode()
            status, obj = _request("POST", "/api/ingest", body)
            if status == 200:
                sent.append(payload)
                for c in (obj or {}).get("commands", []):
                    payload.setdefault("cmd_results", []).append(run_cmd(c))
            else:
                break
        except Exception as e:
            log("flush buffer gagal:", e)
            break
    for p in sent:
        try:
            offline_buf.remove(p)
        except ValueError:
            pass


offline_buf = []


def main():
    global SERVER_URL, DEVICE_TOKEN, POLL_MS, FORCE_CONFIG_REFRESH

    if SELFTEST:
        cached_profile()
        run_selftest()
        return

    if USE_PORTAL:
        cfg = load_config()
        ssid = str(cfg.get("wifi_ssid", ""))
        password = str(cfg.get("wifi_pass", ""))
        SERVER_URL = str(cfg.get("server_url", SERVER_URL)).rstrip("/")
        DEVICE_TOKEN = str(cfg.get("device_token", DEVICE_TOKEN))
        if not ssid or not SERVER_URL or not DEVICE_TOKEN:
            start_portal()
            return
    else:
        # Mode hardcode: kredensial diambil dari blok EDIT DI SINI.
        ssid = WIFI_SSID
        password = WIFI_PASS
        SERVER_URL = SERVER_URL.rstrip("/")
        if (not ssid or ssid.startswith("GANTI") or
                not DEVICE_TOKEN or DEVICE_TOKEN.startswith("ih_GANTI")):
            print("!! Konfigurasi hardcode belum lengkap.")
            print("!! Isi WIFI_SSID, WIFI_PASS, dan DEVICE_TOKEN di main.py.")
            return

    wlan = wifi_connect(ssid, password)
    if not wlan.isconnected():
        if USE_PORTAL:
            print("WiFi tidak tersambung — membuka portal.")
            start_portal()
            return
        # Mode hardcode: jangan buka portal, coba terus sampai WiFi tersedia.
        while not wlan.isconnected():
            print("WiFi belum tersambung, coba lagi 15 detik...")
            time.sleep(15)
            wlan = wifi_connect(ssid, password)

    update_net_info(wlan, ssid)
    sync_time(force=True)
    cached_profile()
    fetch_config()

    if not detect_inverter():
        log("Peringatan: inverter belum menjawab, dicoba ulang tiap siklus.")

    while True:
        feed()
        gc.collect()

        if poll_boot_button():
            open_portal("Tombol BOOT ditahan — membuka portal.")

        sync_time()
        if not wlan.isconnected():
            wlan = wifi_connect(ssid, password)
        update_net_info(wlan, ssid)

        now = time.ticks_ms()
        pending = []
        body = b""
        try:
            read_profile()
            flush_buffer()
            payload = build_payload(True, INPUT_BUF, HOLDING_BUF, None, pending)
            body = json.dumps(payload).encode()
            del payload
            gc.collect()

            if wlan.isconnected():
                try:
                    status, obj = _request("POST", "/api/ingest", body)
                    if status == 200:
                        cmds = (obj or {}).get("commands", [])
                        results = []
                        for c in cmds:
                            results.append(run_cmd(c))
                        if results:
                            # kirim ulang dengan hasil read-back
                            payload2 = build_payload(True, INPUT_BUF, HOLDING_BUF, None, results)
                            _request("POST", "/api/ingest", json.dumps(payload2).encode())
                            del payload2
                        iv = int((obj or {}).get("intervalSec") or 0)
                        if iv:
                            POLL_MS = min(POLL_MS_MAX, max(POLL_MS_MIN, iv * 1000))
                        log("Ingest OK profil=%s cmd=%d" % (PROFILE_KEY, len(cmds)))
                    elif status == 401:
                        log("401 — token salah/revoked. Cek DEVICE_TOKEN di main.py.")
                        if USE_PORTAL:
                            start_portal()
                    elif status == 429:
                        time.sleep(5)
                    else:
                        msg = (obj or {}).get("message") or (obj or {}).get("error") or ""
                        log("HTTP", status, msg)
                except Exception as e:
                    log("Kirim gagal, simpan ke buffer:", e)
                    if len(offline_buf) < BUFFER_MAX:
                        try:
                            offline_buf.append(json.loads(body.decode()))
                        except Exception:
                            pass
        except OSError as e:
            log("Baca inverter gagal:", e)
        finally:
            body = b""
            gc.collect()

        left = POLL_MS - time.ticks_diff(time.ticks_ms(), now)
        if left < 0:
            left = 0
        poll_wait(left)


main()

