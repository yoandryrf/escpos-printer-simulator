# PrinterSim

[![test](https://github.com/yoandryrf/escpos-printer-simulator/actions/workflows/test.yml/badge.svg)](https://github.com/yoandryrf/escpos-printer-simulator/actions/workflows/test.yml)

A virtual ESC/POS network thermal printer (Epson TM-T20/T88 class). Point any app at `IP:9100`
and it behaves like a real printer: it captures each job, answers status queries, can simulate
paper-out, cover-open and network failures, and shows every receipt in a web UI at real paper width.

- One Go binary, no CGO, no external services. macOS, Linux, Windows, Docker.
- Several printers at once, each with its own port and/or IP.
- Web UI with live job feed, receipt images, decoded commands next to the raw hex.
- REST control API so automated tests can wait for jobs, read their text and toggle printer state.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/wall-dark.png">
  <img src="docs/images/wall-light.png" alt="PrinterSim web UI: printer controls on the left and a wall of printed receipts">
</picture>

## Install

```sh
go install github.com/yoandryrf/escpos-printer-simulator/cmd/printersim@latest
```

Or from a clone:

```sh
go build -o printersim ./cmd/printersim
```

Cross-compile (no CGO needed):

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o printersim.exe ./cmd/printersim
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o printersim ./cmd/printersim
```

## Run

```sh
./printersim                                          # printer "default" on 0.0.0.0:9100, UI on http://localhost:8080
./printersim --printer name=kitchen,port=9100 --printer name=bar,port=9101,width=58
./printersim --config printersim.example.yaml         # printer "bar" needs the 10.0.0.251 alias, see below
./printersim --console-render                         # also print each ticket as text in the terminal
```

Each finished job prints one line:

```
2026-10-06 14:03:11 kitchen 192.168.1.20:51544 3965B 120ms printed eof warnings=0 events=drawer_kick,cut
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `--config` | — | YAML config file (see `printersim.example.yaml`) |
| `--printer` | `name=default,port=9100` | Virtual printer; repeat for more. Created only if neither flags nor YAML define printers |
| `--http` | `127.0.0.1:8080` | UI / API listen address. Only this machine can open it; use `:8080` to open it to the network |
| `--allowed-hosts` | — | Extra host names the UI / API answers to, comma-separated (see below) |
| `--jobs-dir` | `./jobs` | Where jobs are stored (`<dir>/<printer>/<stamp>.bin` + `.json`) |
| `--retention-count` | `500` | Max jobs kept per printer (0 = unlimited) |
| `--retention-age` | `0` | Max job age, e.g. `72h` (0 = unlimited) |
| `--console-render` | `false` | Print a plain-text render of each job |
| `--log-level` | `info` | `debug`, `info`, `warn`, `error` |

`--printer` keys:

| Key | Default | Description |
|---|---|---|
| `name` | (required) | Letters, digits, `-`, `_` |
| `bind` | `0.0.0.0` | IP to listen on |
| `port` | `9100` | TCP port |
| `width` | `80` | Paper width in mm: `80` (576 dots, 48 columns) or `58` (384 dots, 32 columns) |
| `idle_timeout` | `5s` | A job ends when the client closes the socket or sends nothing for this long |
| `busy_policy` | `queue` | While a job is printing: `queue` new connections, or `refuse` them (TCP reset) |
| `model`, `firmware`, `maker`, `serial` | `TM-T20II`, `1.00`, `EPSON`, `SIM-<NAME>` | Strings returned by `GS I` |

Priority: flags > YAML > defaults. A `--printer` with the same name as a YAML printer replaces it.

## Give a printer its own IP

Clients can target a distinct IP on the dev machine with a loopback alias:

```sh
# macOS
sudo ifconfig lo0 alias 10.0.0.250 up        # remove: sudo ifconfig lo0 -alias 10.0.0.250
# Linux
sudo ip addr add 10.0.0.250/32 dev lo        # remove: sudo ip addr del 10.0.0.250/32 dev lo

./printersim --printer name=kitchen,bind=10.0.0.250,port=9100
```

Without the alias, startup fails with `bind: can't assign requested address`.
Other machines on the LAN cannot reach a loopback alias; to be reachable from the LAN, bind to
the machine's LAN IP (or `0.0.0.0`).

## Web UI

`http://localhost:8080`

The UI and API have no login. By default they listen only on `127.0.0.1`, so other machines
cannot reach them; `--http :8080` opens them to the network. Requests must use an IP address
or `localhost` as host; any other name gets `403` (this stops web pages from reaching the API
through DNS rebinding). Add the names you use with `--allowed-hosts`, for example
`--allowed-hosts printersim` when another Docker Compose service calls `http://printersim:8080`.

- **Printers panel** (left, ☰ shows or hides it): one card per printer with a status dot (green, amber
  for a warning or an active network failure, red when it cannot print), address, paper width, queue
  length, and folding sections for state switches, network failure mode, busy policy, idle timeout,
  "Print test ticket" (also on the empty wall), "Print file" (a raw `.bin`; you can also drop files
  on the page) and "Clear jobs".
- **Ticket wall** (live over Server-Sent Events, newest first, filter by printer, search by text): each receipt drawn
  at real dot width (576 or 384 px), with logos, barcodes, QR and PDF417 codes, bold/underline/reverse/size/alignment,
  cut lines and badges for drawer kick and beep. Long tickets are cut with "See full".
- **Detail panel** (click a ticket): status, time, client IP:port, bytes, duration, end reason, warnings,
  the full receipt, the **Commands** tab (every decoded command with its offset and hex, next to a hex
  dump of the job), the **Text** tab (plain-text render), a **58 / 80 mm** preview of the same ticket
  on other paper (nothing is printed again), downloads of the raw `.bin` and the `.png`,
  and "Print again on" any printer.
- **Theme**: Auto (follows the system), light or dark; the choice is remembered. The page works from
  phone to wide screens: on narrow screens the panels open over the wall.

![Detail panel with the Commands tab: offset, hex and decoded command for each step of the receipt](docs/images/detail-commands.png)

A job is cut at 2 MB or 50,000 commands (real receipts are a few KB to a few hundred KB): the data
received so far is stored as `aborted` with end reason `too_large`. Like a real printer, the connection
stays open: the rest is read and dropped until the sender closes.
The drawn receipt stops at about 5 m of paper and the text render at 2,000 lines; both say where
they were cut.

## Logos stored in the printer

Many shops store their logo in the printer once and each ticket only asks for it. Every virtual printer has
that memory too: `FS q` or `GS ( L` fn 67 store logos (up to 512 and 1 MB per printer), and `FS p` or `GS ( L` fn 69 print them.
Logos survive restarts (`<jobs-dir>/<printer>.logos`) and "Clear jobs", and a ticket keeps the logo it was
printed with even if you store another one later.

If a ticket asks for a logo the simulator does not have, it shows `[LOGO 1 NOT STORED]` and a warning. Send
the simulator the same data that stored the logo in the real printer, for example with "Print file".

## Printer states and status replies

States can be combined and changed at runtime from the UI or `PATCH /api/printers/{name}`:
`online`, `cover_open`, `paper_near_end`, `paper_out`, `drawer_open`, `error` (`none`,
`recoverable`, `unrecoverable`). The printer is *offline* when it is not online, or the cover is
open, or paper is out, or there is an error.

| Query | Reply |
|---|---|
| `DLE EOT 1` | `0x12` + `0x04` drawer open + `0x08` offline |
| `DLE EOT 2` | `0x12` + `0x04` cover open + `0x20` paper out + `0x40` error |
| `DLE EOT 3` | `0x12` + `0x08` recoverable error + `0x20` unrecoverable error |
| `DLE EOT 4` | `0x12` + `0x0C` paper near end + `0x60` paper out |
| `GS r 1` / `GS r 2` | paper sensor (`0x03` near end, `0x0C` out) / drawer (`0x01`) |
| `GS I 1/2/3` | model ID `0x20`, type ID `0x02`, ROM version `0x40` |
| `GS I 65/66/67/68` | `_` + firmware / maker / model / serial + `NUL` |
| `GS a n` | enables Automatic Status Back: 4 bytes now and on every covered state change |
| `DLE ENQ 1/2` | clears a recoverable error (no reply, as on Epson) |

While offline, like a real printer: `DLE EOT` is still answered, `GS I`/`GS r` are not, and data
is accepted but not printed. The job is stored as `held` and becomes `printed` when the printer
is back online.

![The kitchen printer is out of paper, so its latest ticket is marked as held](docs/images/paper-out.png)

## Failure modes

Set per printer from the UI or with `PATCH /api/printers/{name}` `{"failure": {...}}`.

| Mode | Parameter | What the client sees |
|---|---|---|
| `none` | — | normal printer |
| `refuse` | — | `connection refused` (listener closed) |
| `blackhole` | — | connect timeout — **needs the OS firewall**, see below |
| `hang` | — | connection accepted, nothing is read: writes block once TCP buffers fill |
| `slow` | `bytes_per_sec` | data is read at that rate (TCP backpressure) |
| `drop` | `after_bytes` | connection reset after that many bytes (job stored as `aborted`) |
| `delay` | `ms` | connection accepted, reading (and status replies) start after `ms` |

A user-space program cannot drop SYNs: the kernel completes the TCP handshake before the program
sees the connection. In `blackhole` mode printersim stops listening and the UI/API show the
firewall command to run:

```sh
# macOS (pf)
echo "block drop in quick proto tcp from any to any port 9100" | sudo pfctl -a com.apple/printersim -f - && sudo pfctl -E
sudo pfctl -a com.apple/printersim -F all                         # undo
# Linux
sudo iptables -I INPUT -p tcp --dport 9100 -j DROP
sudo iptables -D INPUT -p tcp --dport 9100 -j DROP                 # undo
# Windows
netsh advfirewall firewall add rule name=printersim dir=in action=block protocol=TCP localport=9100
netsh advfirewall firewall delete rule name=printersim             # undo
```

macOS note: the default `/etc/pf.conf` has `set skip on lo0`, so pf ignores loopback traffic.
To blackhole a printer on `127.0.0.1` or an `lo0` alias, remove that line temporarily.
For the same reason `delay` cannot delay the handshake itself, only the reading.

## Control API

All on the UI port. Errors are `{"error": "..."}` with 400, 403, 404, 408, 413 or 502.

| Method and path | Description |
|---|---|
| `GET /api/printers` | All printers: config, state, failure, queue, listening |
| `PATCH /api/printers/{name}` | Change `state`, `failure`, `busy_policy`, `idle_timeout`; returns the printer |
| `GET /api/printers/{name}/jobs?limit=N` | Job metadata, newest first (default 100) |
| `DELETE /api/printers/{name}/jobs` | Delete all jobs of a printer (204) |
| `POST /api/printers/{name}/test-ticket` | Send a sample ticket to the printer port (202); 502 if it does not accept the connection |
| `POST /api/printers/{name}/print` | Print the raw ESC/POS body, at most 2 MB (202); 502 if the printer does not accept the connection |
| `GET /api/printers/{name}/jobs/wait?count=N&timeout=S` | Block until the printer has N jobs (default 1, timeout 10 s, max 300 s). 200 with the jobs; 408 `{"error","jobs"}` on timeout |
| `GET /api/jobs?q=text` | Metadata of the newest jobs of all printers whose text contains `q` (at most 100); case, accents and spacing do not matter |
| `GET /api/jobs/{id}` | Metadata + `raw_base64` + decoded `ops` + plain `text` + `render_warnings`; `?width=58` or `?width=80` draws it on that paper instead of the printer's |
| `GET /api/jobs/{id}/raw` | Raw `.bin` download |
| `GET /api/jobs/{id}/png` | Receipt PNG; also takes `?width=58` or `?width=80` |
| `POST /api/jobs/{id}/print?printer=name` | Print a job again, on its own printer or the named one (202 or 502) |
| `GET /api/events` | Server-Sent Events: `printer.updated`, `job.started`, `job.finished`, `job.updated`, `job.deleted` |

`PATCH` example (only the fields you send change; unknown fields are rejected):

```json
{
  "state": { "paper_out": true, "error": "none" },
  "failure": { "mode": "slow", "bytes_per_sec": 200 },
  "busy_policy": "refuse",
  "idle_timeout": "2s"
}
```

Job metadata:

```json
{
  "id": "kitchen-20261006T180311.123-0042",
  "printer": "kitchen",
  "client": "127.0.0.1:51544",
  "started_at": "2026-10-06T18:03:11.123Z",
  "ended_at": "2026-10-06T18:03:11.243Z",
  "duration_ms": 120,
  "bytes": 3965,
  "status": "printed",
  "end_reason": "eof",
  "warnings": [],
  "events": [{ "kind": "drawer_kick", "detail": "pin 2", "offset": 3901 }]
}
```

Recommended test pattern: `DELETE` the printer's jobs → run the code that prints →
`wait?count=1` → assert on the job's `text`.

## Using it from tests

### PHPUnit

```php
final class ReceiptTest extends \PHPUnit\Framework\TestCase
{
    private const API = 'http://127.0.0.1:8080/api';

    protected function setUp(): void
    {
        file_get_contents(self::API . '/printers/kitchen/jobs', false,
            stream_context_create(['http' => ['method' => 'DELETE']]));
    }

    public function testReceiptShowsTotal(): void
    {
        printReceipt('127.0.0.1', 9100, $this->order());   // your code under test

        $jobs = json_decode(file_get_contents(self::API . '/printers/kitchen/jobs/wait?count=1&timeout=5'), true);
        $job = json_decode(file_get_contents(self::API . '/jobs/' . rawurlencode($jobs[0]['id'])), true);

        $this->assertStringContainsString('TOTAL', $job['text']);
        $this->assertSame([], $job['warnings']);
    }

    public function testPaperOutIsHandled(): void
    {
        file_get_contents(self::API . '/printers/kitchen', false, stream_context_create(['http' => [
            'method' => 'PATCH', 'header' => 'Content-Type: application/json',
            'content' => json_encode(['state' => ['paper_out' => true]]),
        ]]));
        // ... assert your code reports "paper out" ...
    }
}
```

### Jest

```js
// Node 18+ (global fetch)
const API = 'http://127.0.0.1:8080/api';
const patch = (body) => fetch(`${API}/printers/kitchen`, {
  method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
});

beforeEach(() => fetch(`${API}/printers/kitchen/jobs`, { method: 'DELETE' }));

test('receipt shows total', async () => {
  await printReceipt(order);                        // your code under test
  const jobs = await (await fetch(`${API}/printers/kitchen/jobs/wait?count=1&timeout=5`)).json();
  const job = await (await fetch(`${API}/jobs/${encodeURIComponent(jobs[0].id)}`)).json();
  expect(job.text).toContain('TOTAL');
});

test('printer down is reported', async () => {
  await patch({ failure: { mode: 'refuse' } });
  await expect(printReceipt(order)).rejects.toThrow(/ECONNREFUSED/);
  await patch({ failure: { mode: 'none' } });
});
```

### pytest

```python
import socket

import pytest
import requests

API = "http://127.0.0.1:8080/api"


@pytest.fixture(autouse=True)
def clean_jobs():
    requests.delete(f"{API}/printers/kitchen/jobs")


def test_receipt_shows_total():
    print_receipt(order)  # your code under test
    r = requests.get(f"{API}/printers/kitchen/jobs/wait", params={"count": 1, "timeout": 5})
    r.raise_for_status()
    job = requests.get(f"{API}/jobs/{r.json()[0]['id']}").json()
    assert "TOTAL" in job["text"]


def test_refused_when_printer_down():
    requests.patch(f"{API}/printers/kitchen", json={"failure": {"mode": "refuse"}})
    try:
        with pytest.raises(ConnectionRefusedError):
            socket.create_connection(("127.0.0.1", 9100), timeout=1)
    finally:
        requests.patch(f"{API}/printers/kitchen", json={"failure": {"mode": "none"}})
```

## Client examples

PHP, plain socket:

```php
$fp = fsockopen('127.0.0.1', 9100, $errno, $errstr, 3);
if (!$fp) {
    throw new RuntimeException("$errstr ($errno)");
}
fwrite($fp, "\x1b@Hello from PHP\n\x10\x04\x01");      // text + DLE EOT 1
stream_set_timeout($fp, 2);
$status = ord(fread($fp, 1));
printf("status 0x%02X, offline=%s\n", $status, ($status & 0x08) ? 'yes' : 'no');
fwrite($fp, "\x1dVA\x03");                             // feed and cut
fclose($fp);
```

PHP, mike42/escpos-php:

```php
use Mike42\Escpos\Printer;
use Mike42\Escpos\PrintConnectors\NetworkPrintConnector;

$printer = new Printer(new NetworkPrintConnector('127.0.0.1', 9100, 3));
$printer->text("Hello from mike42\n");
$printer->cut();
$printer->close();
```

Node.js:

```js
const net = require('node:net');
const sock = net.connect(9100, '127.0.0.1', () => sock.write(Buffer.from('\x1b@Hello from Node\n\x10\x04\x01', 'latin1')));
sock.once('data', (b) => {
  console.log('status 0x' + b[0].toString(16));
  sock.end(Buffer.from('\x1dVA\x03', 'latin1'));
});
sock.on('error', (e) => console.error(e.code));   // ECONNREFUSED, ECONNRESET, ETIMEDOUT ...
```

Python:

```python
import socket

with socket.create_connection(("127.0.0.1", 9100), timeout=3) as s:
    s.sendall(b"\x1b@Hello from Python\n\x10\x04\x04")
    print("paper status", hex(s.recv(1)[0]))
    s.sendall(b"\x1dVA\x03")
```

## Supported ESC/POS

| Group | Commands |
|---|---|
| Control | `NUL` (ignored), `LF`, `CR` (ignored), `HT`, `ESC @`, `ESC D` |
| Text | `ESC !`, `ESC E`, `ESC -`, `ESC G`, `ESC M`, `GS !`, `GS B`, `ESC {`, `ESC a`, `ESC 2`, `ESC 3` |
| Position | `ESC $`, `ESC \`, `GS L`, `GS W` (1 unit = 1 dot) |
| Characters | `ESC t` 0 CP437, 2 CP850, 16 WPC1252, 17 CP866, 18 CP852, 19 CP858; `ESC R` 0–12 |
| Feed / cut | `ESC d`, `ESC J`, `GS V` (0, 1, 48, 49, 65, 66, 97, 98, 103, 104), `ESC i`, `ESC m` |
| Images | `GS v 0`, `ESC *` (0, 1, 32, 33), `GS *` + `GS /`, `GS ( L` / `GS 8 L` fn 112 + fn 50 |
| Logos | `FS q`, `FS p`, `GS ( L` / `GS 8 L` fn 65, 66, 67, 69 (see [Logos](#logos-stored-in-the-printer)) |
| Barcodes | `GS k` (UPC-A, EAN13, EAN8, CODE39, ITF, CODABAR, CODE93, CODE128), `GS h`, `GS w`, `GS H`, `GS f` |
| QR | `GS ( k` cn 49: model, size, error level, store, print |
| PDF417 | `GS ( k` cn 48: columns, rows, module width, row height, error level or ratio, store, print |
| Events | `ESC p`, `DLE DC4 1`, `ESC B`, `ESC ( A` |
| Status | `DLE EOT`, `DLE ENQ`, `GS a`, `GS I`, `GS r`, `ESC v` |

Unknown commands are skipped by their length and reported as warnings; the parser never crashes
(fuzz-tested, and run against 6610 real tickets).

`GS *` compatibility: some printing software sends `GS * x y` followed by only `x*y` bytes in row
order (instead of Epson's `x*y*8` bytes in column order) and then `GS /`. printersim detects this
and prints the image; the decoded command is named `GS * define image ... (row format)`.

## Docker

```sh
docker build -t printersim .
docker run --rm -p 9100:9100 -p 8080:8080 -v "$PWD/jobs:/jobs" printersim
docker run --rm -p 9100:9100 -p 9101:9101 -p 8080:8080 printersim \
  --printer name=a,port=9100 --printer name=b,port=9101
```

For several IPs, use `--network host` (Linux only) with loopback aliases on the host.

## Development

```sh
go test ./...
go test ./internal/escpos ./internal/render -update                 # rewrite golden files
PRINTERSIM_CORPUS=/path/to/tickets go test ./internal/escpos ./internal/render -run TestCorpus -v
go test ./internal/escpos -run '^$' -fuzz FuzzDecoder -fuzztime 60s
```

Fixtures live in `testdata/synthetic` (generated once with
`testdata/gen/php/gen.php` — mike42/escpos-php via Composer — and `testdata/gen/py/gen.py` —
python-escpos in a local venv), except `layout-columns.bin`, `logos.bin` and `pdf417.bin`, written by hand. Each `.bin` has
`.ops.json`, `.txt` and `.png` goldens next to it.

## Report a problem

If a ticket looks wrong, [open an issue](https://github.com/yoandryrf/escpos-printer-simulator/issues/new/choose) with its
`.bin` file. Issues are public, so use a ticket without real customer data. "Print file" opens that file in any PrinterSim.

## Known gaps vs real hardware

- `blackhole` and handshake delays need the OS firewall (see above).
- A real Epson also interprets `DLE EOT` inside image data; printersim respects the image length.
- `DLE ENQ` sends no reply (as on Epson).
- Text uses the JetBrains Mono font (SIL Open Font License, `internal/render/fonts/OFL.txt`) instead of the
  printer's internal font: same columns, different glyphs. Go Mono draws the few symbols it lacks.
- Not emulated (skipped with a warning): page mode (`ESC L`, `ESC W`, `ESC S`), motion
  units (`GS P`), user-defined characters (`ESC &`), kanji mode
  (`FS` commands), other `GS ( L` functions (key lists, column format, RAM graphics),
  truncated PDF417 (drawn in full), MaxiCode / DataMatrix and other 2D codes (`GS ( k` cn ≠ 48, 49), UPC-E barcodes (shown as a text marker),
  90° rotation (`ESC V`), reverse feed (`ESC e`).
- A PDF417 symbol that does not fit shows `[PDF417]` and a warning in the ticket details; a real printer prints nothing.
- QR model 1 and Micro QR are drawn as model 2.
- `GS a` (ASB) applies to the connection that sent it and is reset when that connection ends.
- Images wider than the paper are clipped at the paper edge, like a real printer.
- USB, serial and Bluetooth are not emulated; only raw TCP.
